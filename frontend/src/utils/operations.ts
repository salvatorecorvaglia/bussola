import type { Transaction } from "../api/generated.ts";
export function resource(t: Transaction) {
	const app = t["tx-type"] === "appl";
	if (!app && t["tx-type"] !== "acfg") return;
	const fields = app
		? t["application-transaction"]
		: t["asset-config-transaction"];
	const current = app
		? t["application-transaction"]?.["application-id"]
		: t["asset-config-transaction"]?.["asset-id"];
	const assigned = app
		? t["created-application-index"]
		: t["created-asset-index"];
	const creation = !!(fields || assigned) && !BigInt(current ?? "0");
	return {
		kind: app ? ("app" as const) : ("asset" as const),
		label: app ? "App" : "Asset",
		creation,
		id: creation ? assigned : current,
	};
}
export function operation(t: Transaction) {
	if (t.operation) return t.operation;
	const ref = resource(t);
	if (ref?.creation)
		return ref.kind === "app" ? "Application creation" : "Asset creation";
	return Object.hasOwn(operations, t["tx-type"])
		? operations[t["tx-type"]]
		: t["tx-type"];
}
export const operations: Record<string, string> = {
	pay: "Payment",
	axfer: "Asset transfer",
	appl: "App call",
	acfg: "Asset configuration",
	afrz: "Asset freeze",
	keyreg: "Key registration",
	stpf: "State proof",
	hb: "Heartbeat",
};
