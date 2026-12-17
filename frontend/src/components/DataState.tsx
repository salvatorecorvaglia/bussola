export function DataState({
	error,
	reload,
}: {
	error: string;
	reload: () => void;
}) {
	return error ? (
		<p role="alert">
			{error}{" "}
			<button type="button" onClick={reload}>
				Retry
			</button>
		</p>
	) : (
		<p role="status">Loading…</p>
	);
}
