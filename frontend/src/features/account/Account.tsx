import { Link, useLocation, useNavigate } from "react-router-dom";
import * as api from "../../api/generated.ts";
import { useData } from "../../api/useData.ts";
import { resourcePath } from "../../app/routes.tsx";
import { TransactionTable } from "../../components/ledger/TransactionTable.tsx";
import { Badge, Button, EmptyState } from "../../components/ui/Controls.tsx";
import { DataState } from "../../components/ui/DataState.tsx";
import { amount } from "../../utils/format.ts";
import { operations } from "../../utils/operations.ts";

const collections = {
	assets: api.holdings,
	"created-assets": api.createdAssets,
	"created-applications": api.createdApps,
};
const tabs = [
	"transactions",
	"assets",
	"created-assets",
	"created-applications",
] as const;
type Tab = (typeof tabs)[number];

type Page =
	api.TransactionPage | api.HoldingPage | api.AssetPage | api.ApplicationPage;
function Collection({
	d,
	id,
	tab,
	network,
}: {
	d: Partial<Page>;
	id: string;
	tab: Tab;
	network: api.Network;
}) {
	const rows =
		(tab === "created-applications"
			? "applications" in d
				? d.applications
				: []
			: "assets" in d
				? d.assets
				: []) ?? [];
	return (
		<>
			{tab === "transactions" ? (
				<TransactionTable
					rows={"transactions" in d ? (d.transactions ?? []) : []}
				/>
			) : (
				<section className="holdings">
					{rows.map((a) => {
						const app = "id" in a;
						const key = app ? a.id : "index" in a ? a.index : a["asset-id"];
						const p = app ? undefined : a.params;
						const balance = "amount" in a ? a.amount : undefined;
						return (
							<p key={key}>
								<Link to={resourcePath(app ? "app" : "asset", key, network)}>
									{key} {p?.name}
								</Link>{" "}
								{balance != null &&
									(p?.decimals != null
										? amount(balance, +p.decimals)
										: `${balance} base units (metadata unavailable)`)}{" "}
								{p?.["unit-name"]}{" "}
								{a.params?.creator === id && <Badge>Creator</Badge>}
							</p>
						);
					})}
					{!rows.length && <EmptyState />}
				</section>
			)}
		</>
	);
}
function History({
	network,
	id,
	tab,
	type,
	cursors,
	onPage,
}: {
	network: api.Network;
	id: string;
	tab: Tab;
	type: api.Filter | "";
	cursors: string[];
	onPage: (p: string[]) => void;
}) {
	const params = { address: id, network, next: cursors.at(-1) };
	const spec =
		tab === "transactions"
			? api.history({ ...params, type: type || undefined })
			: collections[tab](params);
	const { data: d, error, state, reload } = useData<Page>(spec);
	if (state === "loading" || error)
		return (
			<>
				<DataState error={error} reload={reload} />
				{cursors.length > 0 && (
					<Button type="button" onClick={() => onPage(cursors.slice(0, -1))}>
						Previous
					</Button>
				)}
			</>
		);
	const repeated = !!d["next-token"] && cursors.includes(d["next-token"]);
	return (
		<>
			<Collection d={d} id={id} tab={tab} network={network} />
			<nav aria-label="Account pages">
				<span role="status">Page {cursors.length + 1}</span>
				<Button
					type="button"
					disabled={state === "refreshing" || !cursors.length}
					onClick={() => onPage(cursors.slice(0, -1))}
				>
					Previous
				</Button>
				<Button
					type="button"
					disabled={state === "refreshing" || !d["next-token"] || repeated}
					onClick={() => {
						const next = d["next-token"];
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
export function Account({ id, network }: { id: string; network: api.Network }) {
	const location = useLocation(),
		navigate = useNavigate();
	const view = location.state?.account;
	const query = new URLSearchParams(location.search);
	const tab =
		tabs.find((value) => value === query.get("tab")) ?? "transactions";
	const type =
		api.filterValues.find((value) => value === query.get("type")) ?? "";
	const pages: string[] =
		view?.tab === tab && view?.type === type && Array.isArray(view?.pages)
			? view.pages
			: [];
	function change(tab: Tab, type: string = "", pages: string[] = []) {
		query.set("tab", tab);
		if (type) query.set("type", type);
		else query.delete("type");
		navigate(`${location.pathname}?${query}`, {
			replace: true,
			state: { account: { tab, type, pages } },
		});
	}
	return (
		<>
			<nav aria-label="Account history">
				{tabs.map((t) => (
					<Button
						type="button"
						key={t}
						aria-pressed={tab === t}
						onClick={() => {
							change(t);
						}}
					>
						{t.replaceAll("-", " ")}
					</Button>
				))}
				{tab === "transactions" && (
					<select
						aria-label="Transaction type"
						value={type}
						onChange={(e) => {
							change(tab, e.target.value);
						}}
					>
						{["", ...api.filterValues].map((t) => (
							<option key={t} value={t}>
								{operations[t] || "All types"}
							</option>
						))}
					</select>
				)}
			</nav>
			<History
				key={tab + type + pages.length}
				id={id}
				network={network}
				tab={tab}
				type={type}
				cursors={pages}
				onPage={(pages) => change(tab, type, pages)}
			/>
		</>
	);
}
