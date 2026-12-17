import { readFileSync } from "node:fs";
import Ajv from "ajv/dist/2020.js";

const spec = JSON.parse(
	readFileSync("../backend/internal/api/openapi.json", "utf8"),
);
const results = JSON.parse(readFileSync("../.cache/responses.json", "utf8"));
const ajv = new Ajv({ strict: false });
ajv.addFormat("date-time", (value) => Number.isFinite(Date.parse(value)));
for (const [url, body] of Object.entries(results)) {
	const path = url.split("?")[0].replace(/^\/blocks\/.+$/, "/blocks/{round}");
	const responses = spec.paths[path].get.responses;
	const response = responses[body.code ?? 200] ?? responses.default;
	const schema = response.content["application/json"].schema;
	if (!ajv.validate({ ...schema, components: spec.components }, body))
		throw Error(`${url} ${ajv.errorsText()}`);
}
