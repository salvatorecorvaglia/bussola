import { useState } from "react";
import type * as api from "../../api/generated.ts";
import { Abi } from "./Abi.tsx";
import { Fields } from "./Fields.tsx";
export function Tree({ t, depth = 0 }: { t: api.Transaction; depth?: number }) {
	const [open, expand] = useState(!depth);
	const args = t["application-transaction"]?.["application-args"];
	const a = t["asset-transfer-transaction"];
	return (
		<details open={open} onToggle={(e) => expand(e.currentTarget.open)}>
			<summary>
				Depth {depth} ·{" "}
				<span
					className={
						/rekey|close|clawback/i.test(t.operation ?? "")
							? "important"
							: undefined
					}
				>
					{t.operation || t["tx-type"]}
				</span>{" "}
				{a && `· ${a.amount} base units`}
			</summary>
			{open && (
				<>
					<Fields
						obj={
							a
								? {
										...t,
										"asset-transfer-transaction": {
											...a,
											amount: undefined,
											"base-units": a.amount,
										},
									}
								: t
						}
					/>
					{Array.isArray(args) && args.length > 0 && <Abi args={args} />}
					{depth >= 32 && t["inner-txns"]?.length ? (
						<p>Depth limit reached</p>
					) : (
						Array.isArray(t["inner-txns"]) &&
						t["inner-txns"].map((child: api.Transaction, i: number) => (
							<Tree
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
