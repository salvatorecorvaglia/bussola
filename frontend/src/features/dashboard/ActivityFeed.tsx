import { ArrowRight, Box, ChevronUp } from "lucide-react";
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
			<span className="operation" data-type={transaction["tx-type"]}>
				{operation(transaction)}
			</span>{" "}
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
	return (
		<div className="feeds">
			{(["blocks", "transactions"] as const).map((kind) => (
				<Feed key={kind} kind={kind} data={data} network={network} />
			))}
		</div>
	);
}
function Feed({
	kind,
	data,
	network,
}: {
	kind: "blocks" | "transactions";
	data: Partial<api.Dashboard>;
	network: api.Network;
}) {
	const [expanded, setExpanded] = useState(false);
	const blocks = kind === "blocks";
	const rows = data[kind] ?? [];
	const label = blocks ? "Latest blocks" : "Latest transactions";
	return (
		<section id={kind}>
			<div className="feed-head">
				<h2>{label}</h2>
				{rows.length > 5 && (
					<Button
						type="button"
						aria-expanded={expanded}
						onClick={() => setExpanded(!expanded)}
					>
						{expanded ? (
							<>
								Show less <ChevronUp size={16} />
							</>
						) : (
							<>
								View all <ArrowRight size={16} />
							</>
						)}
					</Button>
				)}
			</div>
			{!rows.length && (
				<EmptyState>
					{data.round == null
						? "Waiting for network data…"
						: "No indexed records available"}
				</EmptyState>
			)}
			{blocks && <small>Total transactions include inner transactions.</small>}
			<ol className="events">
				{rows.slice(0, expanded ? undefined : 5).map((t) =>
					"round" in t ? (
						<li key={t.round}>
							<Link
								className="block-line"
								to={resourcePath("block", t.round, network)}
							>
								<span>
									<Box size={17} />#{amount(t.round, 0)}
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
		</section>
	);
}
