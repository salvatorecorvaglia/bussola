import { useContext, useEffect, useRef, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { resolve } from "../api/generated.ts";
import { execute, networkOf } from "../api/transport.ts";
import { LocalNFD } from "../app/preferences.ts";
import { target } from "../util.ts";
export function Search({ net, home = false }: { net: string; home?: boolean }) {
	const localNFD = useContext(LocalNFD);
	const pending = useRef<AbortController | null>(null);
	const [resolving, loading] = useState(false);
	const first = useRef<HTMLAnchorElement>(null);
	const input = useRef<HTMLInputElement>(null),
		[v, set] = useState(""),
		[error, fail] = useState(""),
		go = useNavigate();
	useEffect(() => {
		function key(e: KeyboardEvent) {
			if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
				e.preventDefault();
				input.current?.focus();
			}
			if (e.key === "Escape") {
				pending.current?.abort();
				loading(false);
				set("");
				fail("");
				input.current?.blur();
			}
		}
		document.addEventListener("keydown", key);
		return () => {
			pending.current?.abort();
			document.removeEventListener("keydown", key);
		};
	}, []);
	const id = v.trim(),
		kind = target(id);
	return (
		<form
			onSubmit={async (e) => {
				e.preventDefault();
				if (!kind)
					return fail(
						"Enter an Algorand address, transaction ID, number or .algo name",
					);
				if (kind === "number") return first.current?.focus();
				if (kind === "nfd") {
					if (networkOf(net) === "localnet" && !localNFD)
						return fail("Name resolution is disabled on Localnet");
					pending.current?.abort();
					const ctrl = new AbortController();
					pending.current = ctrl;
					loading(true);
					fail("");
					try {
						const a = await execute(
							resolve({ name: id.toLowerCase(), network: networkOf(net) }),
							ctrl.signal,
						);
						if (!ctrl.signal.aborted) go(`/address/${a.address}${net}`);
					} catch {
						if (!ctrl.signal.aborted)
							fail("Name could not be resolved on this network");
					} finally {
						if (!ctrl.signal.aborted) loading(false);
					}
				} else go(`/${kind}/${id.toUpperCase()}${net}`);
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
					placeholder="Search Algorand"
					value={v}
					onChange={(e) => {
						pending.current?.abort();
						loading(false);
						set(e.target.value);
						fail("");
					}}
				/>
				{home ? (
					<kbd>{navigator.platform.includes("Mac") ? "⌘ K" : "Ctrl K"}</kbd>
				) : (
					<button type="submit">Search</button>
				)}
			</div>
			{kind === "number" && (
				<nav>
					Open {id} as{" "}
					{["block", "asset", "app"].map((k) => (
						<Link
							ref={k === "block" ? first : undefined}
							key={k}
							to={`/${k}/${BigInt(id)}${net}`}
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
						<button type="submit">Search Algorand</button>
						<button
							type="button"
							onClick={() => {
								const heading = document.getElementById("activity");
								heading?.focus({ preventScroll: true });
								heading?.scrollIntoView({ block: "start" });
							}}
						>
							Chain activity
						</button>
					</div>
				</>
			)}
		</form>
	);
}
