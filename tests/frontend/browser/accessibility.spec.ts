import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

import { address, tx } from "../fixtures";

test.beforeEach(async ({ page }) => {
	await page.addInitScript(() => localStorage.setItem("live", "false"));
	await page.route("**/api/v1/**", (r) => {
		const path = new URL(r.request().url()).pathname;
		const data: Record<string, unknown> = {
			[`transactions/${tx.id}`]: { transaction: tx },
			[`groups/${"A".repeat(43)}`]: { transactions: [tx] },
			"applications/1": {
				application: { id: "1", params: { creator: address } },
			},
			"assets/1": {
				asset: {
					index: "1",
					params: {
						creator: address,
						total: "1",
						decimals: "0",
						name: "N".repeat(500),
					},
				},
			},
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
for (const width of [320, 360, 768, 1280]) {
	test(`accessible explorer routes at ${width}px`, async ({ page }) => {
		await page.setViewportSize({ width, height: 800 });
		for (const path of [
			"/",
			"/block/7",
			`/address/${address}`,
			`/tx/${tx.id}`,
			`/group/${"A".repeat(43)}`,
			"/app/1",
			"/asset/1",
			"/missing",
		]) {
			await page.goto(`${path}?network=mainnet`);
			await expect(
				page.locator(
					path === "/"
						? ".block-line"
						: path === "/missing"
							? "h1"
							: path.startsWith("/address") || path.startsWith("/block")
								? "tbody tr"
								: "section",
				),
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
	await expect(page).toHaveURL(/block\/7\?network=mainnet$/);
	await expect(page.getByText("1 top-level transactions")).toBeVisible();
	await page.goBack();
	await expect(page.getByLabel("Transaction type")).toHaveValue("pay");
});

test("deep transaction trees and long extension fields fit narrow screens", async ({
	page,
}) => {
	let nested: object = { "provider-field": "x".repeat(4096) };
	for (let i = 0; i < 16; i++) nested = { layer: nested };
	let child: object = { ...tx, extension: nested };
	for (let i = 0; i < 32; i++) child = { ...tx, "inner-txns": [child] };
	await page.route("**/transactions/**", (r) =>
		r.fulfill({ json: { transaction: child } }),
	);
	await page.setViewportSize({ width: 320, height: 800 });
	await page.goto(`/tx/${tx.id}?network=mainnet`);
	for (let i = 1; i <= 32; i++)
		await page.getByText(`Depth ${i} ·`, { exact: false }).first().click();
	const leaf = page.getByText("x".repeat(4096), { exact: true });
	await expect(leaf).toHaveCount(0);
	for (let level = 0; level < 17; level++) {
		const label = page
			.locator("dt")
			.filter({ hasText: level === 0 ? /^extension$/ : /^layer$/ })
			.nth(level === 0 ? 0 : level - 1);
		await label.locator("..").locator("summary").first().click();
	}
	await expect(leaf).toBeVisible();
	for (const width of [320, 360, 375, 390, 412, 430, 480]) {
		await page.setViewportSize({ width, height: 800 });
		expect(
			await page.evaluate(() => document.documentElement.scrollWidth),
		).toBeLessThanOrEqual(width);
		expect(await leaf.evaluate((node) => node.clientWidth)).toBeGreaterThan(96);
		expect(
			await leaf.evaluate((node) => node.scrollWidth <= node.clientWidth + 1),
		).toBe(true);
	}
});

test("record summaries remain accessible in light mode", async ({ page }) => {
	await page.addInitScript(() => localStorage.setItem("theme", "light"));
	for (const [path, label] of [
		["address/" + address, "Balance"],
		["tx/" + tx.id, "Fee"],
		["block/7", "Inner transactions"],
		["asset/1", "Total supply"],
		["app/1", "Approval program"],
	]) {
		await page.goto("/" + path + "?network=mainnet");
		await expect(page.locator(".record-overview")).toContainText(label);
		if (path.startsWith("address"))
			await expect(page.locator("tbody tr")).toBeVisible();
		const report = await new AxeBuilder({ page })
			.withTags(["wcag2a", "wcag2aa", "wcag21aa"])
			.analyze();
		expect
			.soft(
				report.violations.map((v) => [v.id, v.nodes[0].target]),
				path,
			)
			.toEqual([]);
	}
});

for (const width of [320, 360, 768, 1280]) {
	test(
		"dashboard theme round trip at " + width,
		async ({ page, browserName }) => {
			await page.clock.setFixedTime(new Date("2026-01-01T10:00:00Z"));
			await page.setViewportSize({ width, height: 800 });
			await page.emulateMedia({ reducedMotion: "reduce" });
			await page.goto("/?network=mainnet");
			await expect(page.locator(".tx-line")).toBeVisible();
			await page.evaluate(() => document.fonts.ready.then(() => true));
			const theme = page.getByLabel("Light theme");
			const capture = async () => {
				await page.mouse.move(0, 0);
				await expect
					.poll(() => page.evaluate(() => document.documentElement.scrollWidth))
					.toBeLessThanOrEqual(width);
				return page.screenshot({
					fullPage: true,
					animations: "disabled",
				});
			};
			const dark = await capture();
			await theme.click();
			await expect(theme).toHaveAttribute("aria-pressed", "true");
			const light = await capture();
			expect(light.equals(dark)).toBe(false);
			if (browserName === "chromium") {
				for (const [name, image] of [
					["dark", dark],
					["light", light],
				] as const) {
					expect(image).toMatchSnapshot(`dashboard-${width}-${name}.png`, {
						maxDiffPixelRatio: 0.001,
					});
				}
			}
			await theme.click();
			await expect(theme).toHaveAttribute("aria-pressed", "false");
			await expect.poll(async () => (await capture()).equals(dark)).toBe(true);
		},
	);
}
