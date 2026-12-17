import { useState } from "react";
import { Link } from "react-router-dom";
import * as api from "../../api/generated.ts";
import { networkQuery } from "../../api/transport.ts";
import { useData } from "../../api/useData.ts";
import { preference } from "../../app/preferences.ts";
import { Button, Notice } from "../../components/ui/Controls.tsx";
import { amount } from "../../utils/format.ts";
import { Search } from "../search/Search.tsx";
import { ActivityFeed } from "./ActivityFeed.tsx";

export function Home({ network }: { network: api.Network }) {
	const [live, setLive] = useState(() => preference("live") !== "false");
	const {
		data: dashboard,
		error,
		reload,
		updated,
		mode,
		state,
	} = useData(
		api.dashboard({ network }),
		live ? api.dashboardStream({ network, view: "compact" }) : undefined,
		!live,
	);
	const statusLabel = !live
		? "Paused"
		: state === "stale"
			? "Stale"
			: error
				? "Unavailable"
				: mode;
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
				<Search network={network} home />
			</div>
			<div className="activity">
				<div className="activity-head">
					<h2 id="activity" tabIndex={-1}>
						Chain activity
					</h2>
					<div className="controls">
						<Button
							type="button"
							aria-label={`Auto-refresh · ${statusLabel}`}
							aria-pressed={live}
							onClick={() => {
								preference("live", String(!live));
								setLive(!live);
							}}
						>
							{statusLabel}
						</Button>
						<Button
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
						</Button>
					</div>
				</div>
				{updated && (
					<small>
						Updated{" "}
						{dashboard.asOf
							? new Date(dashboard.asOf).toLocaleTimeString()
							: updated.toLocaleTimeString()}
					</small>
				)}
				{(error ||
					dashboard.warning ||
					(dashboard.warnings?.length ?? 0) > 0) && (
					<Notice tone="warning">
						{[error, ...(dashboard.warnings ?? [dashboard.warning])]
							.filter(Boolean)
							.join(" · ")}
					</Notice>
				)}
				<div className="snapshot">
					<span>Latest round</span>
					{dashboard.round ? (
						<Link to={`/block/${dashboard.round}${networkQuery(network)}`}>
							{amount(dashboard.round, 0)}
						</Link>
					) : (
						"—"
					)}
				</div>
				<ul className="facts">
					<li title="Average over 20 blocks">
						<span>
							{dashboard.seconds == null ? "—" : dashboard.seconds.toFixed(2)} s
						</span>{" "}
						per block
					</li>
					<li title="Estimated over 20 blocks">
						<span>
							{dashboard.tps == null ? "—" : dashboard.tps.toFixed(2)}
						</span>{" "}
						txns/s
					</li>
					<li>
						<span>
							{dashboard.stake ? amount(dashboard.stake).split(".")[0] : "—"}{" "}
							ALGO
						</span>{" "}
						online
					</li>
				</ul>
				<ActivityFeed data={dashboard} network={network} />
			</div>
		</>
	);
}
