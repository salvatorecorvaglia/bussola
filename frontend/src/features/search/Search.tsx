import { Search as SearchIcon } from "lucide-react";
import { Link } from "react-router-dom";
import type { Network } from "../../api/generated.ts";
import { resourcePath } from "../../app/routes.tsx";
import { Button } from "../../components/ui/Controls.tsx";
import { useSearch } from "./useSearch.ts";
export function Search({
	network,
	home = false,
}: {
	network: Network;
	home?: boolean;
}) {
	const { id, kind, query, first, input, error, resolving, change, submit } =
		useSearch(network);
	return (
		<form
			onKeyDown={(e) => {
				if (e.key === "Escape") {
					change("");
					input.current?.blur();
				}
			}}
			onSubmit={submit}
		>
			<div className="search">
				<SearchIcon size={21} />
				<input
					ref={input}
					aria-label="Search Algorand"
					aria-keyshortcuts="Control+k Meta+k"
					aria-description="Search by address, transaction ID, block, asset, application or .algo name"
					placeholder={home ? "Address, ID or .algo name" : "Search Algorand"}
					value={query}
					onChange={(e) => {
						change(e.target.value);
					}}
				/>
				{home ? (
					query ? (
						<Button type="submit">Search</Button>
					) : (
						<kbd>{navigator.platform.includes("Mac") ? "⌘ K" : "Ctrl K"}</kbd>
					)
				) : (
					<Button type="submit">
						Search <kbd>Ctrl/⌘ K</kbd>
					</Button>
				)}
			</div>
			{kind === "number" && (
				<nav aria-label="Resource choices">
					Open {id} as{" "}
					{(["block", "asset", "app"] as const).map((k) => (
						<Link
							onKeyDown={(event) => {
								if (event.key !== "ArrowRight" && event.key !== "ArrowLeft")
									return;
								event.preventDefault();
								const links =
									event.currentTarget.parentElement?.querySelectorAll("a");
								if (links)
									links[
										(Array.from(links).indexOf(event.currentTarget) +
											(event.key === "ArrowRight" ? 1 : -1) +
											links.length) %
											links.length
									].focus();
							}}
							ref={k === "block" ? first : undefined}
							key={k}
							to={resourcePath(k, BigInt(id), network)}
						>
							{k}
						</Link>
					))}
				</nav>
			)}
			{resolving && <small role="status">Resolving name…</small>}
			{error && <small role="alert">{error}</small>}
		</form>
	);
}
