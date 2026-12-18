import { readFileSync } from "node:fs";
import Ajv from "ajv/dist/2020.js";

const spec = JSON.parse(
	readFileSync("../backend/internal/api/openapi.json", "utf8"),
);
const results = JSON.parse(readFileSync("../.cache/responses.json", "utf8"));
const ajv = new Ajv({ strict: false });
ajv.addFormat("date-time", (value) => Number.isFinite(Date.parse(value)));
const covered = new Set();
for (const [url, body] of Object.entries(results)) {
	const path = url.split("?")[0];
	const template = Object.keys(spec.paths).find((pattern) =>
		new RegExp("^" + pattern.replace(/\{[^}]+\}/g, "[^/]+") + "$").test(path),
	);
	if (!template) throw Error(url);
	const method = path === "/abi/decode" ? "post" : "get";
	const responses = spec.paths[template][method].responses;
	const response = responses[body.code ?? 200] ?? responses.default;
	const schema =
		response.content["application/json"]?.schema ??
		response.content["text/event-stream"]["x-event-schema"];
	if (!ajv.validate({ ...schema, components: spec.components }, body))
		throw Error(url + " " + ajv.errorsText());
	if (!body.code) covered.add(method + " " + template);
}
for (const [path, methods] of Object.entries(spec.paths))
	for (const method of Object.keys(methods))
		if (!covered.has(method + " " + path)) throw Error("Missing " + path);
console.log(covered.size + " operations validated");
