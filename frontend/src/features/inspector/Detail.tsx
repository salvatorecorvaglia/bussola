import { Link } from "react-router-dom";
import type * as api from "../../api/generated.ts";
import { useData } from "../../api/useData.ts";
import { type Kind, resourcePath, resources } from "../../app/routes.tsx";
import { LedgerReference } from "../../components/ledger/Reference.tsx";
import { TransactionTable } from "../../components/ledger/TransactionTable.tsx";
import { DataState } from "../../components/ui/DataState.tsx";
import { amount, target } from "../../utils/format.ts";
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
	} = useData<
		| api.Account
		| api.Block
		| api.Group
		| api.TransactionResult
		| api.AssetResult
		| api.ApplicationResult
	>(resources[kind](id, network));
	const transactions =
		((kind === "block" || kind === "group") && "transactions" in d
			? d.transactions
			: null) ?? [];
	const obj =
		kind === "tx" && "transaction" in d && d.transaction
			? d.transaction
			: kind === "app" && "application" in d && d.application
				? d.application
				: kind === "asset" && "asset" in d && d.asset
					? {
							...d.asset,
							supply: amount(d.asset.params?.total, +d.asset.params?.decimals),
						}
					: d;
	return (
		<>
			<Search network={network} />
			<h1 className="record-title">
				{kind} <LedgerReference id={id} />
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
					<section>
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
							<small>
								{transactionCount(transactions)} total including inner
								transactions
							</small>
							<TransactionTable rows={transactions} />
						</>
					)}
					<Raw data={d} />
				</>
			)}
		</>
	);
}
