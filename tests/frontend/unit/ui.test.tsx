// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { afterEach, expect, test, vi } from "vitest";
import { subscribe } from "../../../frontend/src/api/live.ts";
import { Ref } from "../../../frontend/src/components/ledger/Reference.tsx";
import { DataState } from "../../../frontend/src/components/ui/DataState.tsx";
import { target } from "../../../frontend/src/utils/format.ts";

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	vi.useRealTimers();
});
test("exact numeric search boundary", () => {
	expect(target("18446744073709551615")).toBe("number");
	expect(target("18446744073709551616")).toBe("");
	expect(target("0".repeat(21))).toBe("");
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
			<Ref id="abc" />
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
	close();
	expect(vi.getTimerCount()).toBe(0);
});
