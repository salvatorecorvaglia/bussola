import { ApiFailure, execute, type RequestSpec } from "./transport.ts";

// A stream update supersedes an HTTP request that was already in flight.
export function requestLifecycle<T>(
	spec: RequestSpec<T>,
	signal: AbortSignal,
	receive: (data: T) => void,
	setLoading: (active: boolean) => void,
	setError: (message: string) => void,
	setStatus: (code?: number) => void,
) {
	let busy = false,
		version = 0;
	function accept(value: T) {
		if (signal.aborted) return;
		version++;
		receive(value);
	}
	async function load() {
		if (busy || signal.aborted) return;
		busy = true;
		setLoading(true);
		if (!version) setError("");
		const before = version;
		try {
			const value = await execute<T>(spec, signal);
			if (before === version) accept(value);
		} catch (e) {
			if (!signal.aborted && before === version) {
				setStatus(e instanceof ApiFailure ? e.status : undefined);
				setError(e instanceof Error ? e.message : "Request failed");
			}
		} finally {
			busy = false;
			if (!signal.aborted) setLoading(false);
		}
	}
	return { load, accept };
}
