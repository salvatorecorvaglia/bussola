import { useState } from "react";
import { Link } from "react-router-dom";
import type { Transaction } from "../../api/generated.ts";
import { resourcePath, useNetworkSearch } from "../../app/routes.tsx";
import { Button, EmptyState } from "../../components/ui/Controls.tsx";

import { describeTransaction } from "../../utils/operations.ts";
import { LedgerReference } from "./Reference.tsx";

const columns = ["Transaction", "Type", "Sender", "Details", "Round"] as const;
export function TransactionTable({ rows = [] }: { rows?: Transaction[] }) {
	const size = 25;
	const [page, setPage] = useState(0);
	const pages = Math.ceil(rows.length / size);
	const current = Math.max(0, Math.min(page, pages - 1));
	const search = useNetworkSearch();
	return (
		<section>
			<table aria-label="Transactions">
				<thead>
					<tr>
						{columns.map((h) => (
							<th scope="col" key={h}>
								{h}
							</th>
						))}
					</tr>
				</thead>
				<tbody>
					{rows.slice(current * size, (current + 1) * size).map((t) => {
						const {
							label,
							reference: ref,
							receiver,
							value,
						} = describeTransaction(t);
						const r = t["confirmed-round"];
						const link = r ? (
							<Link to={resourcePath("block", r) + search}>{r}</Link>
						) : (
							"—"
						);
						return (
							<tr key={t.id || r}>
								<td data-label={columns[0]}>
									<LedgerReference
										id={t.id ?? ""}
										to={resourcePath("tx", t.id ?? "")}
									/>
								</td>
								<td data-label={columns[1]}>
									<span className="operation" data-type={t["tx-type"]}>
										{label}
									</span>
								</td>
								<td data-label={columns[2]}>
									<LedgerReference
										id={t.sender}
										to={resourcePath("address", t.sender)}
									/>
								</td>
								<td data-label={columns[3]}>
									{value ?? (ref ? null : "—")}
									{ref && (
										<>
											{value && " · "}
											<Link to={resourcePath(ref.kind, ref.id) + search}>
												{ref.label}
											</Link>
										</>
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
								<td data-label={columns[4]}>{link}</td>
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
