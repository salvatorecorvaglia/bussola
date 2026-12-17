import { Button, Notice } from "./Controls.tsx";
export function DataState({
	error,
	reload,
}: {
	error: string;
	reload: () => void;
}) {
	return error ? (
		<Notice tone="error">
			{error} <Button onClick={reload}>Retry</Button>
		</Notice>
	) : (
		<Notice>Loading…</Notice>
	);
}
