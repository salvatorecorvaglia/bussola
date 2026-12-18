// Generated from OpenAPI. Run pnpm gen:api to update.
import { request, segment, streamRequest } from "./transport.ts";
export type Text = string;
export type Network = "mainnet" | "testnet";
export type UInt = string;
export type Address = string;
export type TxID = string;
export type GroupID = string;
export type Filter =
	"pay" | "axfer" | "appl" | "acfg" | "keyreg" | "afrz" | "stpf" | "hb";
export type Health = { ok: boolean };
export type Readiness = { ready: boolean; network: Network };
export type Networks = { networks: Array<Network> };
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
	"created-application-index"?: UInt;
	"created-asset-index"?: UInt;
	"asset-config-transaction"?: { "asset-id"?: UInt };
};
export type Block = {
	round: UInt;
	timestamp: UInt;
	count?: UInt;
	proposer?: Address;
	transactions?: Array<TopTransaction> | null;
	"txn-counter"?: UInt;
};
export type Dashboard = {
	round: UInt;
	stake: UInt | null;
	indexed?: UInt;
	seconds?: number;
	tps?: number;
	blocks?: Array<Block> | null;
	transactions?: Array<TopTransaction> | null;
	stale?: boolean;
	degraded?: boolean;
	asOf?: string;
	warning?: string;
	warnings?: Array<string>;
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
export type TransactionResult = { transaction: TopTransaction };
export type Group = {
	transactions: Array<TopTransaction>;
	orderUnknown?: boolean;
};
export type TransactionPage = {
	transactions: Array<TopTransaction> | null;
	"next-token"?: string;
	"current-round"?: UInt;
};
export type HoldingPage = {
	assets: Array<Holding> | null;
	"next-token"?: string;
	"current-round"?: UInt;
};
export type AssetPage = {
	assets: Array<Asset> | null;
	"next-token"?: string;
	"current-round"?: UInt;
};
export type ApplicationPage = {
	applications: Array<Application> | null;
	"next-token"?: string;
	"current-round"?: UInt;
};
export type TopTransaction = Transaction & { id: TxID };
export const networkValues = ["mainnet", "testnet"] as const;
export const filterValues = [
	"pay",
	"axfer",
	"appl",
	"acfg",
	"keyreg",
	"afrz",
	"stpf",
	"hb",
] as const;
function validTimestamp(value: string) {
	if (
		!/^\d{4}-\d\d-\d\dT(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d+)?(?:Z|[+-]\d\d:\d\d)$/i.test(
			value,
		) ||
		!Number.isFinite(Date.parse(value))
	)
		return false;
	return new Date(value.slice(0, 10))
		.toISOString()
		.startsWith(value.slice(0, 10));
}
function isObject(value: unknown): value is Record<string, unknown> {
	return typeof value === "object" && value !== null && !Array.isArray(value);
}
export function validText(value: unknown, depth = 0): value is Text {
	return depth <= 80 && typeof value === "string";
}
export function validNetwork(value: unknown, depth = 0): value is Network {
	return (
		depth <= 80 &&
		typeof value === "string" &&
		["mainnet", "testnet"].includes(value)
	);
}
export function validUInt(value: unknown, depth = 0): value is UInt {
	return (
		depth <= 80 &&
		typeof value === "string" &&
		/^[0-9]{1,20}$/.test(value) &&
		BigInt(value) <= 18446744073709551615n
	);
}
export function validAddress(value: unknown, depth = 0): value is Address {
	return (
		depth <= 80 && typeof value === "string" && /^[A-Z2-7]{58}$/.test(value)
	);
}
export function validTxID(value: unknown, depth = 0): value is TxID {
	return (
		depth <= 80 && typeof value === "string" && /^[A-Z2-7]{52}$/.test(value)
	);
}
export function validGroupID(value: unknown, depth = 0): value is GroupID {
	return (
		depth <= 80 &&
		typeof value === "string" &&
		/^[A-Za-z0-9_-]{42}[AEIMQUYcgkosw048]$/.test(value)
	);
}
export function validFilter(value: unknown, depth = 0): value is Filter {
	return (
		depth <= 80 &&
		typeof value === "string" &&
		["pay", "axfer", "appl", "acfg", "keyreg", "afrz", "stpf", "hb"].includes(
			value,
		)
	);
}
export function validHealth(value: unknown, depth = 0): value is Health {
	return depth <= 80 && isObject(value) && typeof value.ok === "boolean";
}
export function validReadiness(value: unknown, depth = 0): value is Readiness {
	return (
		depth <= 80 &&
		isObject(value) &&
		typeof value.ready === "boolean" &&
		validNetwork(value.network, depth + 1)
	);
}
export function validNetworks(value: unknown, depth = 0): value is Networks {
	return (
		depth <= 80 &&
		isObject(value) &&
		Array.isArray(value.networks) &&
		value.networks.length >= 1 &&
		value.networks.every((item) => validNetwork(item, depth + 1))
	);
}
export function validApiError(value: unknown, depth = 0): value is ApiError {
	return (
		depth <= 80 &&
		isObject(value) &&
		typeof value.code === "number" &&
		Number.isInteger(value.code) &&
		value.code >= 400 &&
		value.code <= 599 &&
		typeof value.error === "string"
	);
}
export function validResolution(
	value: unknown,
	depth = 0,
): value is Resolution {
	return (
		depth <= 80 && isObject(value) && validAddress(value.address, depth + 1)
	);
}
export function validAbiInput(value: unknown, depth = 0): value is AbiInput {
	return (
		depth <= 80 &&
		isObject(value) &&
		typeof value.signature === "string" &&
		Array.isArray(value.args) &&
		value.args.every((item) => validText(item, depth + 1))
	);
}
export function validAbiResult(value: unknown, depth = 0): value is AbiResult {
	return (
		depth <= 80 &&
		isObject(value) &&
		typeof value.signature === "string" &&
		((Array.isArray(value.values) &&
			value.values.every((item) => validText(item, depth + 1))) ||
			value.values === null)
	);
}
export function validTransaction(
	value: unknown,
	depth = 0,
): value is Transaction {
	return (
		depth <= 80 &&
		isObject(value) &&
		(value.id === undefined || validTxID(value.id, depth + 1)) &&
		validAddress(value.sender, depth + 1) &&
		(value.fee === undefined || validUInt(value.fee, depth + 1)) &&
		(value.operation === undefined || typeof value.operation === "string") &&
		(value.group === undefined || typeof value.group === "string") &&
		(value.abi === undefined || validAbiResult(value.abi, depth + 1)) &&
		typeof value["tx-type"] === "string" &&
		(value["confirmed-round"] === undefined ||
			validUInt(value["confirmed-round"], depth + 1)) &&
		(value["intra-round-offset"] === undefined ||
			validUInt(value["intra-round-offset"], depth + 1)) &&
		(value["inner-txns"] === undefined ||
			(Array.isArray(value["inner-txns"]) &&
				value["inner-txns"].every((item) =>
					validTransaction(item, depth + 1),
				))) &&
		(value["payment-transaction"] === undefined ||
			(isObject(value["payment-transaction"]) &&
				(value["payment-transaction"].amount === undefined ||
					validUInt(value["payment-transaction"].amount, depth + 1)) &&
				(value["payment-transaction"].receiver === undefined ||
					validAddress(value["payment-transaction"].receiver, depth + 1)))) &&
		(value["asset-transfer-transaction"] === undefined ||
			(isObject(value["asset-transfer-transaction"]) &&
				(value["asset-transfer-transaction"].amount === undefined ||
					validUInt(value["asset-transfer-transaction"].amount, depth + 1)) &&
				(value["asset-transfer-transaction"].receiver === undefined ||
					validAddress(
						value["asset-transfer-transaction"].receiver,
						depth + 1,
					)) &&
				(value["asset-transfer-transaction"]["asset-id"] === undefined ||
					validUInt(
						value["asset-transfer-transaction"]["asset-id"],
						depth + 1,
					)))) &&
		(value["application-transaction"] === undefined ||
			(isObject(value["application-transaction"]) &&
				(value["application-transaction"]["application-id"] === undefined ||
					validUInt(
						value["application-transaction"]["application-id"],
						depth + 1,
					)) &&
				(value["application-transaction"]["application-args"] === undefined ||
					(Array.isArray(
						value["application-transaction"]["application-args"],
					) &&
						value["application-transaction"]["application-args"].every((item) =>
							validText(item, depth + 1),
						))))) &&
		(value["created-application-index"] === undefined ||
			validUInt(value["created-application-index"], depth + 1)) &&
		(value["created-asset-index"] === undefined ||
			validUInt(value["created-asset-index"], depth + 1)) &&
		(value["asset-config-transaction"] === undefined ||
			(isObject(value["asset-config-transaction"]) &&
				(value["asset-config-transaction"]["asset-id"] === undefined ||
					validUInt(value["asset-config-transaction"]["asset-id"], depth + 1))))
	);
}
export function validBlock(value: unknown, depth = 0): value is Block {
	return (
		depth <= 80 &&
		isObject(value) &&
		validUInt(value.round, depth + 1) &&
		validUInt(value.timestamp, depth + 1) &&
		(value.count === undefined || validUInt(value.count, depth + 1)) &&
		(value.proposer === undefined || validAddress(value.proposer, depth + 1)) &&
		(value.transactions === undefined ||
			(Array.isArray(value.transactions) &&
				value.transactions.every((item) =>
					validTopTransaction(item, depth + 1),
				)) ||
			value.transactions === null) &&
		(value["txn-counter"] === undefined ||
			validUInt(value["txn-counter"], depth + 1))
	);
}
export function validDashboard(value: unknown, depth = 0): value is Dashboard {
	return (
		depth <= 80 &&
		isObject(value) &&
		validUInt(value.round, depth + 1) &&
		(validUInt(value.stake, depth + 1) || value.stake === null) &&
		(value.indexed === undefined || validUInt(value.indexed, depth + 1)) &&
		(value.seconds === undefined ||
			(typeof value.seconds === "number" && Number.isFinite(value.seconds))) &&
		(value.tps === undefined ||
			(typeof value.tps === "number" && Number.isFinite(value.tps))) &&
		(value.blocks === undefined ||
			(Array.isArray(value.blocks) &&
				value.blocks.every((item) => validBlock(item, depth + 1))) ||
			value.blocks === null) &&
		(value.transactions === undefined ||
			(Array.isArray(value.transactions) &&
				value.transactions.every((item) =>
					validTopTransaction(item, depth + 1),
				)) ||
			value.transactions === null) &&
		(value.stale === undefined || typeof value.stale === "boolean") &&
		(value.degraded === undefined || typeof value.degraded === "boolean") &&
		(value.asOf === undefined ||
			(typeof value.asOf === "string" && validTimestamp(value.asOf))) &&
		(value.warning === undefined || typeof value.warning === "string") &&
		(value.warnings === undefined ||
			(Array.isArray(value.warnings) &&
				value.warnings.every((item) => typeof item === "string")))
	);
}
export function validAccount(value: unknown, depth = 0): value is Account {
	return (
		depth <= 80 &&
		isObject(value) &&
		validAddress(value.address, depth + 1) &&
		validUInt(value.amount, depth + 1) &&
		(value.status === undefined || typeof value.status === "string") &&
		(value["min-balance"] === undefined ||
			validUInt(value["min-balance"], depth + 1)) &&
		(value["auth-addr"] === undefined ||
			validAddress(value["auth-addr"], depth + 1))
	);
}
export function validAssetParams(
	value: unknown,
	depth = 0,
): value is AssetParams {
	return (
		depth <= 80 &&
		isObject(value) &&
		validUInt(value.total, depth + 1) &&
		validUInt(value.decimals, depth + 1) &&
		validAddress(value.creator, depth + 1) &&
		(value.name === undefined || typeof value.name === "string") &&
		(value["unit-name"] === undefined || typeof value["unit-name"] === "string")
	);
}
export function validAsset(value: unknown, depth = 0): value is Asset {
	return (
		depth <= 80 &&
		isObject(value) &&
		validUInt(value.index, depth + 1) &&
		validAssetParams(value.params, depth + 1)
	);
}
export function validHolding(value: unknown, depth = 0): value is Holding {
	return (
		depth <= 80 &&
		isObject(value) &&
		validUInt(value.amount, depth + 1) &&
		(value.params === undefined ||
			validAssetParams(value.params, depth + 1) ||
			value.params === null) &&
		validUInt(value["asset-id"], depth + 1)
	);
}
export function validApplication(
	value: unknown,
	depth = 0,
): value is Application {
	return (
		depth <= 80 &&
		isObject(value) &&
		validUInt(value.id, depth + 1) &&
		isObject(value.params) &&
		validAddress(value.params.creator, depth + 1) &&
		(value.params["approval-program"] === undefined ||
			typeof value.params["approval-program"] === "string") &&
		(value.params["clear-state-program"] === undefined ||
			typeof value.params["clear-state-program"] === "string")
	);
}
export function validApplicationResult(
	value: unknown,
	depth = 0,
): value is ApplicationResult {
	return (
		depth <= 80 &&
		isObject(value) &&
		validApplication(value.application, depth + 1)
	);
}
export function validAssetResult(
	value: unknown,
	depth = 0,
): value is AssetResult {
	return depth <= 80 && isObject(value) && validAsset(value.asset, depth + 1);
}
export function validTransactionResult(
	value: unknown,
	depth = 0,
): value is TransactionResult {
	return (
		depth <= 80 &&
		isObject(value) &&
		validTopTransaction(value.transaction, depth + 1)
	);
}
export function validGroup(value: unknown, depth = 0): value is Group {
	return (
		depth <= 80 &&
		isObject(value) &&
		Array.isArray(value.transactions) &&
		value.transactions.length >= 1 &&
		value.transactions.every((item) => validTopTransaction(item, depth + 1)) &&
		(value.orderUnknown === undefined ||
			typeof value.orderUnknown === "boolean")
	);
}
export function validTransactionPage(
	value: unknown,
	depth = 0,
): value is TransactionPage {
	return (
		depth <= 80 &&
		isObject(value) &&
		((Array.isArray(value.transactions) &&
			value.transactions.every((item) =>
				validTopTransaction(item, depth + 1),
			)) ||
			value.transactions === null) &&
		(value["next-token"] === undefined ||
			(typeof value["next-token"] === "string" &&
				new TextEncoder().encode(value["next-token"]).length <= 2048)) &&
		(value["current-round"] === undefined ||
			validUInt(value["current-round"], depth + 1))
	);
}
export function validHoldingPage(
	value: unknown,
	depth = 0,
): value is HoldingPage {
	return (
		depth <= 80 &&
		isObject(value) &&
		((Array.isArray(value.assets) &&
			value.assets.every((item) => validHolding(item, depth + 1))) ||
			value.assets === null) &&
		(value["next-token"] === undefined ||
			(typeof value["next-token"] === "string" &&
				new TextEncoder().encode(value["next-token"]).length <= 2048)) &&
		(value["current-round"] === undefined ||
			validUInt(value["current-round"], depth + 1))
	);
}
export function validAssetPage(value: unknown, depth = 0): value is AssetPage {
	return (
		depth <= 80 &&
		isObject(value) &&
		((Array.isArray(value.assets) &&
			value.assets.every((item) => validAsset(item, depth + 1))) ||
			value.assets === null) &&
		(value["next-token"] === undefined ||
			(typeof value["next-token"] === "string" &&
				new TextEncoder().encode(value["next-token"]).length <= 2048)) &&
		(value["current-round"] === undefined ||
			validUInt(value["current-round"], depth + 1))
	);
}
export function validApplicationPage(
	value: unknown,
	depth = 0,
): value is ApplicationPage {
	return (
		depth <= 80 &&
		isObject(value) &&
		((Array.isArray(value.applications) &&
			value.applications.every((item) => validApplication(item, depth + 1))) ||
			value.applications === null) &&
		(value["next-token"] === undefined ||
			(typeof value["next-token"] === "string" &&
				new TextEncoder().encode(value["next-token"]).length <= 2048)) &&
		(value["current-round"] === undefined ||
			validUInt(value["current-round"], depth + 1))
	);
}
export function validTopTransaction(
	value: unknown,
	depth = 0,
): value is TopTransaction {
	return (
		depth <= 80 &&
		validTransaction(value, depth + 1) &&
		isObject(value) &&
		validTxID(value.id, depth + 1)
	);
}
export function health() {
	return request<Health>(`/api/v1/health`, {}, validHealth);
}
export function ready(params: { network?: Network } = {}) {
	return request<Readiness>(
		`/api/v1/ready`,
		{ network: params.network },
		validReadiness,
	);
}
export function networks() {
	return request<Networks>(`/api/v1/networks`, {}, validNetworks);
}
export function dashboard(params: { network?: Network } = {}) {
	return request<Dashboard>(
		`/api/v1/dashboard`,
		{ network: params.network },
		validDashboard,
	);
}
export function account(params: { address: Address; network?: Network }) {
	return request<Account>(
		`/api/v1/accounts/${segment(params.address)}`,
		{ network: params.network },
		validAccount,
	);
}
export function transaction(params: { txid: TxID; network?: Network }) {
	return request<TransactionResult>(
		`/api/v1/transactions/${segment(params.txid)}`,
		{ network: params.network },
		validTransactionResult,
	);
}
export function group(params: { groupId: GroupID; network?: Network }) {
	return request<Group>(
		`/api/v1/groups/${segment(params.groupId)}`,
		{ network: params.network },
		validGroup,
	);
}
export function asset(params: { id: UInt; network?: Network }) {
	return request<AssetResult>(
		`/api/v1/assets/${segment(params.id)}`,
		{ network: params.network },
		validAssetResult,
	);
}
export function application(params: { id: UInt; network?: Network }) {
	return request<ApplicationResult>(
		`/api/v1/applications/${segment(params.id)}`,
		{ network: params.network },
		validApplicationResult,
	);
}
export function block(params: { round: UInt; network?: Network }) {
	return request<Block>(
		`/api/v1/blocks/${segment(params.round)}`,
		{ network: params.network },
		validBlock,
	);
}
export function resolve(params: { name: string; network?: Network }) {
	return request<Resolution>(
		`/api/v1/nfd/${segment(params.name)}`,
		{ network: params.network },
		validResolution,
	);
}
export function decodeABI(params: { body: AbiInput }) {
	return request<AbiResult>(
		`/api/v1/abi/decode`,
		{},
		validAbiResult,
		params.body,
	);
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
		validTransactionPage,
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
		validHoldingPage,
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
		validAssetPage,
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
		validApplicationPage,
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
		validApplicationPage,
	);
}
export function dashboardStream(
	params: { network?: Network; view?: "compact" } = {},
) {
	return streamRequest<Dashboard>(
		`/api/v1/dashboard/stream`,
		{ network: params.network, view: params.view },
		validDashboard,
	);
}
