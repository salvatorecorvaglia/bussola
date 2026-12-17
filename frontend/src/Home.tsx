import { useState } from "react";
import { Link } from "react-router-dom";
import * as api from "./api/generated.ts";
import { networkOf } from "./api/transport.ts";
import { useData } from "./api/useData.ts";
import { preference } from "./app/preferences.ts";
import { Ref } from "./components/Reference.tsx";
import { Search } from "./components/Search.tsx";
import { amount, utcTime } from "./util.ts";

const operations: Record<string, string> = {
	pay: "Payment",
	axfer: "Asset transfer",
	appl: "App call",
	acfg: "Asset configuration",
	afrz: "Asset freeze",
	keyreg: "Key registration",
	stpf: "State proof",
	hb: "Heartbeat",
};
function ActivityFeed({
	data,
	net,
}: {
	data: Partial<api.Dashboard>;
	net: string;
}) {
	const [blocks, showBlocks] = useState(true);
	const rows = (blocks ? data.blocks : data.transactions) ?? [];
	const peak = Math.max(
		1,
		...(data.blocks ?? []).map((b) => Number(b.count ?? 0)),
	);
	return (
		<>
			<nav className="switcher" aria-label="Activity feed">
				<button
					type="button"
					aria-pressed={blocks}
					onClick={() => showBlocks(true)}
				>
					Blocks
				</button>
				<button
					type="button"
					aria-pressed={!blocks}
					onClick={() => showBlocks(false)}
				>
					Transactions
				</button>
			</nav>
			{!rows.length && (
				<div className="empty-feed">
					{data.round == null
						? "Waiting for network data…"
						: "No indexed records available"}
				</div>
			)}
			<ol className="events">
				{rows.map((t) =>
					"round" in t ? (
						<li key={t.round}>
							<Link className="block-line" to={`/block/${t.round}${net}`}>
								<span>#{amount(t.round, 0)}</span>
								<span className="volume" aria-hidden="true">
									<i
										style={{ width: `${(100 * Number(t.count ?? 0)) / peak}%` }}
									/>
								</span>
								<span>{t.count ?? "—"} txns</span>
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
								<Link to={`/block/${t["confirmed-round"]}${net}`}>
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
export function Home({ net }: { net: string }) {
	const [live, toggle] = useState(() => preference("live") !== "false");
	const {
		data: d,
		error,
		reload,
		updated,
		mode,
		state,
	} = useData(
		api.dashboard({ network: networkOf(net) }),
		live ? api.dashboardStream({ network: networkOf(net) }) : undefined,
	);
	return (
		<>
			<div className="hero">
				<h1 aria-label="Bussola">
					Buss
					<svg viewBox="0 0 64 64" aria-hidden="true">
						<circle
							cx="32"
							cy="32"
							r="26"
							fill="none"
							stroke="#61ddca"
							strokeWidth="9"
						/>
						<path fill="#ff9079" d="M46 15 37 36 27 28Z" />
						<path fill="#e1edff" d="M18 49 27 28 37 36Z" />
					</svg>
					la
				</h1>
				<Search net={net} home />
			</div>
			<div className="activity">
				<div className="activity-head">
					<h2 id="activity" tabIndex={-1}>
						Chain activity
					</h2>
					<div className="controls">
						<button
							type="button"
							aria-label="Auto-refresh"
							aria-pressed={live}
							onClick={() => {
								preference("live", String(!live));
								toggle(!live);
							}}
						>
							{!live
								? "Paused"
								: state === "stale"
									? "Stale"
									: error
										? "Unavailable"
										: mode}
						</button>
						<button
							type="button"
							aria-label="Refresh activity"
							title="Refresh activity"
							onClick={reload}
						>
							<svg
								width="17"
								height="17"
								viewBox="0 0 24 24"
								fill="none"
								stroke="currentColor"
								strokeWidth="1.8"
								strokeLinecap="round"
								strokeLinejoin="round"
								aria-hidden="true"
							>
								<path d="M20 5v6h-6M20 11a8 8 0 1 0-1.6 6" />
							</svg>
						</button>
					</div>
				</div>
				{updated && (
					<small>
						Updated{" "}
						{d.asOf
							? new Date(d.asOf).toLocaleTimeString()
							: updated.toLocaleTimeString()}
					</small>
				)}
				{(error || d.warning) && (
					<small role="status">{error || d.warning}</small>
				)}
				<div className="snapshot">
					<span>Latest round</span>
					{d.round ? (
						<Link to={`/block/${d.round}${net}`}>{amount(d.round, 0)}</Link>
					) : (
						"—"
					)}
				</div>
				<ul className="facts">
					<li title="Average over 20 blocks">
						<span>{d.seconds == null ? "—" : d.seconds.toFixed(2)} s</span> per
						block
					</li>
					<li title="Estimated over 20 blocks">
						<span>{d.tps == null ? "—" : d.tps.toFixed(2)}</span> txns/s
					</li>
					<li>
						<span>{d.stake ? amount(d.stake).split(".")[0] : "—"} ALGO</span>{" "}
						online
					</li>
				</ul>
				<ActivityFeed data={d} net={net} />
			</div>
		</>
	);
}
