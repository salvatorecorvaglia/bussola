import { useMemo, useState } from "react";
import { Button } from "../../components/ui/Controls.tsx";

const previewLimit = 16000;
// Walk JSON values only until the preview and one truncation character fit.
export function preview(data: unknown) {
	let out = "";
	const append = (part: string) => {
		out += part.slice(0, previewLimit + 1 - out.length);
	};
	function visit(value: unknown, indent: string) {
		if (out.length > previewLimit) return;
		if (value === null || typeof value !== "object") {
			append(
				JSON.stringify(
					typeof value === "string" ? value.slice(0, previewLimit + 1) : value,
				),
			);
			return;
		}
		const list = Array.isArray(value);
		append(list ? "[" : "{");
		const next = `${indent}  `;
		let first = true;
		if (list) {
			for (let i = 0; i < value.length && out.length <= previewLimit; i++) {
				append(`${i ? "," : ""}\n${next}`);
				first = false;
				visit(value[i], next);
			}
		} else
			for (const key in value) {
				if (out.length > previewLimit) return;
				if (!Object.hasOwn(value, key)) continue;
				append(`${first ? "" : ","}\n${next}`);
				first = false;
				append(`${JSON.stringify(key.slice(0, previewLimit + 1))}: `);
				visit((value as Record<string, unknown>)[key], next);
			}
		if (!first) append(`\n${indent}`);
		append(list ? "]" : "}");
	}
	visit(data, "");
	return out;
}
function Preview({ data }: { data: unknown }) {
	const json = useMemo(() => preview(data), [data]);
	function download() {
		const url = URL.createObjectURL(
			new Blob([JSON.stringify(data, null, 2)], { type: "application/json" }),
		);
		const link = document.createElement("a");
		link.href = url;
		link.download = "bussola.json";
		link.click();
		setTimeout(() => URL.revokeObjectURL(url), 1000);
	}
	return (
		<>
			{json.length > previewLimit && (
				<p>
					Preview truncated.{" "}
					<Button type="button" onClick={download}>
						Download full JSON
					</Button>
				</p>
			)}
			<pre>{json.slice(0, previewLimit)}</pre>
		</>
	);
}
export function Raw({ data }: { data: unknown }) {
	const [open, setOpen] = useState(false);
	return (
		<details onToggle={(e) => setOpen(e.currentTarget.open)}>
			<summary>JSON</summary>
			{open && <Preview data={data} />}
		</details>
	);
}
