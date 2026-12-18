import { useState } from "react";
import type * as api from "../../api/generated.ts";
import { describeTransaction } from "../../utils/operations.ts";
import { Abi } from "./Abi.tsx";
import { Fields } from "./Fields.tsx";
export function TransactionTree({
	t,
	depth = 0,
}: {
	t: api.Transaction;
	depth?: number;
}) {
	const [open, expand] = useState(!depth);
	const args = t["application-transaction"]?.["application-args"];
	const { label, important, transferAmount } = describeTransaction(t);
	return (
		<details open={open} onToggle={(e) => expand(e.currentTarget.open)}>
			<summary>
				Depth {depth} ·{" "}
				<span className={important ? "important" : undefined}>{label}</span>{" "}
				{transferAmount && `· ${transferAmount}`}
			</summary>
			{open && (
				<>
					<Fields obj={t} context="tx" />
					{Array.isArray(args) && args.length > 0 && <Abi args={args} />}
					{depth >= 32 && t["inner-txns"]?.length ? (
						<p>Depth limit reached</p>
					) : (
						Array.isArray(t["inner-txns"]) &&
						t["inner-txns"].map((child: api.Transaction, i: number) => (
							<TransactionTree
								key={child["intra-round-offset"] ?? String(i)}
								t={child}
								depth={depth + 1}
							/>
						))
					)}
				</>
			)}
		</details>
	);
}
