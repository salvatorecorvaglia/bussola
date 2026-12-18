import { Link } from "react-router-dom";
import * as api from "../../api/generated.ts";
import { useData } from "../../api/useData.ts";
import { resourcePath } from "../../app/routes.tsx";
import { TransactionTable } from "../../components/ledger/TransactionTable.tsx";
import { Badge, Button, EmptyState } from "../../components/ui/Controls.tsx";
import { DataState } from "../../components/ui/DataState.tsx";
import { amount } from "../../utils/format.ts";
import { operations } from "../../utils/operations.ts";
import { type Tab, tabs, useAccountNavigation } from "./navigation.ts";
import { Pagination } from "./Pagination.tsx";

const collections = {
	assets: api.holdings,
	"created-assets": api.createdAssets,
	"created-applications": api.createdApps,
};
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
	return (
		<>
			<Collection d={d} id={id} tab={tab} network={network} />
			<Pagination
				next={d["next-token"]}
				cursors={cursors}
				onPage={onPage}
				refreshing={state === "refreshing"}
			/>
		</>
	);
}
export function Account({ id, network }: { id: string; network: api.Network }) {
	const { tab, type, pages, change } = useAccountNavigation();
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
