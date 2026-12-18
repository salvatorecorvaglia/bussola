import { useState } from "react";
import { type Context, childContext, rank, scalar } from "./formatting.tsx";
export function Fields({
	obj,
	depth = 0,
	context,
}: {
	obj: object;
	depth?: number;
	context: Context;
}) {
	if (depth > 32) return <>Depth limit reached</>;
	return (
		<dl>
			{Object.entries(obj as Record<string, unknown>)
				.sort(([a], [b]) => rank(a) - rank(b))
				.map(([key, value]) => {
					if (
						value == null ||
						(context === "tx" && key === "inner-txns") ||
						(context === "block" && key === "transactions")
					)
						return null;
					return (
						<div key={key}>
							<dt>{key.replaceAll("-", " ")}</dt>
							<dd>
								{typeof value === "object" ? (
									<Nested
										value={value}
										depth={depth + 1}
										context={childContext(context, key)}
									/>
								) : (
									scalar(context, key, String(value))
								)}
							</dd>
						</div>
					);
				})}
		</dl>
	);
}

function Nested({
	value,
	depth,
	context,
}: {
	value: object;
	depth: number;
	context: Context;
}) {
	const [open, setOpen] = useState(false);
	return (
		<details onToggle={(e) => setOpen(e.currentTarget.open)}>
			<summary>
				{Array.isArray(value) ? `${value.length} items` : "Fields"}
			</summary>
			{open && <Fields obj={value} depth={depth} context={context} />}
		</details>
	);
}
