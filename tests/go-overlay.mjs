import { readdirSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const tests = fileURLToPath(new URL(".", import.meta.url));
const files = readdirSync(tests).filter((file) => file.endsWith("_test.go"));
if (!files.length) throw Error("No Go tests found");
const Replace = Object.fromEntries(
	files.map((file) => [join(tests, "../backend", file), join(tests, file)]),
);
console.log(JSON.stringify({ Replace }));
