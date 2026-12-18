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
const sender="A".repeat(52)+"Y5HFKQ"
const transactions=Array.from({length:3000},(_,i)=>({
 id:i.toString(2).replaceAll("0","A").replaceAll("1","B").padStart(51,"A")+"A",
 sender,"tx-type":"pay",note:"x".repeat(512),
 "payment-transaction":{receiver:sender,amount:"18446744073709551615"}
}))
for(let round=100;round<112;round++)responses["/v2/blocks/"+round]={round,timestamp:123,transactions}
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
app=$(docker run -d --read-only --cap-drop ALL --security-opt no-new-privileges --pids-limit 128 --memory 512m -e GOMEMLIMIT=350MiB --cpus 2 -e TRUSTED_PROXIES=127.0.0.1/32 -e SSE_PER_PEER=1 --network "container:$fixture" -e ENABLED_NETWORKS=mainnet -e MAINNET_ALGOD_URL=http://127.0.0.1:8000 -e MAINNET_INDEXER_URL=http://127.0.0.1:8000 "$image")
proxy=$(docker run -d --network "container:$fixture" -v "$PWD/deploy/bussola.conf:/etc/nginx/conf.d/default.conf:ro" nginx:stable-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce)
docker exec "$proxy" nginx -t
docker exec "$fixture" node --input-type=module -e '
import assert from "node:assert/strict"
import http from "node:http"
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
const first=await get("/api/v1/dashboard/stream")
const spoof=await fetch("http://127.0.0.1:8001/api/v1/dashboard/stream",{headers:{"X-Real-IP":"203.0.113.1"}})
assert.equal(spoof.status,503)
// A separate loopback source must arrive in its own bucket through Nginx.
await new Promise((resolve,reject)=>{
 const request=http.get({hostname:"127.0.0.1",port:8001,path:"/api/v1/dashboard/stream",localAddress:"127.0.0.2",signal:AbortSignal.timeout(6000)},res=>{
  res.destroy()
  if(res.statusCode===200)resolve()
  else reject(Error("Second client received "+res.statusCode))
 })
 request.on("error",reject)
})
await first.body.cancel()
await new Promise(resolve=>setTimeout(resolve,200))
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
await new Promise(resolve=>setTimeout(resolve,200))
}
const results=await Promise.all(Array.from({length:12},async(_,i)=>{
 const round=100+i
 const r=await fetch("http://127.0.0.1:8001/api/v1/blocks/"+round,{signal:AbortSignal.timeout(18000)})
 if(r.status===503){
  assert.ok(r.headers.has("Retry-After"))
  await r.body.cancel()
  return false
 }
 assert.equal(r.status,200)
 const block=await r.json()
 assert.equal(block.round,String(round))
 assert.equal(block.transactions.length,3000)
 assert.equal(block.transactions[2999]["payment-transaction"].amount,"18446744073709551615")
 return true
}))
assert.ok(results.some(Boolean))
console.log("Large blocks completed",results.filter(Boolean).length,"of",results.length)

'
docker exec "$app" /bussola healthcheck
docker stop -t 18 "$app" >/dev/null
test "$(docker inspect -f '{{.State.ExitCode}}' "$app")" = 0
