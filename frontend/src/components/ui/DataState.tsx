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
		<Loading />
	);
}

export function Loading({ dashboard = false }: { dashboard?: boolean }) {
	return (
		<div className="loading" role="status">
			<span className="sr-only">Loading…</span>
			{dashboard && (
				<div className="metrics" aria-hidden="true">
					{["round", "time", "rate", "stake"].map((key) => (
						<div className="placeholder" key={key} />
					))}
				</div>
			)}
			<div className={dashboard ? "feeds" : undefined} aria-hidden="true">
				<div className="placeholder" />
				{dashboard && <div className="placeholder" />}
			</div>
		</div>
	);
}
