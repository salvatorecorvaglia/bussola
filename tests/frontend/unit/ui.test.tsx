// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, expect, test, vi } from "vitest";
import { subscribe } from "../../../frontend/src/api/live.ts";
import { LedgerReference } from "../../../frontend/src/components/ledger/Reference.tsx";
import { TransactionTable } from "../../../frontend/src/components/ledger/TransactionTable.tsx";
import { DataState } from "../../../frontend/src/components/ui/DataState.tsx";
import { preview } from "../../../frontend/src/features/inspector/Raw.tsx";
import { Search } from "../../../frontend/src/features/search/Search.tsx";

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	vi.useRealTimers();
});
test("numeric search emits canonical network-aware links without precision loss", () => {
	render(
		<MemoryRouter>
			<Search network="testnet" />
		</MemoryRouter>,
	);
	const input = screen.getByRole("textbox");
	fireEvent.change(input, { target: { value: "0009007199254740993" } });
	expect(screen.getByText("block").getAttribute("href")).toBe(
		"/block/9007199254740993?network=testnet",
	);
	fireEvent.change(input, { target: { value: "18446744073709551616" } });
	expect(screen.queryByText("block")).toBeNull();
});
test("error recovery", () => {
	const reload = vi.fn();
	render(<DataState error="Offline" reload={reload} />);
	fireEvent.click(screen.getByText("Retry"));
	expect(reload).toHaveBeenCalledOnce();
});
test.each([true, false])("copy announcement %s", async (ok) => {
	Object.defineProperty(navigator, "clipboard", {
		configurable: true,
		value: {
			writeText: async () => {
				if (!ok) throw Error();
			},
		},
	});
	render(
		<MemoryRouter>
			<LedgerReference id="abc" />
		</MemoryRouter>,
	);
	fireEvent.click(screen.getByLabelText("Copy abc"));
	expect(await screen.findByText(ok ? "Copied" : "Copy failed")).toBeTruthy();
});
test("stream switches to polling, reconnects and cleans up", () => {
	vi.useFakeTimers();
	const poll = vi.fn(),
		receive = vi.fn(),
		failed = vi.fn();
	const sources: EventSource[] = [];
	class Source extends EventTarget {
		close = vi.fn();
		constructor() {
			super();
			sources.push(this as unknown as EventSource);
		}
	}
	vi.stubGlobal("EventSource", Source);
	const close = subscribe("/", receive, failed, poll);
	sources[0].onmessage?.(
		new MessageEvent("message", { data: '{"round":"3"}' }),
	);
	expect(receive).toHaveBeenCalledWith({ round: "3" });
	sources[0].dispatchEvent(new Event("unavailable"));
	expect(failed).toHaveBeenCalledOnce();
	sources[0].onerror?.(new Event("error"));
	expect(poll).toHaveBeenCalledOnce();
	vi.advanceTimersByTime(30000);
	expect(sources.length).toBe(2);
	sources[1].onerror?.(new Event("error"));
	vi.advanceTimersByTime(30000);
	sources[2].onmessage?.(
		new MessageEvent("message", { data: '{"round":"4"}' }),
	);
	expect(receive).toHaveBeenLastCalledWith({ round: "4" });
	close();
	expect(vi.getTimerCount()).toBe(0);
});

test("created resources link to assigned IDs", () => {
	const rows = [
		{
			id: "A",
			sender: "A",
			"tx-type": "appl",
			"application-transaction": { "application-id": "0" },
			"created-application-index": "101",
		},
		{ id: "B", sender: "A", "tx-type": "acfg", "created-asset-index": "102" },
	];
	render(
		<MemoryRouter>
			<TransactionTable rows={rows} />
		</MemoryRouter>,
	);
	expect(screen.queryByText("App #0")).toBeNull();
	expect(screen.getByText("App #101").getAttribute("href")).toBe("/app/101");
	expect(screen.getByText("Asset #102").getAttribute("href")).toBe(
		"/asset/102",
	);
});

test("preview stops before traversing omitted records", () => {
	const small = { a: [true, null, { text: "a\nb" }] };
	expect(preview(small)).toBe(JSON.stringify(small, null, 2));
	const long = {
		value: "x".repeat(12000000),
		get omitted() {
			throw Error("traversed omitted record");
		},
	};
	expect(preview(long).length).toBe(16001);
});
