// @vitest-environment jsdom
import {
	cleanup,
	fireEvent,
	render,
	screen,
	waitFor,
} from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, expect, test, vi } from "vitest";
import { ApiFailure } from "../../../frontend/src/api/transport.ts";
import { App } from "../../../frontend/src/app/App.tsx";

const address = "A".repeat(58),
	id = "B".repeat(52),
	group = "A".repeat(43);
const pay = {
	sender: address,
	id,
	"tx-type": "pay",
	"confirmed-round": "7",
	fee: "1000",
	"payment-transaction": { amount: "9007199254740993", receiver: address },
};
const creation = {
	sender: address,
	id,
	"tx-type": "appl",
	"created-application-index": "101",
	"application-transaction": {
		"application-id": "0",
		"application-args": ["wa0Rlw==", "gA=="],
	},
	"inner-txns": [pay],
};
const asset = {
	index: "3",
	params: {
		creator: address,
		total: "12345",
		decimals: "2",
		name: "Sample",
		"unit-name": "USD",
	},
};
const application = { id: "101", params: { creator: address } };
function searchForm(input: HTMLElement) {
	const form = input.closest("form");
	if (!form) throw Error("Missing search form");
	return form;
}
function mount(path: string, overrides: Record<string, unknown> = {}) {
	localStorage.setItem("live", "false");
	const data: Record<string, unknown> = {
		networks: { networks: ["mainnet", "testnet"] },
		dashboard: {
			round: "7",
			stake: "1000000",
			seconds: 2,
			tps: 3,
			blocks: [{ round: "7", timestamp: "50", count: "1" }],
			transactions: [creation],
		},
		[`accounts/${address}`]: {
			address,
			amount: "1000001",
			"min-balance": "100000",
		},
		[`accounts/${address}/transactions`]: {
			transactions: [pay],
			"next-token": "repeat",
		},
		[`accounts/${address}/assets`]: {
			assets: [
				{ "asset-id": "3", amount: "12345", params: asset.params },
				{ "asset-id": "4", amount: "9007199254740993" },
			],
		},
		[`accounts/${address}/created-assets`]: { assets: [asset] },
		[`accounts/${address}/created-applications`]: {
			applications: [application],
		},
		[`transactions/${id}`]: { transaction: creation },
		[`groups/${group}`]: { orderUnknown: true, transactions: [pay] },
		"blocks/7": { round: "7", timestamp: "50", transactions: [pay] },
		"assets/3": { asset },
		"applications/101": { application },
		"nfd/alice.algo": { address },
		"abi/decode": { signature: "flag(bool)void", values: ["true"] },
		...overrides,
	};
	const http = vi.fn(async (url: string, init: RequestInit) => {
		const key = url.split("?")[0].slice(8);
		if (key === "abi/decode")
			expect(JSON.parse(String(init.body))).toEqual({
				signature: "flag(bool)void",
				args: ["wa0Rlw==", "gA=="],
			});
		const result = data[key];
		return result && typeof result !== "number"
			? Response.json(result)
			: Response.json({}, { status: Number(result ?? 404) });
	});
	vi.stubGlobal("fetch", http);
	render(
		<MemoryRouter initialEntries={[path]}>
			<App />
		</MemoryRouter>,
	);
	return http;
}
afterEach(() => {
	cleanup();
	localStorage.clear();
	vi.unstubAllGlobals();
});

