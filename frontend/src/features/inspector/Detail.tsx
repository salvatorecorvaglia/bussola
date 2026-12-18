import {
	ArrowLeftRight,
	Box,
	CodeXml,
	Coins,
	Layers,
	Wallet,
} from "lucide-react";
import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import type * as api from "../../api/generated.ts";
import { useData } from "../../api/useData.ts";
import { type Kind, resourcePath, resources } from "../../app/routes.tsx";
import { LedgerReference } from "../../components/ledger/Reference.tsx";
import { TransactionTable } from "../../components/ledger/TransactionTable.tsx";
import { DataState } from "../../components/ui/DataState.tsx";
import { amount, target, utcTime } from "../../utils/format.ts";
import { describeTransaction } from "../../utils/operations.ts";
import { Account } from "../account/Account.tsx";
import { Search } from "../search/Search.tsx";
import { Fields } from "./Fields.tsx";
import { Raw } from "./Raw.tsx";
import { TransactionTree } from "./Tree.tsx";

function transactionCount(rows: api.Transaction[]): number {
	return rows.reduce(
		(total, row) => total + 1 + transactionCount(row["inner-txns"] ?? []),
		0,
	);
}
const icons = {
	address: Wallet,
	block: Box,
	tx: ArrowLeftRight,
	group: Layers,
	asset: Coins,
	app: CodeXml,
};
const labels = {
	address: "Account",
	tx: "Transaction",
	block: "Block",
	asset: "Asset",
	app: "Application",
	group: "Atomic group",
};
type RecordData =
	| api.Account
	| api.Block
	| api.Group
	| api.TransactionResult
	| api.AssetResult
	| api.ApplicationResult;

function overview(
	kind: Kind,
	data: Partial<RecordData>,
	rows: api.Transaction[],
	total: number,
): [string, ReactNode][] {
	const algo = (v?: string) =>
		v == null ? (
			"—"
		) : (
			<>
				{amount(v)} <span>ALGO</span>
			</>
		);
	if (kind === "address" && "amount" in data)
		return [
			["Balance", algo(data.amount)],
			["Minimum balance", algo(data["min-balance"])],
			["Participation", data.status ?? "—"],
		];
	if (kind === "tx" && "transaction" in data && data.transaction) {
		const t = data.transaction;
		return [
			["Operation", describeTransaction(t).label],
			["Fee", algo(t.fee)],
			[
				"Confirmed round",
				t["confirmed-round"] ? `#${amount(t["confirmed-round"], 0)}` : "—",
			],
		];
	}
	if (kind === "asset" && "asset" in data && data.asset) {
		const p = data.asset.params;
		return [
			["Name", p.name || "—"],
			["Total supply", amount(p.total, +p.decimals)],
			["Unit", p["unit-name"] || "—"],
		];
	}
	if (kind === "app" && "application" in data && data.application) {
		const p = data.application.params;
		return [
			["Creator", `${p.creator.slice(0, 8)}…${p.creator.slice(-6)}`],
			[
				"Approval program",
				p["approval-program"] ? "Available" : "Not provided",
			],
			[
				"Clear state program",
				p["clear-state-program"] ? "Available" : "Not provided",
			],
		];
	}
	if (kind === "block" || kind === "group") {
		const result: [string, string][] = [
			["Top-level transactions", String(rows.length)],
			["Inner transactions", String(total - rows.length)],
		];
		if (kind === "block" && "timestamp" in data && data.timestamp)
			result.unshift(["Time (UTC)", utcTime(data.timestamp)]);
		return result;
	}
	return [];
}
export function Detail({
	kind,
	id,
	network,
}: {
	kind: Kind;
	id: string;
	network: api.Network;
}) {
	const {
		data: d,
		status,
		error,
		reload,
		state,
	} = useData<RecordData>(resources[kind](id, network));
	const transactions =
		((kind === "block" || kind === "group") && "transactions" in d
			? d.transactions
			: null) ?? [];
	const total = transactionCount(transactions);
	const Icon = icons[kind];
	const obj =
		kind === "tx" && "transaction" in d && d.transaction
			? d.transaction
			: kind === "app" && "application" in d && d.application
				? d.application
				: kind === "asset" && "asset" in d && d.asset
					? d.asset
					: d;
	return (
		<div className="inspector">
			<Search network={network} />
			<h1 className="record-title">
				<Icon size={26} /> {labels[kind]} <LedgerReference id={id} />
			</h1>
			{error ? (
				<DataState
					reload={reload}
					error={
						kind === "block" && status === 404
							? "Block unavailable. It may not be indexed yet."
							: error
					}
				/>
			) : state === "loading" ? (
				<DataState error="" reload={reload} />
			) : (
				<>
					<ul className="record-overview">
						{overview(kind, d, transactions, total).map(([label, value]) => (
							<li key={label}>
								<span>{label}</span> <strong>{value}</strong>
							</li>
						))}
					</ul>
					<section className="record-fields">
						<h2>{labels[kind]} details</h2>
						{kind === "group" && "orderUnknown" in d && d.orderUnknown && (
							<p role="status">
								Transaction order unavailable. Showing provider order.
							</p>
						)}
						{kind === "tx" && "transaction" in d && d.transaction ? (
							<TransactionTree t={d.transaction} />
						) : kind === "group" ? (
							transactions.map((t) => <TransactionTree key={t.id} t={t} />)
						) : (
							<Fields obj={obj} context={kind} />
						)}
					</section>
					{kind === "address" && <Account id={id} network={network} />}
					{kind === "block" && (
						<>
							<nav aria-label="Adjacent blocks">
								{[-1n, 1n].map(
									(n) =>
										target(id) === "number" &&
										target(String(BigInt(id) + n)) === "number" && (
											<Link
												key={String(n)}
												to={resourcePath("block", BigInt(id) + n, network)}
											>
												{n < 0 ? "Previous" : "Next"}
											</Link>
										),
								)}
							</nav>
							<h2 className="table-title">
								{transactions.length} top-level transactions
							</h2>
							<small>{total} total including inner transactions</small>
							<TransactionTable rows={transactions} />
						</>
					)}
					<Raw data={d} />
				</>
			)}
		</div>
	);
}
