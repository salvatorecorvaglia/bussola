import type { Transaction } from "../../frontend/src/api/generated.ts";
import pages from "./group-pages.json";
export const address =
	"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAY5HFKQ";
const base = {
	sender: address,
	group: "A".repeat(43) + "=",
	id: "A".repeat(52),
	"tx-type": "pay",
	"confirmed-round": "7",
};
export const tx = {
	...base,
	"payment-transaction": { amount: "9007199254740993", receiver: address },
};

export const activity: Transaction[] = pages.flatMap<Transaction>(
	(page) => page.transactions,
);
export const degraded = {
	round: "7",
	stake: null,
	transactions: activity,
	degraded: true,
	warning: "Online stake unavailable",
};
