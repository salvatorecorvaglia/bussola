import { Link, useLocation } from "react-router-dom";
import type { Transaction } from "../api/generated.ts";
import { Ref } from "./Reference.tsx";
export function Table({ rows = [] }: { rows?: Transaction[] }) {
	const { search } = useLocation();
	return (
		<section>
			<table>
				<thead>
					<tr>
						{["Transaction", "Type", "Sender", "Round"].map((h) => (
							<th key={h}>{h}</th>
						))}
					</tr>
				</thead>
				<tbody>
					{rows?.map((t) => {
						const r = t["confirmed-round"];
						const link = r ? <Link to={`/block/${r}${search}`}>{r}</Link> : "—";
						return (
							<tr key={t.id || r}>
								<td>
									<Ref id={t.id ?? ""} to={`/tx/${t.id}`} />
								</td>
								<td>
									<b>{t.operation || t["tx-type"]}</b>
								</td>
								<td>
									<Ref id={t.sender} to={`/address/${t.sender}`} />
								</td>
								<td>{link}</td>
							</tr>
						);
					})}
				</tbody>
			</table>
			{!rows?.length && <p>No records available</p>}
		</section>
	);
}
