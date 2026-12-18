import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";

const spec = JSON.parse(
	readFileSync("../backend/internal/api/openapi.json", "utf8"),
);
const schemas = spec.components.schemas;
const quote = JSON.stringify;
function type(s) {
	if (s.$ref) {
		const name = s.$ref.split("/").at(-1);
		if (!Object.hasOwn(schemas, name)) throw Error(s.$ref);
		return name;
	}
	if (s.enum) return s.enum.map((x) => quote(x)).join(" | ");
	if (s.allOf) return s.allOf.map(type).join(" & ");
	if (s.anyOf) return s.anyOf.map(type).join(" | ");
	switch (s.type) {
		case "array":
			return `Array<${type(s.items)}>`;
		case "object":
			return (
				"{" +
				Object.entries(s.properties)
					.map(
						([k, v]) =>
							`${quote(k) + (s.required?.includes(k) ? "" : "?")}:${type(v)}`,
					)
					.join(";") +
				"}"
			);
		case "integer":
			return "number";
		case "null":
		case "string":
		case "boolean":
		case "number":
			return s.type;
		default:
			throw Error(`Unsupported schema: ${quote(s)}`);
	}
}
const lines = [
	"// Generated from OpenAPI. Run pnpm gen:api to update.",
	'import {request,segment,streamRequest} from "./transport.ts"',
];
for (const [name, s] of Object.entries(schemas))
	lines.push(`export type ${name} = ${type(s)};`);
for (const name of ["Network", "Filter"])
	lines.push(
		`export const ${name.toLowerCase()}Values=${quote(schemas[name].enum)} as const;`,
	);
// Emit ordinary functions so runtime validation works under a strict CSP.
function guard(schema, value = "value", depth = "depth") {
	if (schema.$ref) return `valid${type(schema)}(${value},${depth}+1)`;
	if (schema.enum)
		return `typeof ${value}==="string"&&${quote(schema.enum)}.includes(${value})`;
	if (schema.anyOf || schema.allOf)
		return (
			"(" +
			(schema.anyOf ?? schema.allOf)
				.map((item) => `(${guard(item, value, depth)})`)
				.join(schema.anyOf ? "||" : "&&") +
			")"
		);
	switch (schema.type) {
		case "array":
			return `Array.isArray(${value})${schema.minItems != null ? `&&${value}.length>=${schema.minItems}` : ""}&&${value}.every(item=>${guard(schema.items, "item", depth)})`;
		case "object": {
			const checks = [`isObject(${value})`];
			for (const [key, property] of Object.entries(schema.properties)) {
				const access = /^[a-zA-Z]+$/.test(key)
					? `${value}.${key}`
					: `${value}[${quote(key)}]`;
				const required = schema.required?.includes(key);
				checks.push(
					"(" +
						(required ? "" : `${access}===undefined||`) +
						guard(property, access, depth) +
						")",
				);
			}
			return checks.join("&&");
		}
		case "string":
			return (
				`typeof ${value}==="string"` +
				(schema.maxLength != null
					? "&&new TextEncoder().encode(" +
						value +
						").length<=" +
						schema.maxLength
					: "") +
				(schema.format === "date-time" ? `&&validTimestamp(${value})` : "") +
				(schema.pattern ? `&&/${schema.pattern}/.test(${value})` : "")
			);
		case "number":
		case "integer":
			return `typeof ${value}==="number"&&${schema.type === "integer" ? "Number.isInteger" : "Number.isFinite"}(${value})${schema.minimum != null ? `&&${value}>=${schema.minimum}` : ""}${schema.maximum != null ? `&&${value}<=${schema.maximum}` : ""}`;

		case "boolean":
			return `typeof ${value}==="boolean"`;
		case "null":
			return `${value}===null`;
		default:
			throw Error(quote(schema));
	}
}
lines.push(String.raw`function validTimestamp(value:string){
if(!/^\d{4}-\d\d-\d\dT(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)$/i.test(value)||!Number.isFinite(Date.parse(value)))return false;
return new Date(value.slice(0,10)).toISOString().startsWith(value.slice(0,10))
}`);
lines.push(
	'function isObject(value:unknown):value is Record<string,unknown>{return typeof value==="object"&&value!==null&&!Array.isArray(value)}',
);
for (const [name, schema] of Object.entries(schemas)) {
	lines.push(
		`export function valid${name}(value:unknown,depth=0):value is ${name}{return depth<=80&&(${guard(schema)})${name === "UInt" ? "&&BigInt(value)<=18446744073709551615n" : ""}}`,
	);
}
const ids = new Set();
for (const [path, methods] of Object.entries(spec.paths)) {
	for (const [method, op] of Object.entries(methods)) {
		const id = op.operationId;
		if (ids.has(id) || !["get", "post"].includes(method)) throw Error(id);
		ids.add(id);
		const fields = [],
			query = [];
		let url = spec.servers[0].url + path;
		for (const p of op.parameters) {
			fields.push(`${p.name + (p.required ? "" : "?")}:${type(p.schema)}`);
			if (p.in === "query") query.push(`${p.name}:params.${p.name}`);
			else if (p.in === "path" && url.includes(`{${p.name}}`))
				url = url.replace(`{${p.name}}`, `\${segment(params.${p.name})}`);
			else throw Error(p.name);
		}
		if (op.requestBody)
			fields.push(
				`body:${type(op.requestBody.content["application/json"].schema)}`,
			);
		const content = op.responses[200].content;
		const stream = content["text/event-stream"];
		const result = type(
			stream ? stream["x-event-schema"] : content["application/json"].schema,
		);
		const args = fields.length
			? "params:{" +
				fields.join(";") +
				"}" +
				(op.parameters.some((p) => p.required) || op.requestBody ? "" : "={} ")
			: "";
		lines.push(
			`export function ${id}(${args}){return ${stream ? "streamRequest" : "request"}<${result}>(\`${url}\`,{${query.join(",")}},valid${result}${method === "post" ? ",params.body" : ""})}`,
		);
	}
}
const file = "src/api/generated.ts";
const output = execFileSync("biome", ["format", "--stdin-file-path", file], {
	input: lines.join("\n"),
	encoding: "utf8",
});
if (process.argv.includes("--check")) {
	if (readFileSync(file, "utf8") !== output)
		throw Error("Generated client is stale. Run pnpm gen:api.");
} else writeFileSync(file, output);
