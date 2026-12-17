import { Link, useLocation, useNavigate } from "react-router-dom";
import * as api from "../../api/generated.ts";
import { networkQuery } from "../../api/transport.ts";
import { useData } from "../../api/useData.ts";
import { Table } from "../../components/ledger/TransactionTable.tsx";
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
	const {
		data: d,
		error,
		state,
		reload,
	} = useData<
		api.TransactionPage | api.HoldingPage | api.AssetPage | api.ApplicationPage
	>(spec);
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
	const rows =
		("assets" in d ? d.assets : "applications" in d ? d.applications : []) ??
		[];
	return (
		<>
			<small role="status">Page {cursors.length + 1}</small>
			{tab === "transactions" ? (
				<Table rows={"transactions" in d ? (d.transactions ?? []) : []} />
			) : (
				<section>
					{rows.map((a) => {
						const app = "id" in a;
						const key = app ? a.id : "index" in a ? a.index : a["asset-id"];
						const p = app ? undefined : a.params;
						const balance = "amount" in a ? a.amount : undefined;
						return (
							<p key={key}>
								<Link
									to={(app ? "/app/" : "/asset/") + key + networkQuery(network)}
								>
									{key} {p?.name}
								</Link>{" "}
								{balance != null &&
									(p?.decimals != null
										? amount(balance, +p.decimals)
										: `${balance} base units`)}{" "}
								{p?.["unit-name"]}{" "}
								{a.params?.creator === id && <Badge>Creator</Badge>}
							</p>
						);
					})}
					{!rows.length && <EmptyState />}
				</section>
			)}
			<Button
				type="button"
				disabled={state === "refreshing" || !cursors.length}
				onClick={() => onPage(cursors.slice(0, -1))}
			>
				Previous
			</Button>
			<Button
				type="button"
				disabled={state === "refreshing" || !d["next-token"]}
				onClick={() => {
					const next = d["next-token"];
					if (next) onPage([...cursors, next]);
				}}
			>
				Next
			</Button>
		</>
	);
}
export function Account({ id, network }: { id: string; network: api.Network }) {
	const location = useLocation(),
		navigate = useNavigate();
	const view = location.state?.account;
	const tab = tabs.find((value) => value === view?.tab) ?? "transactions";
	const type = api.filterValues.find((value) => value === view?.type) ?? "";
	const pages: string[] = Array.isArray(view?.pages) ? view.pages : [];
	function change(tab: Tab, type: string = "", pages: string[] = []) {
		navigate(location.pathname + location.search, {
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
