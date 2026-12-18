import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import type { Dashboard, Network } from "../../api/generated.ts";
import { resourcePath } from "../../app/routes.tsx";
import { amount } from "../../utils/format.ts";

export function Metrics({
	data,
	network,
}: {
	data: Partial<Dashboard>;
	network: Network;
}) {
	function card(
		label: string,

		value: ReactNode,
		title?: string,
	) {
		return (
			<li title={title}>
				<span>{label}</span>
				<strong>{value}</strong>
			</li>
		);
	}
	return (
		<ul className="metrics">
			{card(
				"Latest round",

				data.round ? (
					<Link to={resourcePath("block", data.round, network)}>
						{amount(data.round, 0)}
					</Link>
				) : (
					"—"
				),
			)}
			{card(
				"Block time",

				data.seconds == null ? "—" : `${data.seconds.toFixed(2)} s`,
				"Average over 20 blocks",
			)}
			{card(
				"Transactions / sec",

				data.tps?.toFixed(2) ?? "—",
				"Estimated over 20 blocks",
			)}
			{card(
				"Online stake",

				data.stake
					? `${new Intl.NumberFormat("en", {
							notation: "compact",
							maximumFractionDigits: 2,
						}).format(Number(data.stake) / 1e6)} ALGO`
					: "—",
				data.stake ? `${amount(data.stake)} ALGO` : undefined,
			)}
		</ul>
	);
}
