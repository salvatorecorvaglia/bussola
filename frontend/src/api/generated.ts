// Generated from OpenAPI. Run pnpm gen:api to update.
import { request, segment, streamRequest } from "./transport.ts";
export type Text = string;
export type Network = "mainnet" | "testnet" | "localnet";
export type UInt = string;
export type Address = string;
export type TxID = string;
export type GroupID = string;
export type Filter = "pay" | "axfer" | "appl" | "acfg" | "keyreg" | "afrz";
export type Health = { ok: boolean };
export type Readiness = { ready: boolean; network: Network };
export type Networks = { networks: Array<Network>; localNFD: boolean };
export type ApiError = { code: number; error: string };
export type Resolution = { address: Address };
export type AbiInput = { signature: string; args: Array<Text> };
export type AbiResult = { signature: string; values: Array<Text> | null };
export type Transaction = {
	id?: TxID;
	sender: Address;
	fee?: UInt;
	operation?: string;
	group?: string;
	abi?: AbiResult;
	"tx-type": string;
	"confirmed-round"?: UInt;
	"intra-round-offset"?: UInt;
	"inner-txns"?: Array<Transaction>;
	"payment-transaction"?: { amount?: UInt; receiver?: Address };
	"asset-transfer-transaction"?: {
		amount?: UInt;
		receiver?: Address;
		"asset-id"?: UInt;
	};
	"application-transaction"?: {
		"application-id"?: UInt;
		"application-args"?: Array<Text>;
	};
};
export type Block = {
	round: UInt;
	timestamp: UInt;
	count?: UInt;
	proposer?: Address;
	transactions?: Array<Transaction> | null;
	"txn-counter"?: UInt;
};
export type Dashboard = {
	round: UInt;
	stake: UInt | null;
	indexed?: UInt;
	seconds?: number;
	tps?: number;
	blocks?: Array<Block> | null;
	transactions?: Array<Transaction> | null;
	stale?: boolean;
	degraded?: boolean;
	asOf?: string;
	warning?: string;
};
export type Account = {
	address: Address;
	amount: UInt;
	status?: string;
	"min-balance"?: UInt;
	"auth-addr"?: Address;
};
export type AssetParams = {
	total: UInt;
	decimals: UInt;
	creator: Address;
	name?: string;
	"unit-name"?: string;
};
export type Asset = { index: UInt; params: AssetParams };
export type Holding = {
	amount: UInt;
	params?: AssetParams | null;
	"asset-id": UInt;
};
export type Application = {
	id: UInt;
	params: {
		creator: Address;
		"approval-program"?: string;
		"clear-state-program"?: string;
	};
};
export type ApplicationResult = { application: Application };
export type AssetResult = { asset: Asset };
export type TransactionResult = { transaction: Transaction };
export type Group = { transactions: Array<Transaction> };
export type TransactionPage = {
	transactions?: Array<Transaction> | null;
	"next-token"?: string;
	"current-round"?: UInt;
};
export type HoldingPage = {
	assets?: Array<Holding> | null;
	"next-token"?: string;
	"current-round"?: UInt;
};
export type AssetPage = {
	assets?: Array<Asset> | null;
	"next-token"?: string;
	"current-round"?: UInt;
};
export type ApplicationPage = {
	applications?: Array<Application> | null;
	"next-token"?: string;
	"current-round"?: UInt;
};
export const networkValues = ["mainnet", "testnet", "localnet"] as const;
export const filterValues = [
	"pay",
	"axfer",
	"appl",
	"acfg",
	"keyreg",
	"afrz",
] as const;
export function health() {
	return request<Health>(`/api/v1/health`, {});
}
export function ready(params: { network?: Network } = {}) {
	return request<Readiness>(`/api/v1/ready`, { network: params.network });
}
export function networks() {
	return request<Networks>(`/api/v1/networks`, {});
}
export function dashboard(params: { network?: Network } = {}) {
	return request<Dashboard>(`/api/v1/dashboard`, { network: params.network });
}
export function account(params: { address: Address; network?: Network }) {
	return request<Account>(`/api/v1/accounts/${segment(params.address)}`, {
		network: params.network,
	});
}
export function transaction(params: { txid: TxID; network?: Network }) {
	return request<TransactionResult>(
		`/api/v1/transactions/${segment(params.txid)}`,
		{ network: params.network },
	);
}
export function group(params: { groupId: GroupID; network?: Network }) {
	return request<Group>(`/api/v1/groups/${segment(params.groupId)}`, {
		network: params.network,
	});
}
export function asset(params: { id: UInt; network?: Network }) {
	return request<AssetResult>(`/api/v1/assets/${segment(params.id)}`, {
		network: params.network,
	});
}
export function application(params: { id: UInt; network?: Network }) {
	return request<ApplicationResult>(
		`/api/v1/applications/${segment(params.id)}`,
		{ network: params.network },
	);
}
export function block(params: { round: UInt; network?: Network }) {
	return request<Block>(`/api/v1/blocks/${segment(params.round)}`, {
		network: params.network,
	});
}
export function resolve(params: { name: Text; network?: Network }) {
	return request<Resolution>(`/api/v1/nfd/${segment(params.name)}`, {
		network: params.network,
	});
}
export function decodeABI(params: { body: AbiInput }) {
	return request<AbiResult>(`/api/v1/abi/decode`, {}, params.body);
}
export function history(params: {
	address: Address;
	network?: Network;
	next?: string;
	type?: Filter;
}) {
	return request<TransactionPage>(
		`/api/v1/accounts/${segment(params.address)}/transactions`,
		{ network: params.network, next: params.next, type: params.type },
	);
}
export function holdings(params: {
	address: Address;
	network?: Network;
	next?: string;
}) {
	return request<HoldingPage>(
		`/api/v1/accounts/${segment(params.address)}/assets`,
		{ network: params.network, next: params.next },
	);
}
export function createdAssets(params: {
	address: Address;
	network?: Network;
	next?: string;
}) {
	return request<AssetPage>(
		`/api/v1/accounts/${segment(params.address)}/created-assets`,
		{ network: params.network, next: params.next },
	);
}
export function createdApps(params: {
	address: Address;
	network?: Network;
	next?: string;
}) {
	return request<ApplicationPage>(
		`/api/v1/accounts/${segment(params.address)}/created-applications`,
		{ network: params.network, next: params.next },
	);
}
export function createdAppsAlias(params: {
	address: Address;
	network?: Network;
	next?: string;
}) {
	return request<ApplicationPage>(
		`/api/v1/accounts/${segment(params.address)}/created-apps`,
		{ network: params.network, next: params.next },
	);
}
export function dashboardStream(params: { network?: Network } = {}) {
	return streamRequest<Dashboard>(`/api/v1/dashboard/stream`, {
		network: params.network,
	});
}
