import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const address = "A".repeat(58);
const tx = {
	sender: address,
	id: "B".repeat(52),
	"tx-type": "pay",
	"confirmed-round": "7",
	"payment-transaction": { amount: "9007199254740993", receiver: address },
};
test.beforeEach(async ({ page }) => {
	await page.addInitScript(() => localStorage.setItem("live", "false"));
	await page.route("**/api/v1/**", (r) => {
		const path = new URL(r.request().url()).pathname;
		const data: Record<string, unknown> = {
			networks: { networks: ["mainnet"] },
			dashboard: {
				round: "7",
				stake: null,
				blocks: [{ round: "7", timestamp: "50", count: "1" }],
				transactions: [tx],
			},
			"blocks/7": { round: "7", timestamp: "50", transactions: [tx] },
			[`accounts/${address}`]: { address, amount: "9007199254740993" },
			[`accounts/${address}/transactions`]: { transactions: [tx] },
		};
		return r.fulfill({ json: data[path.slice(8)] });
	});
});
for (const width of [360, 1280]) {
	test(`accessible dashboard, account and block at ${width}px`, async ({
		page,
	}) => {
		await page.setViewportSize({ width, height: 800 });
		for (const path of ["/", "/block/7", `/address/${address}`]) {
			await page.goto(`${path}?network=mainnet`);
			await expect(
				page.locator(path === "/" ? ".block-line" : "tbody tr"),
			).toBeVisible();
			const report = await new AxeBuilder({ page })
				.withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
				.analyze();
			expect
				.soft(
					report.violations.map((v) => [
						v.id,
						v.nodes.slice(0, 2).map((n) => n.target),
					]),
					path,
				)
				.toEqual([]);
			expect
				.soft(
					await page.evaluate(() => document.documentElement.scrollWidth),
					path,
				)
				.toBeLessThanOrEqual(width);
		}
	});
}
test("history restores filters on back", async ({ page }) => {
	await page.goto(`/address/${address}?network=mainnet`);
	await page.getByLabel("Transaction type").selectOption("pay");
	await page.getByRole("link", { name: "7", exact: true }).click();
	await expect(page.getByText("1 top-level transactions")).toBeVisible();
	await page.goBack();
	await expect(page.getByLabel("Transaction type")).toHaveValue("pay");
});
