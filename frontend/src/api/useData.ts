import { useEffect, useRef, useState } from "react";
import { subscribe } from "./live.ts";
import { execute, type RequestSpec, type StreamSpec } from "./transport.ts";
export function useData<T extends object>(
	{ url, body }: RequestSpec<T>,
	stream?: StreamSpec<T>,
) {
	const [data, set] = useState<Partial<T>>({}),
		[loading, busyState] = useState(true),
		[updated, stamp] = useState<Date>(),
		[mode, changeMode] = useState("Connecting"),
		[error, fail] = useState(""),
		refresh = useRef<() => void>(() => {});
	const streamURL = stream?.streamURL;
	useEffect(() => {
		let stop = () => {};
		function start() {
			stop();
			if (document.hidden) return;
			const ctrl = new AbortController();
			let busy = false,
				version = 0;
			function receive(value: T) {
				if (!ctrl.signal.aborted) {
					version++;
					set(value);
					busyState(false);
					stamp(new Date());
					fail("");
				}
			}
			async function load() {
				if (busy || ctrl.signal.aborted) return;
				busy = true;
				busyState(true);
				if (!version) fail("");
				const before = version;
				try {
					const value = await execute<T>({ url, body }, ctrl.signal);
					if (before === version) receive(value);
				} catch (e) {
					if (!ctrl.signal.aborted && before === version)
						fail(e instanceof Error ? e.message : "Request failed");
				} finally {
					busy = false;
					if (!ctrl.signal.aborted) busyState(false);
				}
			}
			refresh.current = load;
			const close = streamURL
				? subscribe<T>(
						streamURL,
						receive,
						() => {
							busyState(false);
							fail("Network data unavailable");
						},
						load,
						changeMode,
					)
				: undefined;
			if (!streamURL) load();
			stop = () => {
				refresh.current = () => {};
				ctrl.abort();
				close?.();
			};
		}
		start();
		document.addEventListener("visibilitychange", start);
		return () => {
			stop();
			document.removeEventListener("visibilitychange", start);
		};
	}, [url, body, streamURL]);
	const stale = ("stale" in data && data.stale) || (error && updated);
	const state = stale
		? "stale"
		: loading
			? updated
				? "refreshing"
				: "loading"
			: error
				? "error"
				: "success";
	return { data, state, mode, updated, error, reload: () => refresh.current() };
}
