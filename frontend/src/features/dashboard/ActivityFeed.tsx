import { useState } from "react";
import { Link } from "react-router-dom";
import type * as api from "../../api/generated.ts";
import { networkQuery } from "../../api/transport.ts";
import { Ref } from "../../components/ledger/Reference.tsx";
import { Button, EmptyState } from "../../components/ui/Controls.tsx";
import { amount, utcTime } from "../../utils/format.ts";
import { operations } from "../../utils/operations.ts";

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
								to={`/block/${t.round}${networkQuery(network)}`}
							>
								<span>#{amount(t.round, 0)}</span>
								<span className="volume" aria-hidden="true">
									<i
										style={{ width: `${(100 * Number(t.count ?? 0)) / peak}%` }}
									/>
								</span>
								<span>{t.count ?? "—"} total</span>
								<time>{utcTime(t.timestamp)} UTC</time>
							</Link>
						</li>
					) : (
						<li className="tx-line" key={t.id}>
							<span>
								{t.operation || operations[t["tx-type"]] || t["tx-type"]}
							</span>
							<Ref id={t.id ?? ""} to={`/tx/${t.id}`} />
							<span>
								From <Ref id={t.sender} to={`/address/${t.sender}`} />
							</span>
							{t["confirmed-round"] && (
								<Link
									to={`/block/${t["confirmed-round"]}${networkQuery(network)}`}
								>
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
