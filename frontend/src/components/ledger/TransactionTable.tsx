import { useState } from "react";
import { Link, useLocation } from "react-router-dom";
import type { Transaction } from "../../api/generated.ts";
import { resourcePath } from "../../app/routes.tsx";
import { Button, EmptyState } from "../../components/ui/Controls.tsx";
import { amount } from "../../utils/format.ts";
import { operation, resource } from "../../utils/operations.ts";
import { LedgerReference } from "./Reference.tsx";
export function TransactionTable({ rows = [] }: { rows?: Transaction[] }) {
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
							ref = resource(t);
						const r = t["confirmed-round"];
						const link = r ? (
							<Link to={resourcePath("block", r) + search}>{r}</Link>
						) : (
							"—"
						);
						return (
							<tr key={t.id || r}>
								<td>
									<LedgerReference
										id={t.id ?? ""}
										to={resourcePath("tx", t.id ?? "")}
									/>
								</td>
								<td>
									<span className="operation" data-type={t["tx-type"]}>
										{operation(t)}
									</span>
								</td>
								<td>
									<LedgerReference
										id={t.sender}
										to={resourcePath("address", t.sender)}
									/>
								</td>
								<td>
									{payment?.amount ? (
										`${amount(payment.amount)} ALGO`
									) : asset?.amount ? (
										`${asset.amount} base units · Asset #${asset["asset-id"] ?? "—"}`
									) : ref?.id && BigInt(ref.id) > 0n ? (
										<Link to={resourcePath(ref.kind, ref.id) + search}>
											{ref.label} #{ref.id}
										</Link>
									) : (
										"—"
									)}
									{receiver && (
										<>
											{" "}
											to{" "}
											<LedgerReference
												id={receiver}
												to={resourcePath("address", receiver)}
											/>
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
