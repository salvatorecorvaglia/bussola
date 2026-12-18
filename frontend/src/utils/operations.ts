import type { Transaction } from "../api/generated.ts";
import { amount } from "./format.ts";

const application = {
	kind: "app",
	label: "App",
	key: "application-id",
	assigned: "created-application-index",
} as const;
const asset = {
	kind: "asset",
	label: "Asset",
	key: "asset-id",
	assigned: "created-asset-index",
} as const;

// Only known ledger contexts can turn a field into a navigation link.
export function resourceKind(context: string, key: string) {
	if (context === "tx") {
		if (key === application.assigned) return application.kind;
		if (key === asset.assigned) return asset.kind;
	}
	if (context === "call" && key === application.key) return application.kind;
	if ((context === "config" || context === "transfer") && key === asset.key)
		return asset.kind;
}

function resource(t: Transaction) {
	switch (t["tx-type"]) {
		case "axfer":
			return {
				...asset,
				creation: false,
				id: t["asset-transfer-transaction"]?.[asset.key],
			};
		case "appl": {
			const call = t["application-transaction"];
			return resolve(
				application,
				call?.[application.key],
				t[application.assigned],
				!!call,
			);
		}
		case "acfg": {
			const config = t["asset-config-transaction"];
			return resolve(asset, config?.[asset.key], t[asset.assigned], !!config);
		}
	}
}

function resolve(
	spec: typeof application | typeof asset,
	current: string | undefined,
	assigned: string | undefined,
	hasPayload: boolean,
) {
	const creation = (hasPayload || !!assigned) && !BigInt(current ?? "0");
	return { ...spec, creation, id: creation ? assigned : current };
}

export function describeTransaction(t: Transaction) {
	const ref = resource(t);
	const type = t["tx-type"];
	const fallback = Object.hasOwn(operations, type) ? operations[type] : type;
	const label =
		t.operation ||
		(ref?.creation
			? ref.kind === "app"
				? "Application creation"
				: "Asset creation"
			: fallback);
	const payment = t["payment-transaction"];
	const transfer = t["asset-transfer-transaction"];
	const transferAmount = transfer?.amount && `${transfer.amount} base units`;
	return {
		label,
		important: /rekey|close|clawback/i.test(label),
		reference:
			ref?.id && BigInt(ref.id) > 0n
				? { kind: ref.kind, id: ref.id, label: `${ref.label} #${ref.id}` }
				: undefined,
		receiver: payment?.receiver ?? transfer?.receiver,
		value: payment?.amount ? `${amount(payment.amount)} ALGO` : transferAmount,
		transferAmount,
	};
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
