import { Ref } from "../components/Reference.tsx";
import { amount, target } from "../util.ts";

function bytes(v: string) {
	try {
		const b = Uint8Array.from(atob(v), (c) => c.charCodeAt(0));
		let text = "";
		try {
			text = new TextDecoder("utf8", { fatal: true }).decode(b);
		} catch {}
		return (
			v +
			" · 0x" +
			Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("") +
			" " +
			(text.trim() && !/\p{Cc}/u.test(text) ? text : "")
		);
	} catch {
		return v;
	}
}
export function Fields({ obj, depth = 0 }: { obj: object; depth?: number }) {
	if (depth > 32) return <>Depth limit reached</>;
	return (
		<dl>
			{Object.entries(obj as Record<string, unknown>).map(([k, v]) => {
				if (v == null || ["inner-txns", "transactions"].includes(k))
					return null;
				const route =
					typeof v !== "string"
						? undefined
						: target(v) === "address"
							? `/address/${v}`
							: k === "group"
								? "/group/" +
									String(v)
										.replaceAll("+", "-")
										.replaceAll("/", "_")
										.replaceAll("=", "")
								: (
										{
											"asset-id": "/asset/",
											id: target(String(v)) === "tx" ? "/tx/" : undefined,
											"application-id": "/app/",
											"confirmed-round": "/block/",
										} as Record<string, string>
									)[k]?.concat?.(v);
				return (
					<div key={k}>
						<dt>{k.replaceAll("-", " ")}</dt>
						<dd>
							{route ? (
								<Ref id={String(v)} to={route} />
							) : typeof v === "object" ? (
								<Fields
									depth={depth + 1}
									obj={
										k === "application-args" && Array.isArray(v)
											? v.map((x) => bytes(String(x)))
											: v
									}
								/>
							) : ["bytes", "key"].includes(k) ? (
								bytes(String(v))
							) : k === "action" ? (
								["", "Set bytes", "Set integer", "Delete"][Number(v)] ||
								String(v)
							) : k === "amount" || k === "fee" || k === "min-balance" ? (
								`${amount(String(v))} ALGO`
							) : (
								String(v)
							)}
						</dd>
					</div>
				);
			})}
		</dl>
	);
}
