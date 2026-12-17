import { useState } from "react";
export function Raw({ data }: { data: unknown }) {
	const [open, expand] = useState(false);
	return (
		<details onToggle={(e) => expand(e.currentTarget.open)}>
			<summary>JSON</summary>
			{open && <pre>{JSON.stringify(data, null, 2)}</pre>}
		</details>
	);
}
