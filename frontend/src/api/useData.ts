import { useEffect, useRef, useState } from "react";
import { acceptsRound } from "./freshness.ts";
import { subscribe } from "./live.ts";
import { requestLifecycle } from "./requestLifecycle.ts";
import { ApiFailure, type RequestSpec, type StreamSpec } from "./transport.ts";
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
	const accepted = useRef<{ url: string; round?: bigint }>(undefined);
	const validateEvent = stream?.validate;
	const streamURL = stream?.streamURL;
	useEffect(() => {
		let stop = () => {};
		function start() {
			stop();
			if (document.hidden) return;
			const ctrl = new AbortController();
			function receive(value: T) {
				if (streamURL || paused) {
					if (
						!acceptsRound(
							accepted.current?.url === url
								? accepted.current.round
								: undefined,
							value,
						)
					) {
						setError("Older network data ignored");
						return;
					}
					accepted.current = {
						url,
						round:
							"round" in value && typeof value.round === "string"
								? BigInt(value.round)
								: undefined,
					};
				}
				setStatus(undefined);

				setData(value);
				setLoading(false);
				setUpdated(new Date());
				setError("");
			}

			const { load, accept } = requestLifecycle(
				{ url, body, validate },
				ctrl.signal,
				receive,
				setLoading,
				setError,
				setStatus,
			);
			refresh.current = load;
			const close = streamURL
				? subscribe<T>(
						streamURL,
						(event) => {
							if (!validateEvent?.(event)) throw new ApiFailure(502);
							accept(event);
						},
						() => {
							setLoading(false);
							setError("Network data unavailable");
						},
						load,
						setMode,
					)
				: undefined;
			if (!streamURL && (!paused || accepted.current?.url !== url)) load();
			else if (paused) setLoading(false);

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