test("paused feed, exact creation links, nested calls and ABI decoding", async () => {
	const http = mount("/?network=testnet");
	expect(
		(await screen.findByText("#7")).closest("a")?.getAttribute("href"),
	).toBe("/block/7?network=testnet");
	fireEvent.click(screen.getByText("Transactions"));
	expect(screen.getByText("App #101").getAttribute("href")).toBe(
		"/app/101?network=testnet",
	);
	fireEvent.click(screen.getByLabelText("Refresh activity"));
	await waitFor(() =>
		expect(
			http.mock.calls.filter(([url]) => url.includes("dashboard")),
		).toHaveLength(2),
	);
	fireEvent.click(screen.getByRole("link", { name: /^BBBB/ }));
	const input = await screen.findByLabelText("ARC-4 signature");
	fireEvent.change(input, { target: { value: "flag(bool)void" } });
	fireEvent.click(screen.getByText("Decode"));
	await screen.findByText(/Argument 1 = true/);
	fireEvent.change(input, { target: { value: "changed" } });
	expect(screen.queryByText(/Argument 1 = true/)).toBeNull();
	fireEvent.click(screen.getByText(/Depth 1/));
	await screen.findByText("payment transaction");
	for (const field of screen.getAllByText("Fields")) fireEvent.click(field);
	await screen.findByText("9,007,199,254.740993 ALGO");
	fireEvent.click(screen.getByRole("link", { name: "101" }));
	fireEvent.click(await screen.findByText("Fields"));
	await screen.findByText("creator");
});
test("history pagination, exact holdings, created resources and supply", async () => {
	const http = mount(`/address/${address}?network=mainnet`);
	await screen.findByText("1.000001 ALGO");
	fireEvent.change(await screen.findByLabelText("Transaction type"), {
		target: { value: "stpf" },
	});
	fireEvent.click(await screen.findByRole("button", { name: "Next" }));
	await screen.findByText("Restart history");
	expect(
		http.mock.calls.some(
			([url]) => url.includes("type=stpf") && url.includes("next=repeat"),
		),
	).toBe(true);
	fireEvent.click(screen.getByText("Restart history"));
	await screen.findByText("Page 1");
	fireEvent.click(screen.getByText("assets"));
	await screen.findByText(/9007199254740993 base units/);
	expect(screen.getByText(/123\.45 USD/)).toBeTruthy();
	fireEvent.click(screen.getByText("created applications"));
	await screen.findByRole("link", { name: "101" });
	fireEvent.click(screen.getByText("created assets"));
	fireEvent.click(await screen.findByText("3 Sample"));
	await screen.findByText("123.45");
});
test("numeric keyboard choices, group order, unavailable block", async () => {
	mount(`/group/${group}?network=mainnet`);
	await screen.findByText(/Transaction order unavailable/);
	const input = screen.getByRole("textbox", { name: "Search Algorand" });
	fireEvent.change(input, { target: { value: "7" } });
	fireEvent.submit(searchForm(input));
	const block = screen.getByText("block");
	expect(document.activeElement).toBe(block);
	fireEvent.keyDown(block, { key: "ArrowRight" });
	expect(document.activeElement).toBe(screen.getByText("asset"));
	fireEvent.click(block);
	await screen.findByText("1 top-level transactions");
	fireEvent.click(screen.getByText("Next"));
	await screen.findByText(/Block unavailable/);
	fireEvent.click(screen.getByText("Retry"));
	await screen.findByRole("alert");
});
test("opaque extensions never become amounts or ledger links", async () => {
	mount(`/tx/${id}?network=mainnet`, {
		[`transactions/${id}`]: {
			transaction: {
				sender: address,
				id,
				"tx-type": "axfer",
				"asset-transfer-transaction": { "asset-id": "3", amount: "42" },
				extension: {
					"asset-id": "999",
					fee: "1000000",
					amount: "1234567",
					group: "../../",
				},
			},
		},
	});
	await screen.findByText(/42 base units/);
	expect(screen.queryByText("999")).toBeNull();
	for (const field of screen.getAllByText("Fields")) fireEvent.click(field);
	await screen.findByText("999");
	expect(screen.getByText("3").closest("a")?.getAttribute("href")).toContain(
		"/asset/3",
	);
	expect(screen.getByText("999").closest("a")).toBeNull();
	expect(screen.getByText("1234567")).toBeTruthy();
	expect(screen.getByText("../../").closest("a")).toBeNull();
});
test("name resolution and keyboard reset", async () => {
	mount("/");
	const input = await screen.findByRole("textbox", { name: "Search Algorand" });
	fireEvent.keyDown(document, { key: "k", ctrlKey: true });
	expect(document.activeElement).toBe(input);
	fireEvent.change(input, { target: { value: "!" } });
	fireEvent.submit(searchForm(input));
	await screen.findByRole("alert");
	fireEvent.keyDown(document, { key: "Escape" });
	expect(screen.queryByRole("alert")).not.toBeNull();
	fireEvent.keyDown(input, { key: "Escape" });
	expect(screen.queryByRole("alert")).toBeNull();
	fireEvent.change(input, { target: { value: "alice.algo" } });
	fireEvent.submit(searchForm(input));
	await screen.findByLabelText("Transaction type");
});
test.each([
	["/missing", "Page not found"],
	["/?network=unknown", "Network unavailable"],
])("invalid routes %s", async (path, label) => {
	mount(path);
	await screen.findByText(label);
});
test.each([
	"abi/decode",
	"dashboard",
	"assets/1",
	"applications/1",
	"accounts/A/assets",
	"blocks/2",
	"nfd/a.algo",
])("contextual 400 on %s", (url) => {
	expect(new ApiFailure(400, `/api/v1/${url}`).message).not.toContain(
		"checksum",
	);
});

test.each([
	[404, "Name not found on this network"],
	[429, "Rate limited. Try again shortly."],
	[504, "Network request timed out"],
] as const)("name resolution reports %i", async (status, message) => {
	mount("/", { "nfd/alice.algo": status });
	const input = await screen.findByLabelText("Search Algorand");
	fireEvent.change(input, { target: { value: "alice.algo" } });
	fireEvent.submit(searchForm(input));
	await screen.findByText(message);
});
test("disclosed application arguments show bytes without interpreting extensions", async () => {
	mount("/tx/" + id);
	fireEvent.click(await screen.findByText("Fields"));
	fireEvent.click(await screen.findByText("2 items"));
	await screen.findByText(/0x80/);
});
test("ABI errors are recoverable", async () => {
	mount("/tx/" + id, { "abi/decode": 400 });
	const input = await screen.findByLabelText("ARC-4 signature");
	fireEvent.change(input, { target: { value: "flag(bool)void" } });
	fireEvent.click(screen.getByText("Decode"));
	await screen.findByText("Unsupported signature or argument mismatch");
	fireEvent.change(input, { target: { value: "alternate()void" } });
	expect(
		screen.queryByText("Unsupported signature or argument mismatch"),
	).toBeNull();
});
