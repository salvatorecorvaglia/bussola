import { expect, test } from "vitest";
import {
	describeTransaction,
	resourceKind,
} from "../../../frontend/src/utils/operations.ts";
import { activity, tx } from "../fixtures";

test("full and compact activity resolve the same exact resources", () => {
	const [app, transfer, createApp, createAsset] = activity;
	for (const [row, kind, id] of [
		[app, "app", "42"],
		[transfer, "asset", "89"],
		[createApp, "app", "99"],
		[createAsset, "asset", "77"],
	] as const) {
		expect(describeTransaction(row).reference).toMatchObject({ kind, id });
	}
	expect(
		describeTransaction({
			...transfer,
			"asset-transfer-transaction": { "asset-id": "89" },
		}).reference,
	).toEqual(describeTransaction(transfer).reference);
	expect(
		describeTransaction({
			...createAsset,
			"asset-config-transaction": { "asset-id": "18446744073709551615" },
		}).reference?.id,
	).toBe("18446744073709551615");
	expect(
		describeTransaction({
			...createApp,
			"created-application-index": undefined,
		}).reference,
	).toBeUndefined();
	expect(
		describeTransaction({ ...createApp, "created-application-index": "0" })
			.reference,
	).toBeUndefined();
	expect(
		describeTransaction({ ...app, "application-transaction": undefined }).label,
	).toBe("App call");
});
test("summaries honor provider operations and preserve amounts", () => {
	expect(
		describeTransaction({ ...tx, operation: "ALGO payment and rekey" }),
	).toMatchObject({ important: true, value: "9,007,199,254.740993 ALGO" });
	expect(describeTransaction({ ...tx, "tx-type": "custom" }).label).toBe(
		"custom",
	);
	expect(describeTransaction(activity[1]).value).toBe("1 base units");
	expect(describeTransaction(activity[2]).label).toBe("Application creation");
	expect(describeTransaction(activity[3]).label).toBe("Asset creation");
});
test("inspector links are limited to ledger contexts", () => {
	for (const [context, key, kind] of [
		["call", "application-id", "app"],
		["config", "asset-id", "asset"],
		["transfer", "asset-id", "asset"],
		["tx", "created-application-index", "app"],
		["tx", "created-asset-index", "asset"],
	]) {
		expect(resourceKind(context, key)).toBe(kind);
		expect(resourceKind("extension", key)).toBeUndefined();
	}
});
