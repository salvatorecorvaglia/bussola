import { useEffect, useRef, useState } from "react";
import { subscribe } from "./live.ts";
import {
	ApiFailure,
	execute,
	type RequestSpec,
	type StreamSpec,
} from "./transport.ts";
import { onVisibility } from "./visibility.ts";
export function useData<T extends object>(
	{ url, body, validate }: RequestSpec<T>,
	stream?: StreamSpec<T>,
	paused = false,
) {
	const [data, setData] = useState<Partial<T>>({}),
		[loading, setLoading] = useState(true),
		[updated, setUpdated] = useState<Date>(),
		[mode, setMode] = useState("Connecting"),
		[error, setError] = useState(""),
		refresh = useRef<() => void>(() => {});
	const [status, setStatus] = useState<number>();
	const initialized = useRef(false);
	const validateEvent = stream?.validate;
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
					setStatus(undefined);
					version++;
					setData(value);
					setLoading(false);
					setUpdated(new Date());
					setError("");
				}
			}
			async function load() {
				if (busy || ctrl.signal.aborted) return;
				busy = true;
				setLoading(true);
				if (!version) setError("");
				const before = version;
				try {
					const value = await execute<T>({ url, body, validate }, ctrl.signal);
					if (before === version) receive(value);
				} catch (e) {
					if (!ctrl.signal.aborted && before === version) {
						setStatus(e instanceof ApiFailure ? e.status : undefined);
						setError(e instanceof Error ? e.message : "Request failed");
					}
				} finally {
					busy = false;
					if (!ctrl.signal.aborted) setLoading(false);
				}
			}
			refresh.current = load;
			const close = streamURL
				? subscribe<T>(
						streamURL,
						(event) => {
							if (!validateEvent?.(event)) throw new ApiFailure(502);
							receive(event);
						},
						() => {
							setLoading(false);
							setError("Network data unavailable");
						},
						load,
						setMode,
					)
				: undefined;
			if (!streamURL && (!paused || !initialized.current)) load();
			else if (paused) setLoading(false);
			initialized.current = true;
			stop = () => {
				refresh.current = () => {};
				ctrl.abort();
				close?.();
			};
		}
		start();
		const unsubscribe = onVisibility(start);
		return () => {
			stop();
			unsubscribe();
		};
	}, [url, body, streamURL, paused, validate, validateEvent]);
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
	return {
		status,
		data,
		state,
		mode,
		updated,
		error,
		reload: () => refresh.current(),
	};
}
