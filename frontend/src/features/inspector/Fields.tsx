import { type Kind, resourcePath } from "../../app/routes.tsx";
import { LedgerReference } from "../../components/ledger/Reference.tsx";
import { amount, target, timestampISO } from "../../utils/format.ts";

const priority = [
	"address",
	"amount",
	"min-balance",
	"sender",
	"payment-transaction",
	"asset-transfer-transaction",
	"fee",
	"confirmed-round",
	"application-transaction",
];
function rank(key: string) {
	const index = priority.indexOf(key);
	return index < 0 ? priority.length : index;
}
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
type Context =
	| Kind
	| "payment"
	| "transfer"
	| "config"
	| "call"
	| "params"
	| "arguments"
	| "delta"
	| "extension";
function childContext(context: Context, key: string): Context {
	if (
		(context === "tx" &&
			(key === "global-state-delta" || key === "local-state-delta")) ||
		context === "delta"
	)
		return "delta";
	if (context === "tx") {
		switch (key) {
			case "payment-transaction":
				return "payment";
			case "asset-transfer-transaction":
				return "transfer";
			case "asset-config-transaction":
				return "config";
			case "application-transaction":
				return "call";
		}
	}
	if (context === "call" && key === "application-args") return "arguments";
	if (
		(context === "app" || context === "asset" || context === "config") &&
		key === "params"
	)
		return "params";
	return "extension";
}

function reference(context: Context, key: string, value: string) {
	if (context === "extension" || context === "arguments") return;
	if (
		target(value) === "address" &&
		[
			"address",
			"sender",
			"receiver",
			"proposer",
			"creator",
			"manager",
			"reserve",
			"freeze",
			"clawback",
			"auth-addr",
			"rekey-to",
			"close-to",
			"close-remainder-to",
		].includes(key)
	)
		return resourcePath("address", value);
	if (context === "tx") {
		if (key === "id" && target(value) === "tx")
			return resourcePath("tx", value);
		if (key === "group" && /^[A-Za-z0-9+/]{43}=$/.test(value))
			return resourcePath(
				"group",
				value.slice(0, -1).replaceAll("+", "-").replaceAll("/", "_"),
			);
	}
	if (target(value) !== "number") return;
	if (context === "tx" && key === "confirmed-round")
		return resourcePath("block", value);
	if (!BigInt(value)) return;
	if (
		(context === "tx" && key === "created-application-index") ||
		(context === "call" && key === "application-id")
	)
		return resourcePath("app", value);
	if (
		(context === "tx" && key === "created-asset-index") ||
		((context === "config" || context === "transfer") && key === "asset-id")
	)
		return resourcePath("asset", value);
}

function scalar(context: Context, key: string, value: string) {
	const route = reference(context, key, value);
	if (route) return <LedgerReference id={value} to={route} />;
	if (
		context === "arguments" ||
		(context === "delta" && (key === "bytes" || key === "key"))
	)
		return bytes(value);
	if (context === "delta" && key === "action")
		return ["", "Set bytes", "Set integer", "Delete"][Number(value)] || value;
	if (context === "transfer" && key === "amount") return `${value} base units`;
	if (
		(context === "payment" && key === "amount") ||
		(context === "tx" && key === "fee") ||
		(context === "address" &&
			[
				"amount",
				"min-balance",
				"rewards",
				"pending-rewards",
				"amount-without-pending-rewards",
			].includes(key))
	)
		return `${amount(value)} ALGO`;
	if (
		(context === "block" && key === "timestamp") ||
		(context === "tx" && key === "round-time")
	) {
		const iso = timestampISO(value);
		if (iso)
			return (
				<time dateTime={iso} title={iso}>
					{value}
				</time>
			);
	}
	return value;
}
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
									<details open={depth === 0}>
										<summary>
											{Array.isArray(value)
												? `${value.length} items`
												: "Fields"}
										</summary>
										<Fields
											obj={value}
											depth={depth + 1}
											context={childContext(context, key)}
										/>
									</details>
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
