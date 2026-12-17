// Use ordinary GETs during an outage and periodically retry the stream.
export function subscribe<T>(
	url: string,
	receive: (data: T) => void,
	failed: () => void,
	poll: () => void,
	mode?: (value: "Connecting" | "Polling" | "Live") => void,
) {
	let source: EventSource | undefined;
	let retry: ReturnType<typeof setTimeout> | undefined;
	let timer: ReturnType<typeof setInterval> | undefined;
	function close() {
		source?.close();
		source = undefined;
		clearTimeout(retry);
		clearInterval(timer);
	}
	function fallback() {
		mode?.("Polling");
		close();
		poll();
		timer = setInterval(poll, 3500);
		if (typeof EventSource !== "undefined") retry = setTimeout(connect, 30000);
	}
	function connect() {
		mode?.("Connecting");
		close();
		if (typeof EventSource === "undefined") return fallback();
		const next = new EventSource(url);
		source = next;
		const arm = () => {
			clearTimeout(retry);
			retry = setTimeout(fallback, 20000);
		};
		arm();
		next.onmessage = (event) => {
			if (source !== next) return;
			try {
				receive(JSON.parse(event.data));
				mode?.("Live");
				arm();
			} catch {
				fallback();
			}
		};
		next.addEventListener("unavailable", () => {
			if (source === next) {
				failed();
				arm();
			}
		});
		next.onerror = () => {
			if (source === next) fallback();
		};
	}
	connect();
	return close;
}
