// @vitest-environment jsdom

import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { acceptsRound } from "../../../frontend/src/api/freshness.ts";
import {
	dashboard,
	dashboardStream,
	validApiError,
	validDashboard,
	validGroup,
	validHoldingPage,
} from "../../../frontend/src/api/generated.ts";
import { useData } from "../../../frontend/src/api/useData.ts";

afterEach(() => {
	cleanup();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});
test("new frames supersede pending HTTP, hidden or paused streams stay closed", async () => {
	const sources: EventSource[] = [];
	class Source extends EventTarget {
		close = vi.fn();
		constructor() {
			super();
			sources.push(this as unknown as EventSource);
		}
	}
	vi.stubGlobal("EventSource", Source);
	let resolve!: (r: Response) => void;
	const response = {
		promise: new Promise<Response>((done) => {
			resolve = done;
		}),
	};
	const http = vi.fn(() => response.promise);
	vi.stubGlobal("fetch", http);
	const hidden = vi.spyOn(document, "hidden", "get").mockReturnValue(false);
	const { result, rerender, unmount } = renderHook(
		(paused: boolean) =>
			useData(dashboard(), paused ? undefined : dashboardStream(), paused),
		{ initialProps: false },
	);
	act(() => {
		result.current.reload();
	});
	const frame = (round: string) =>
		new MessageEvent("message", {
			data: JSON.stringify({ round, stake: null }),
		});
	act(() => sources[0].onmessage?.(frame("10")));
	await act(async () => {
		resolve(Response.json({ round: "8", stake: null }));
		await response.promise;
	});
	expect(result.current.data.round).toBe("10");
	http.mockImplementationOnce(async () =>
		Response.json({ round: "9", stake: null }),
	);
	await act(async () => {
		await result.current.reload();
	});
	expect(result.current.data.round).toBe("10");
	expect(result.current.error).toContain("Older");
	function visibility(value: boolean) {
		hidden.mockReturnValue(value);
		act(() => {
			document.dispatchEvent(new Event("visibilitychange"));
		});
	}
	visibility(true);
	expect(sources[0].close).toHaveBeenCalledOnce();
	visibility(false);
	expect(sources).toHaveLength(2);
	rerender(true);
	visibility(true);
	visibility(false);
	expect(http).toHaveBeenCalledTimes(2);
	act(() => sources[1].onmessage?.(frame("11")));
	expect(result.current.data.round).toBe("10");
	rerender(false);
	act(() => sources[2].onmessage?.(frame("12")));
	expect(result.current.data.round).toBe("12");
	unmount();
	expect(sources[2].close).toHaveBeenCalledOnce();
});

test("dashboard timestamps and page constraints", () => {
	expect
		.soft(validDashboard({ round: "1", stake: null, asOf: "bad" }))
		.toBe(false);
	expect.soft(validHoldingPage({})).toBe(false);
	expect(
		validHoldingPage({ assets: null, "next-token": "a".repeat(2049) }),
	).toBe(false);
});
test("pause before first frame and retry interrupted initialization", async () => {
	vi.stubGlobal(
		"EventSource",
		class extends EventTarget {
			close() {}
		},
	);
	const http = vi.fn(async () => Response.json({ round: "10", stake: null }));
	vi.stubGlobal("fetch", http);
	const hidden = vi.spyOn(document, "hidden", "get").mockReturnValue(false);
	const { result, rerender } = renderHook(
		(paused: boolean) =>
			useData(dashboard(), paused ? undefined : dashboardStream(), paused),
		{ initialProps: false },
	);
	rerender(true);
	expect(http).toHaveBeenCalledOnce();
	for (const value of [true, false]) {
		hidden.mockReturnValue(value);
		await act(async () => {
			document.dispatchEvent(new Event("visibilitychange"));
		});
	}
	expect(http).toHaveBeenCalledTimes(2);
	expect(result.current.data.round).toBe("10");
	http.mockImplementation(async () =>
		Response.json({ round: "8", stake: null }),
	);
	await act(async () => {
		await result.current.reload();
	});
	expect(result.current.data.round).toBe("10");
});

test("round comparisons retain uint64 precision and accept corrections", () => {
	expect(acceptsRound(9007199254740993n, { round: "9007199254740992" })).toBe(
		false,
	);
	expect(acceptsRound(9007199254740993n, { round: "9007199254740993" })).toBe(
		true,
	);
	expect(
		validDashboard({ round: "1", stake: null, asOf: "2026-02-30T00:00:00Z" }),
	).toBe(false);
	expect(
		validDashboard({ round: "1", stake: null, asOf: "2026-02-28T00:00:00Z" }),
	).toBe(true);
	expect(validApiError({ code: 600, error: "bad" })).toBe(false);
	expect(validGroup({ transactions: [] })).toBe(false);
});
