import { RefreshCw } from "lucide-react";
import { useState } from "react";
import * as api from "../../api/generated.ts";
import { useData } from "../../api/useData.ts";
import { preference } from "../../app/preferences.ts";
import { Button, Notice } from "../../components/ui/Controls.tsx";
import { Loading } from "../../components/ui/DataState.tsx";
import { Search } from "../search/Search.tsx";
import { ActivityFeed } from "./ActivityFeed.tsx";
import { Metrics } from "./Metrics.tsx";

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
	const statusLabel = !live ? "Paused" : mode;
	return (
		<>
			<div className="hero" id="overview">
				<h1>
					Explore Algorand<span>.</span>
				</h1>
				<Search network={network} home />
			</div>
			<div className="activity">
				<div className="activity-head">
					<h2 id="activity" tabIndex={-1}>
						Network overview
					</h2>
					<div
						className="controls"
						data-healthy={
							!!updated &&
							!error &&
							!dashboard.warning &&
							!dashboard.degraded &&
							state !== "stale"
						}
					>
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
							aria-busy={state === "refreshing"}
							onClick={reload}
						>
							<RefreshCw size={17} />
						</Button>
					</div>
				</div>
				<div className="freshness">
					{updated && (
						<small>
							{dashboard.asOf ? "Snapshot" : "Received"}{" "}
							<time dateTime={dashboard.asOf ?? updated.toISOString()}>
								{(dashboard.asOf ?? updated.toISOString()).slice(11, 19)} UTC
							</time>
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
					<small
						role="status"
						className={state === "refreshing" ? "sr-only" : undefined}
					>
						{state === "stale"
							? "Stale"
							: error
								? "Unavailable"
								: dashboard.degraded || dashboard.warning
									? "Partial data"
									: state === "refreshing"
										? "Refreshing"
										: updated
											? null
											: "Waiting"}
					</small>
				</div>
				{state === "loading" ? (
					<Loading dashboard />
				) : (
					<>
						<Metrics data={dashboard} network={network} />
						<ActivityFeed data={dashboard} network={network} />
					</>
				)}
			</div>
		</>
	);
}
