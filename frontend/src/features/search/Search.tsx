import { useEffect, useRef, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { type Network, resolve } from "../../api/generated.ts";
import { execute } from "../../api/transport.ts";
import { resourcePath } from "../../app/routes.tsx";
import { Button } from "../../components/ui/Controls.tsx";
import { target } from "../../utils/format.ts";
export function Search({
	network,
	home = false,
}: {
	network: Network;
	home?: boolean;
}) {
	const pending = useRef<AbortController | null>(null);
	const [resolving, setResolving] = useState(false);
	const first = useRef<HTMLAnchorElement>(null);
	const input = useRef<HTMLInputElement>(null),
		[query, setQuery] = useState(""),
		[error, setError] = useState(""),
		go = useNavigate();
	useEffect(() => {
		function key(e: KeyboardEvent) {
			if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
				e.preventDefault();
				input.current?.focus();
			}
			if (e.key === "Escape") {
				pending.current?.abort();
				setResolving(false);
				setQuery("");
				setError("");
				input.current?.blur();
			}
		}
		document.addEventListener("keydown", key);
		return () => {
			pending.current?.abort();
			document.removeEventListener("keydown", key);
		};
	}, []);
	const id = query.trim(),
		kind = target(id);
	return (
		<form
			onSubmit={async (e) => {
				e.preventDefault();
				if (!kind)
					return setError(
						"Enter an Algorand address, transaction ID, number or .algo name",
					);
				if (kind === "number") return first.current?.focus();
				if (kind === "nfd") {
					pending.current?.abort();
					const ctrl = new AbortController();
					pending.current = ctrl;
					setResolving(true);
					setError("");
					try {
						const a = await execute(
							resolve({ name: id.toLowerCase(), network }),
							ctrl.signal,
						);
						if (!ctrl.signal.aborted)
							go(resourcePath("address", a.address, network));
					} catch {
						if (!ctrl.signal.aborted)
							setError("Name could not be resolved on this network");
					} finally {
						if (!ctrl.signal.aborted) setResolving(false);
					}
				} else go(resourcePath(kind, id.toUpperCase(), network));
			}}
		>
			<div className="search">
				<svg
					width="21"
					height="21"
					viewBox="0 0 24 24"
					fill="none"
					stroke="currentColor"
					strokeWidth="2"
					aria-hidden="true"
				>
					<circle cx="10" cy="10" r="7" />
					<path d="m15 15 6 6" />
				</svg>
				<input
					ref={input}
					aria-label="Search Algorand"
					aria-keyshortcuts="Control+k Meta+k"
					placeholder="Search Algorand"
					value={query}
					onChange={(e) => {
						pending.current?.abort();
						setResolving(false);
						setQuery(e.target.value);
						setError("");
					}}
				/>
				{home ? (
					<kbd>{navigator.platform.includes("Mac") ? "⌘ K" : "Ctrl K"}</kbd>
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
			{home && (
				<>
					<div className="hint">
						Transaction ID, address, block, asset, app or .algo name
					</div>
					<div className="actions">
						<Button type="submit">Search Algorand</Button>
						<Button
							type="button"
							onClick={() => {
								const heading = document.getElementById("activity");
								heading?.focus({ preventScroll: true });
								heading?.scrollIntoView({ block: "start" });
							}}
						>
							Chain activity
						</Button>
					</div>
				</>
			)}
		</form>
	);
}
