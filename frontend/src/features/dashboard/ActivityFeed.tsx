import { useState } from "react";
import { Link } from "react-router-dom";
import type * as api from "../../api/generated.ts";
import { resourcePath } from "../../app/routes.tsx";
import { LedgerReference } from "../../components/ledger/Reference.tsx";
import { Button, EmptyState } from "../../components/ui/Controls.tsx";
import { amount, timestampISO, utcTime } from "../../utils/format.ts";
import { operation, resource } from "../../utils/operations.ts";

function TransactionLabel({
	transaction,
	network,
}: {
	transaction: api.Transaction;
	network: api.Network;
}) {
	const ref = resource(transaction);
	return (
		<span>
			{operation(transaction)}{" "}
			{ref?.id && BigInt(ref.id) > 0n && (
				<Link to={resourcePath(ref.kind, ref.id, network)}>
					{ref.label} #{ref.id}
				</Link>
			)}
		</span>
	);
}
export function ActivityFeed({
	data,
	network,
}: {
	data: Partial<api.Dashboard>;
	network: api.Network;
}) {
	const [blocks, setBlocks] = useState(true);
	const rows = (blocks ? data.blocks : data.transactions) ?? [];
	const peak = Math.max(
		1,
		...(data.blocks ?? []).map((b) => Number(b.count ?? 0)),
	);
	return (
		<>
			<nav className="switcher" aria-label="Activity feed">
				<Button
					type="button"
					aria-pressed={blocks}
					onClick={() => setBlocks(true)}
				>
					Blocks
				</Button>
				<Button
					type="button"
					aria-pressed={!blocks}
					onClick={() => setBlocks(false)}
				>
					Transactions
				</Button>
			</nav>
			{!rows.length && (
				<EmptyState>
					{data.round == null
						? "Waiting for network data…"
						: "No indexed records available"}
				</EmptyState>
			)}
			{blocks && <small>Total transactions include inner transactions.</small>}
			<ol className="events">
				{rows.map((t) =>
					"round" in t ? (
						<li key={t.round}>
							<Link
								className="block-line"
								to={resourcePath("block", t.round, network)}
							>
								<span>#{amount(t.round, 0)}</span>
								<span className="volume" aria-hidden="true">
									<i
										style={{ width: `${(100 * Number(t.count ?? 0)) / peak}%` }}
									/>
								</span>
								<span>{t.count ?? "—"} total</span>
								<time
									dateTime={timestampISO(t.timestamp)}
									title={timestampISO(t.timestamp)}
								>
									{utcTime(t.timestamp)} UTC
								</time>
							</Link>
						</li>
					) : (
						<li className="tx-line" key={t.id}>
							<TransactionLabel transaction={t} network={network} />
							<LedgerReference
								id={t.id ?? ""}
								to={resourcePath("tx", t.id ?? "")}
							/>
							<span>
								From{" "}
								<LedgerReference
									id={t.sender}
									to={resourcePath("address", t.sender)}
								/>
							</span>
							{t["confirmed-round"] && (
								<Link to={resourcePath("block", t["confirmed-round"], network)}>
									#{t["confirmed-round"]}
								</Link>
							)}
						</li>
					),
				)}
			</ol>
		</>
	);
}
