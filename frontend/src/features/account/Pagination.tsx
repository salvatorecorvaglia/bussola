import { Button } from "../../components/ui/Controls.tsx";
export function Pagination({
	cursors,
	onPage,
	next,
	refreshing,
}: {
	cursors: string[];
	onPage: (pages: string[]) => void;
	next?: string;
	refreshing: boolean;
}) {
	const repeated = !!next && cursors.includes(next);
	return (
		<>
			<nav aria-label="Account pages">
				<span role="status">Page {cursors.length + 1}</span>
				<Button
					type="button"
					disabled={refreshing || !cursors.length}
					onClick={() => onPage(cursors.slice(0, -1))}
				>
					Previous
				</Button>
				<Button
					type="button"
					disabled={refreshing || !next || repeated}
					onClick={() => {
						if (next && !repeated) onPage([...cursors, next]);
					}}
				>
					Next
				</Button>
			</nav>
			{repeated && (
				<p role="alert">
					Repeated page token.{" "}
					<Button type="button" onClick={() => onPage([])}>
						Restart history
					</Button>
				</p>
			)}
		</>
	);
}
