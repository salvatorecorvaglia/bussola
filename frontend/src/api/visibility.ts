const listeners = new Set<() => void>();
function notify() {
	for (const listener of listeners) listener();
}
export function onVisibility(listener: () => void) {
	if (!listeners.size) document.addEventListener("visibilitychange", notify);
	listeners.add(listener);
	return () => {
		listeners.delete(listener);
		if (!listeners.size)
			document.removeEventListener("visibilitychange", notify);
	};
}
