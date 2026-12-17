import { useEffect } from "react";
import { createRoot } from "react-dom/client";
import {
	BrowserRouter,
	Link,
	useLocation,
	useNavigate,
} from "react-router-dom";
import "./style.css";

import { networks, networkValues } from "./api/generated.ts";
import { useData } from "./api/useData.ts";
import { LocalNFD, preference } from "./app/preferences.ts";
import { DataState } from "./components/DataState.tsx";
import { Detail, isKind } from "./Detail.tsx";
import { ErrorBoundary } from "./ErrorBoundary.tsx";
import { Home } from "./Home.tsx";
export function App() {
	const { data, error, reload, state } = useData(networks());
	const enabled = networkValues.filter((n) => data.networks?.includes(n));
	const { pathname, search } = useLocation(),
		go = useNavigate();
	const [, kind, id] = pathname.split("/");
	const requested =
			new URLSearchParams(search).get("network") ||
			preference("network") ||
			"mainnet",
		network = enabled.find((n) => n === requested) ?? enabled[0],
		net = `?network=${network}`;
	useEffect(() => {
		if (network && search !== net) go(pathname + net, { replace: true });
	}, [search, net, pathname, go, network]);
	if (!network)
		return (
			<DataState
				error={state === "loading" ? "" : error || "No enabled network"}
				reload={reload}
			/>
		);
	return (
		<div>
			<ErrorBoundary key={pathname + net}>
				<LocalNFD.Provider value={!!data.localNFD}>
					<main>
						<header>
							{kind ? (
								<Link className="logo" to={`/${net}`}>
									Bussola
								</Link>
							) : (
								<span>Algorand explorer</span>
							)}
							<select
								aria-label="Network"
								value={network}
								onChange={(e) => {
									preference("network", e.target.value);
									go(`/?network=${e.target.value}`);
								}}
							>
								{enabled.map((n) => (
									<option key={n} value={n.toLowerCase()}>
										{n[0].toUpperCase() + n.slice(1)}
									</option>
								))}
							</select>{" "}
						</header>
						{!kind ? (
							<Home net={net} />
						) : isKind(kind) && id ? (
							<Detail kind={kind} id={id} net={net} />
						) : (
							"Page not found"
						)}
					</main>
				</LocalNFD.Provider>
			</ErrorBoundary>
		</div>
	);
}
const root = document.getElementById("root");
if (root)
	createRoot(root).render(
		<BrowserRouter>
			<App />
		</BrowserRouter>,
	);
