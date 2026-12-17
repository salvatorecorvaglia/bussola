import { useState } from "react";
import { Link } from "react-router-dom";
import * as api from "./api/generated.ts";
import { networkOf } from "./api/transport.ts";
import { useData } from "./api/useData.ts";
import { DataState } from "./components/DataState.tsx";
import { Table } from "./components/TransactionTable.tsx";
import { amount } from "./util.ts";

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
	net,
	id,
	tab,
	type,
	cursors,
	onPage,
}: {
	net: string;
	id: string;
	tab: Tab;
	type: api.Filter | "";
	cursors: string[];
	onPage: (p: string[]) => void;
}) {
	const params = { address: id, network: networkOf(net), next: cursors.at(-1) };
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
		return <DataState error={error} reload={reload} />;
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
								<Link to={(app ? "/app/" : "/asset/") + key + net}>
									{key} {p?.name}
								</Link>{" "}
								{balance != null &&
									(p?.decimals != null
										? amount(balance, +p.decimals)
										: `${balance} base units`)}{" "}
								{p?.["unit-name"]} {a.params?.creator === id && <b>Creator</b>}
							</p>
						);
					})}
					{!rows.length && "No records"}
				</section>
			)}
			<button
				type="button"
				disabled={state === "refreshing" || !cursors.length}
				onClick={() => onPage(cursors.slice(0, -1))}
			>
				Previous
			</button>
			<button
				type="button"
				disabled={state === "refreshing" || !d["next-token"]}
				onClick={() => {
					const next = d["next-token"];
					if (next) onPage([...cursors, next]);
				}}
			>
				Next
			</button>
		</>
	);
}
export function Account({ id, net }: { id: string; net: string }) {
	const [tab, choose] = useState<Tab>("transactions"),
		[type, filter] = useState<api.Filter | "">(""),
		[pages, page] = useState<string[]>([]);
	return (
		<>
			<nav>
				{tabs.map((t) => (
					<button
						type="button"
						key={t}
						aria-pressed={tab === t}
						onClick={() => {
							choose(t);
							filter("");
							page([]);
						}}
					>
						{t.replaceAll("-", " ")}
					</button>
				))}
				{tab === "transactions" && (
					<select
						aria-label="Transaction type"
						value={type}
						onChange={(e) => {
							filter(e.target.value as api.Filter | "");
							page([]);
						}}
					>
						{["", ...api.filterValues].map((t) => (
							<option key={t} value={t}>
								{t || "All types"}
							</option>
						))}
					</select>
				)}
			</nav>
			<History
				key={tab + type + pages.length}
				id={id}
				net={net}
				tab={tab}
				type={type}
				cursors={pages}
				onPage={page}
			/>
		</>
	);
}
