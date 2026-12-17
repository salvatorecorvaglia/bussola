// @vitest-environment jsdom
import { act, cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import {
	dashboard,
	dashboardStream,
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
	expect(http).toHaveBeenCalledOnce();
	act(() => sources[1].onmessage?.(frame("11")));
	expect(result.current.data.round).toBe("10");
	rerender(false);
	act(() => sources[2].onmessage?.(frame("12")));
	expect(result.current.data.round).toBe("12");
	unmount();
	expect(sources[2].close).toHaveBeenCalledOnce();
});
