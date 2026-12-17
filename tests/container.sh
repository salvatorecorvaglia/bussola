#!/bin/sh
# A private provider and streaming reverse proxy share the app's network namespace.
set -eu
image=${1:-bussola:local-audit}
node=$(awk 'NR==1 {print $2}' Dockerfile)
fixture=$(docker run -d --network none "$node" node -e '
const http = require("node:http")
const responses = {
 "/v2/status":{"last-round":7,"catchup-time":0},
 "/v2/ledger/supply":{"online-money":12345},
 "/health":{round:7,"is-migrating":false,"db-available":true},
 "/v2/block-headers":{blocks:[{round:7,timestamp:123}]},
 "/v2/blocks/7":{round:7,timestamp:123,transactions:[]}
}
http.createServer((req,res)=>{
 const data=responses[req.url.split("?")[0]]
 res.writeHead(data?200:404)
 res.end(JSON.stringify(data))
}).listen(8000,"127.0.0.1")')
cleanup() {
  if [ -n "${proxy:-}" ]; then docker rm -f "$proxy" >/dev/null; fi
  if [ -n "${app:-}" ]; then docker rm -f "$app" >/dev/null; fi
  docker rm -f "$fixture" >/dev/null
}
trap cleanup EXIT
app=$(docker run -d --network "container:$fixture" -e ENABLED_NETWORKS=mainnet -e MAINNET_ALGOD_URL=http://127.0.0.1:8000 -e MAINNET_INDEXER_URL=http://127.0.0.1:8000 "$image")
proxy=$(docker run -d --network "container:$fixture" -v "$PWD/deploy/bussola.conf:/etc/nginx/conf.d/default.conf:ro" nginx:stable-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce)
docker exec "$proxy" nginx -t
docker exec "$fixture" node --input-type=module -e '
import assert from "node:assert/strict"
async function get(path){
 const r=await fetch("http://127.0.0.1:8001"+path,{signal:AbortSignal.timeout(6000)})
 assert.equal(r.status,200)
 return r
}
for(let attempt=0;attempt<30;attempt++){
 try{await get("/api/v1/health");break}catch{await new Promise(resolve=>setTimeout(resolve,100))}
}
assert.equal((await (await get("/api/v1/health")).json()).ok,true)
assert.equal((await (await get("/api/v1/ready")).json()).ready,true)
assert.equal((await (await get("/api/v1/dashboard")).json()).round,"7")
const html=await (await get("/block/7")).text()
const asset=html.match(/src="(\/assets\/[^"]+.js)"/)[1]
assert.match((await get(asset)).headers.get("Cache-Control"),/immutable/)
for(const view of ["","?view=compact"]){
const stream=await get("/api/v1/dashboard/stream"+view)
assert.equal(stream.headers.get("content-type"),"text/event-stream")
let data=""
for await(const chunk of stream.body){
 data+=Buffer.from(chunk)
 if(data.split("data: ").length>=3)break
}
assert.match(data,/"round":"7"/)
assert.ok(data.split("data: ").length>=3)
}
'
docker stop -t 18 "$app" >/dev/null
test "$(docker inspect -f '{{.State.ExitCode}}' "$app")" = 0
