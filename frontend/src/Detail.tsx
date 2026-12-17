import { Link } from "react-router-dom";
import { Account } from "./Account.tsx";
import * as api from "./api/generated.ts";
import { networkOf } from "./api/transport.ts";
import { useData } from "./api/useData.ts";
import { DataState } from "./components/DataState.tsx";
import { Ref } from "./components/Reference.tsx";
import { Search } from "./components/Search.tsx";
import { Table } from "./components/TransactionTable.tsx";
import { Fields } from "./inspector/Fields.tsx";
import { Raw } from "./inspector/Raw.tsx";
import { Tree } from "./inspector/Tree.tsx";
import { amount, target } from "./util.ts";

const resources = {
	address: (address: string, network: api.Network) =>
		api.account({ address, network }),
	tx: (txid: string, network: api.Network) =>
		api.transaction({ txid, network }),
	app: (id: string, network: api.Network) => api.application({ id, network }),
	asset: (id: string, network: api.Network) => api.asset({ id, network }),
	block: (round: string, network: api.Network) => api.block({ round, network }),
	group: (groupId: string, network: api.Network) =>
		api.group({ groupId, network }),
};
type Kind = keyof typeof resources;
export function isKind(k: string): k is Kind {
	return Object.hasOwn(resources, k);
}
export function Detail({
	kind,
	id,
	net,
}: {
	kind: Kind;
	id: string;
	net: string;
}) {
	const {
		data: d,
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
	>(resources[kind](id, networkOf(net)));
	const transactions = ("transactions" in d ? d.transactions : null) ?? [];
	const obj =
		"transaction" in d && d.transaction
			? d.transaction
			: "application" in d && d.application
				? d.application
				: "asset" in d && d.asset
					? {
							...d.asset,
							supply: amount(d.asset.params?.total, +d.asset.params?.decimals),
						}
					: d;
	return (
		<>
			<Search net={net} />
			<h2>
				{kind} <Ref id={id} />
			</h2>
			{error ? (
				<DataState
					reload={reload}
					error={
						kind === "block" && error === "No matching record"
							? "Block unavailable. It may not be indexed yet."
							: error
					}
				/>
			) : state === "loading" ? (
				"Loading…"
			) : (
				<>
					<section>
						{"transaction" in d && d.transaction ? (
							<Tree t={d.transaction} />
						) : kind === "group" ? (
							transactions.map((t) => <Tree key={t.id} t={t} />)
						) : (
							<Fields obj={obj} />
						)}
					</section>
					{kind === "address" && <Account id={id} net={net} />}
					{kind === "block" && (
						<>
							<nav>
								{[-1n, 1n].map(
									(n) =>
										target(id) === "number" &&
										target(String(BigInt(id) + n)) === "number" && (
											<Link
												key={String(n)}
												to={`/block/${BigInt(id) + n}${net}`}
											>
												{n < 0 ? "Previous" : "Next"}
											</Link>
										),
								)}
							</nav>
							<Table rows={transactions} />
						</>
					)}
					<Raw data={d} />
				</>
			)}
		</>
	);
}
