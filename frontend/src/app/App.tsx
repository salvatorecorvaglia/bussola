import * as Select from "@radix-ui/react-select";
import { Check, ChevronDown, Moon, Sun } from "lucide-react";
import { useEffect, useState } from "react";
import { Link, useLocation, useNavigate } from "react-router-dom";
import logo from "../../../resources/bussola.svg?no-inline";
import { networks, networkValues } from "../api/generated.ts";
import { useData } from "../api/useData.ts";
import { DataState } from "../components/ui/DataState.tsx";
import { Home } from "../features/dashboard/Home.tsx";
import { Detail } from "../features/inspector/Detail.tsx";
import { ErrorBoundary } from "./ErrorBoundary.tsx";
import { preference } from "./preferences.ts";
import { route } from "./routes.tsx";
export function App() {
	const [light, setLight] = useState(() => preference("theme") === "light");
	const { data, error, reload, state } = useData(networks());
	const enabled = networkValues.filter((n) => data.networks?.includes(n));
	const { pathname, search } = useLocation(),
		go = useNavigate();
	const { page, kind, id } = route(pathname);
	const explicit = new URLSearchParams(search).get("network");
	const requested = explicit ?? preference("network") ?? "mainnet",
		network =
			enabled.find((n) => n === requested) ??
			(explicit === null ? enabled[0] : undefined),
		net = `?network=${network}`;
	useEffect(() => {
		document.title = [kind, id, network ?? requested, "Bussola"]
			.filter(Boolean)
			.join(" · ");
		if (network && explicit === null)
			go(pathname + net + (search ? `&${search.slice(1)}` : ""), {
				replace: true,
			});
	}, [explicit, search, net, pathname, go, network, kind, id, requested]);
	if (!network && explicit !== null && enabled.length)
		return (
			<main>
				<h1>Network unavailable</h1>
				<p role="alert">Requested network “{explicit}” is unavailable.</p>
				{enabled.map((name) => (
					<Link key={name} to={`${pathname}?network=${name}`}>
						Open on {name}
					</Link>
				))}
			</main>
		);
	if (!network)
		return (
			<DataState
				error={state === "loading" ? "" : error || "No enabled network"}
				reload={reload}
			/>
		);
	return (
		<div className={light ? "light" : undefined}>
			<ErrorBoundary key={pathname + net}>
				<main>
					<header>
						<Link className="logo" to={`/${net}`}>
							<img src={logo} alt="" width="32" height="32" />
							Bussola
						</Link>
						{page === "home" && (
							<nav aria-label="Explorer">
								<a href="#overview">Overview</a>
								<a href="#blocks">Blocks</a>
								<a href="#transactions">Transactions</a>
							</nav>
						)}
						<Select.Root
							value={network}
							onValueChange={(value) => {
								preference("network", value);
								// The browser URL can advance before React commits the next route.
								const destination = new URL(window.location.href);
								destination.searchParams.set("network", value);
								go(
									destination.pathname + destination.search + destination.hash,
								);
							}}
						>
							<Select.Trigger className="network-trigger" aria-label="Network">
								<Select.Value />
								<Select.Icon asChild>
									<ChevronDown size={16} />
								</Select.Icon>
							</Select.Trigger>
							<Select.Content
								className="network-menu"
								position="popper"
								sideOffset={7}
								align="end"
								collisionPadding={10}
							>
								<Select.Viewport>
									{enabled.map((n) => (
										<Select.Item key={n} value={n} className="network-option">
											<Select.ItemText>
												<span className="network-name" data-network={n}>
													{n === "mainnet" ? "MainNet" : "TestNet"}
												</span>
											</Select.ItemText>
											<Select.ItemIndicator>
												<Check size={16} />
											</Select.ItemIndicator>
										</Select.Item>
									))}
								</Select.Viewport>
							</Select.Content>
						</Select.Root>

						<button
							type="button"
							className="theme"
							aria-label="Light theme"
							aria-pressed={light}
							onClick={() => {
								preference("theme", light ? "dark" : "light");
								setLight(!light);
							}}
						>
							{light ? <Moon size={21} /> : <Sun size={21} />}
						</button>
					</header>
					{page === "home" ? (
						<Home network={network} />
					) : page === "detail" ? (
						<Detail kind={kind} id={id} network={network} />
					) : (
						<>
							<h1>Page not found</h1>
							<Link to={`/${net}`}>Home</Link>
						</>
					)}
				</main>
			</ErrorBoundary>
		</div>
	);
}
