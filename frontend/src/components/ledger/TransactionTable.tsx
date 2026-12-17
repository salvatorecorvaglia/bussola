import { useState } from "react";
import { Link, useLocation } from "react-router-dom";
import type { Transaction } from "../../api/generated.ts";
import { Badge, Button, EmptyState } from "../../components/ui/Controls.tsx";
import { amount } from "../../utils/format.ts";
import { operations } from "../../utils/operations.ts";
import { Ref } from "./Reference.tsx";
export function Table({ rows = [] }: { rows?: Transaction[] }) {
	const size = 25;
	const [page, setPage] = useState(0);
	const pages = Math.ceil(rows.length / size);
	const current = Math.max(0, Math.min(page, pages - 1));
	const { search } = useLocation();
	return (
		<section>
			<table aria-label="Transactions">
				<thead>
					<tr>
						{["Transaction", "Type", "Sender", "Details", "Round"].map((h) => (
							<th scope="col" key={h}>
								{h}
							</th>
						))}
					</tr>
				</thead>
				<tbody>
					{rows.slice(current * size, (current + 1) * size).map((t) => {
						const payment = t["payment-transaction"],
							asset = t["asset-transfer-transaction"],
							receiver = payment?.receiver ?? asset?.receiver,
							app = t["application-transaction"]?.["application-id"];
						const r = t["confirmed-round"];
						const link = r ? <Link to={`/block/${r}${search}`}>{r}</Link> : "—";
						return (
							<tr key={t.id || r}>
								<td>
									<Ref id={t.id ?? ""} to={`/tx/${t.id}`} />
								</td>
								<td>
									<Badge>
										{t.operation || operations[t["tx-type"]] || t["tx-type"]}
									</Badge>
								</td>
								<td>
									<Ref id={t.sender} to={`/address/${t.sender}`} />
								</td>
								<td>
									{payment?.amount
										? `${amount(payment.amount)} ALGO`
										: asset?.amount
											? `${asset.amount} base units · Asset #${asset["asset-id"] ?? "—"}`
											: app
												? `App #${app}`
												: "—"}
									{receiver && (
										<>
											{" "}
											to <Ref id={receiver} to={`/address/${receiver}`} />
										</>
									)}
								</td>
								<td>{link}</td>
							</tr>
						);
					})}
				</tbody>
			</table>
			{pages > 1 && (
				<nav aria-label="Transaction pages">
					<Button
						type="button"
						disabled={!current}
						onClick={() => setPage(current - 1)}
					>
						Previous page
					</Button>
					<span role="status">
						Page {current + 1} of {pages}
					</span>
					<Button
						type="button"
						disabled={current + 1 >= pages}
						onClick={() => setPage(current + 1)}
					>
						Next page
					</Button>
				</nav>
			)}
			{!rows?.length && <EmptyState />}
		</section>
	);
}
