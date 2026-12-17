import { useMemo, useState } from "react";
import { Button } from "../../components/ui/Controls.tsx";

const previewLimit = 16000;
function Preview({ data }: { data: unknown }) {
	const json = useMemo(() => JSON.stringify(data, null, 2), [data]);
	function download() {
		const url = URL.createObjectURL(
			new Blob([json], { type: "application/json" }),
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
