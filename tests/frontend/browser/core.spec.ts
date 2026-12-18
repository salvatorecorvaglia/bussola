import { expect, test } from "@playwright/test";
import { activity, degraded } from "../fixtures";

test.beforeEach(async ({ page }) => {
	await page.route("**/api/v1/networks*", (r) =>
		r.fulfill({ json: { networks: ["mainnet"] } }),
	);
});
test("disabled network and extra segments never fetch a block", async ({
	page,
}) => {
	let calls = 0;
	await page.route("**/blocks/**", (r) => {
		calls++;
		return r.abort();
	});
	await page.goto("/block/5?network=testnet");
	await expect(page.getByRole("alert")).toContainText("testnet");
	await expect(page).toHaveURL(/network=testnet/);
	await page.goto("/block/5/extra?network=mainnet");
	await expect(page.getByRole("heading")).toHaveText("Page not found");
	expect(calls).toBe(0);
});
test("pause freezes polling until manual refresh", async ({ page }) => {
	await page.addInitScript(() => Reflect.deleteProperty(window, "EventSource"));
	await page.clock.install();
	let calls = 0;
	await page.route("**/dashboard?*", (r) =>
		r.fulfill({
			json: {
				round: String(++calls),
				stake: null,
				blocks: [],
				transactions: [],
			},
		}),
	);
	await page.goto("/?network=mainnet");
	await expect(page.locator(".metrics a")).toHaveText("1");
	await page.getByLabel("Auto-refresh").click();
	await expect(page.getByText("Paused")).toBeVisible();
	await page.getByLabel("Refresh activity").click();
	await expect.poll(() => calls).toBe(2);
	await page.clock.runFor(12000);
	expect(calls).toBe(2);
});
test("large mobile block has bounded rows and working navigation", async ({
	page,
}) => {
	await page.setViewportSize({ width: 360, height: 800 });
	await page.route("**/blocks/**", (r) =>
		r.fulfill({
			json: {
				round: "5",
				timestamp: "123",
				transactions: Array.from({ length: 1000 }, (_, i) => ({
					id: i
						.toString(2)
						.replaceAll("0", "A")
						.replaceAll("1", "B")
						.padStart(52, "A"),
					sender: "A".repeat(58),
					"tx-type": "pay",
					"payment-transaction": {
						amount: "1234567",
						receiver: "B".repeat(58),
					},
				})),
			},
		}),
	);
	await page.goto("/block/5?network=mainnet");
	await expect(page.getByText("1000 top-level transactions")).toBeVisible();
	await expect(page.locator("tbody tr")).toHaveCount(25);
	expect(await page.locator("*").count()).toBeLessThan(800);
	await page.getByText("Next page").click();
	await expect(page.getByText("Page 2 of 40")).toBeVisible();
	expect(
		await page.evaluate(() => document.documentElement.scrollWidth),
	).toBeLessThanOrEqual(360);
	await page.keyboard.press("Control+k");
	await expect(page.getByLabel("Search Algorand")).toBeFocused();
});
test("failed account page retains filter and previous page", async ({
	page,
}) => {
	const address = "A".repeat(58);
	await page.route("**/accounts/**", (r) => {
		const url = new URL(r.request().url());
		if (!url.pathname.endsWith("/transactions"))
			return r.fulfill({ json: { address, amount: "100" } });
		if (url.searchParams.has("next"))
			return r.fulfill({ status: 503, json: {} });
		return r.fulfill({ json: { transactions: [], "next-token": "second" } });
	});
	await page.goto(`/address/${address}?network=mainnet`);
	await page.getByLabel("Transaction type").selectOption("pay");
	await page.getByText("Next", { exact: true }).click();
	await expect(page.getByRole("alert")).toBeVisible();
	await page.getByText("Previous", { exact: true }).click();
	await expect(page.getByText("Page 1")).toBeVisible();
	await expect(page.getByLabel("Transaction type")).toHaveValue("pay");
});
test("keyboard search, persisted network and nested inspector", async ({
	page,
}) => {
	await page.route("**/networks*", (r) =>
		r.fulfill({ json: { networks: ["mainnet", "testnet"] } }),
	);
	await page.addInitScript(() => {
		localStorage.setItem("network", "testnet");
		localStorage.setItem("live", "false");
	});
	await page.route("**/dashboard?*", (r) =>
		r.fulfill({
			json: {
				round: "12",
				stake: null,
				warnings: ["No supply", "No headers"],
				warning: "No headers",
			},
		}),
	);
	await page.goto("/");
	await expect(page).toHaveURL(/network=testnet/);
	await expect(page.getByText("No supply · No headers")).toBeVisible();
	const input = page.getByLabel("Search Algorand", { exact: true });
	await input.fill("005");
	await input.press("Enter");
	await expect(
		page.getByRole("link", { name: "block", exact: true }),
	).toBeFocused();
	const id = "A".repeat(52);
	const inner = { sender: "A".repeat(58), "tx-type": "pay" };
	await page.route("**/transactions/**", (r) =>
		r.fulfill({
			json: { transaction: { ...inner, id, "inner-txns": [inner] } },
		}),
	);
	await input.fill(id);
	await input.press("Enter");
	await expect(page).toHaveURL(/tx\/A+\?network=testnet/);
	await page.getByText(/Depth 1/).click();
	await expect(page.getByText("sender", { exact: true })).toHaveCount(2);
});
test("malformed data shows a retryable error", async ({ page }) => {
	let bad = true;
	await page.route("**/blocks/**", (r) =>
		r.fulfill({
			json: {
				round: "7",
				timestamp: "2",
				transactions: bad ? [{ sender: "bad" }] : [],
			},
		}),
	);
	await page.goto("/block/7?network=mainnet");
	await expect(page.getByRole("alert")).toBeVisible();
	bad = false;
	await page.getByText("Retry").click();
	await expect(page.getByText("No records available")).toBeVisible();
});
test("canceled name lookup cannot navigate after a new search", async ({
	page,
}) => {
	await page.addInitScript(() => localStorage.setItem("live", "false"));
	await page.route("**/dashboard?*", (r) =>
		r.fulfill({ json: { round: "1", stake: null } }),
	);
	let release!: () => void;
	const pending = new Promise<void>((resolve) => {
		release = resolve;
	});
	await page.route("**/nfd/**", async (r) => {
		await pending;
		await r.fulfill({ json: { address: "A".repeat(58) } });
	});
	await page.goto("/?network=mainnet");
	const search = page.getByRole("textbox", { name: "Search Algorand" });
	await search.fill("alice.algo");
	const request = page.waitForRequest("**/nfd/**");
	await search.press("Enter");
	await request;
	await search.fill("7");
	release();
	await expect(
		page.getByRole("link", { name: "block", exact: true }),
	).toBeVisible();
	await page.waitForLoadState("networkidle");
	await expect(page).toHaveURL(/\/?\?network=mainnet$/);
	await expect(search).toHaveValue("7");
});
test("block navigation stops at uint64 maximum and preview is bounded", async ({
	page,
}) => {
	const round = "18446744073709551615";
	await page.route("**/blocks/**", (r) =>
		r.fulfill({
			json: {
				round,
				timestamp: "1",
				transactions: [],
				extension: "x".repeat(20000),
			},
		}),
	);
	await page.goto(`/block/${round}?network=mainnet`);
	await expect(page.getByText("Previous")).toHaveAttribute(
		"href",
		"/block/18446744073709551614?network=mainnet",
	);
	await expect(page.getByRole("link", { name: "Next" })).toHaveCount(0);
	await page.getByText("JSON", { exact: true }).click();
	await expect(page.getByText("Download full JSON")).toBeVisible();
	expect((await page.locator("pre").innerText()).length).toBeLessThanOrEqual(
		16000,
	);
	const download = page.waitForEvent("download");
	await page.getByText("Download full JSON").click();
	expect((await download).suggestedFilename()).toBe("bussola.json");
});
test("stale snapshot and ABI decode remain readable", async ({ page }) => {
	await page.addInitScript(() => localStorage.setItem("live", "false"));
	await page.route("**/dashboard?*", (r) =>
		r.fulfill({
			json: {
				round: "23",
				stake: null,
				stale: true,
				warning: "Showing cached activity",
			},
		}),
	);
	await page.goto("/?network=mainnet");
	await expect(page.getByText("Showing cached activity")).toBeVisible();
	const id = "A".repeat(52);
	await page.route("**/transactions/**", (r) =>
		r.fulfill({
			json: {
				transaction: {
					id,
					sender: "A".repeat(58),
					"tx-type": "appl",
					"application-transaction": {
						"application-id": "42",
						"application-args": ["wa0Rlw==", "gA=="],
					},
				},
			},
		}),
	);
	await page.route("**/abi/decode", (r) => {
		expect(r.request().postDataJSON()).toEqual({
			signature: "flag(bool)void",
			args: ["wa0Rlw==", "gA=="],
		});
		return r.fulfill({
			json: { signature: "flag(bool)void", values: ["true"] },
		});
	});
	await page.goto(`/tx/${id}?network=mainnet`);
	await page.getByLabel("ARC-4 signature").fill("flag(bool)void");
	await page.getByRole("button", { name: "Decode", exact: true }).click();
	await expect(page.locator("output")).toContainText("true");
});
test("repeated cursor can restart without leaking tokens", async ({ page }) => {
	const address = "A".repeat(58);
	await page.route("**/accounts/**", (r) =>
		r.fulfill({
			json: r.request().url().includes("/transactions")
				? { transactions: [], "next-token": "private-token" }
				: { address, amount: "42" },
		}),
	);
	await page.goto(
		`/address/${address}?network=mainnet&tab=transactions&type=hb`,
	);
	await expect(page.getByLabel("Transaction type")).toHaveValue("hb");
	const next = page.getByRole("button", { name: "Next", exact: true });
	await next.click();
	await expect(page.getByRole("alert")).toContainText("Repeated");
	await expect(next).toBeDisabled();
	expect(page.url()).not.toContain("private-token");
	await page.getByText("Restart history").click();
	await expect(next).toBeEnabled();
});

test("creation links and network switching preserve the resource", async ({
	page,
}) => {
	const address = "A".repeat(58);
	const id = "A".repeat(52);
	const creation = {
		id,
		sender: address,
		"tx-type": "appl",
		"application-transaction": { "application-id": "0" },
		"created-application-index": "101",
	};
	await page.route("**/networks*", (r) =>
		r.fulfill({ json: { networks: ["mainnet", "testnet"] } }),
	);
	await page.route("**/transactions/**", (r) =>
		r.fulfill({ json: { transaction: creation } }),
	);
	await page.route("**/applications/**", (r) =>
		r.fulfill({
			json: { application: { id: "101", params: { creator: address } } },
		}),
	);
	await page.goto(`/tx/${id}?network=mainnet`);
	const fields = page.getByText("Fields", { exact: true });
	await expect(fields).toBeVisible();
	await expect(page.getByText("application id", { exact: true })).toBeHidden();
	await fields.click();
	await expect(page.getByText("application id", { exact: true })).toBeVisible();
	await expect(page.locator('a[href^="/app/0?"]')).toHaveCount(0);
	await page.getByRole("link", { name: "101", exact: true }).click();
	await expect(page).toHaveURL(/app\/101\?network=mainnet$/);
	const selector = page.getByRole("combobox", { name: "Network" });
	await selector.click();
	await expect(page.getByRole("option", { name: "MainNet" })).toBeVisible();
	await page.keyboard.press("Escape");
	await expect(selector).toBeFocused();
	await selector.press("Enter");
	await page.getByRole("option", { name: "TestNet" }).click();
	await expect(page).toHaveURL(/app\/101\?network=testnet$/);
	await fields.click();
	await expect(page.getByText("creator", { exact: true })).toBeVisible();
});

test("dashboard expands blocks, updates the round and remembers theme", async ({
	page,
}) => {
	await page.addInitScript(() => localStorage.setItem("live", "false"));
	let round = 54291823;
	await page.route("**/dashboard?*", (r) => {
		round++;
		return r.fulfill({
			json: {
				round: String(round),
				seconds: 2.81,
				tps: 32.48,
				stake: "2140000000000000",
				blocks: Array.from({ length: 6 }, (_, i) => ({
					round: String(round - i),
					timestamp: "1700000000",
					count: "32",
				})),
				transactions: Array.from({ length: 5 }, (_, i) => ({
					id: "B".repeat(51) + String.fromCharCode(65 + i),
					sender: "A".repeat(58),
					"tx-type": ["pay", "axfer", "appl"][i % 3],
					"confirmed-round": String(round),
				})),
			},
		});
	});
	await page.goto("/?network=mainnet");
	await expect(page.locator(".block-line")).toHaveCount(5);
	await expect(page.locator(".metrics svg")).toHaveCount(0);
	await page.getByLabel("Refresh activity").click();
	await expect(page.locator(".metrics a")).toHaveText("54,291,825");
	await expect(page.locator(".metrics svg")).toHaveCount(0);
	await page.getByRole("button", { name: /View all/ }).click();
	await expect(page.locator(".block-line")).toHaveCount(6);
	await page.getByLabel("Light theme").click();
	await page.reload();
	await expect(page.getByLabel("Light theme")).toHaveAttribute(
		"aria-pressed",
		"true",
	);
});

test("dashboard loading respects reduced motion and retains data during refresh", async ({
	page,
}) => {
	await page.emulateMedia({ reducedMotion: "reduce" });
	await page.addInitScript(() => localStorage.setItem("live", "false"));
	let round = 0;
	const release: Array<() => void> = [];
	const responses = Array.from(
		{ length: 2 },
		() => new Promise<void>((resolve) => release.push(resolve)),
	);
	await page.route("**/dashboard?*", async (r) => {
		await responses[round];
		await r.fulfill({
			json: {
				round: String(++round),
				stake: null,
				blocks: [],
				transactions: [],
			},
		});
	});
	await page.goto("/?network=mainnet");
	await expect(page.locator(".loading .placeholder")).toHaveCount(6);
	expect(
		await page
			.locator(".placeholder")
			.first()
			.evaluate((el) => getComputedStyle(el, "::before").animationName),
	).toBe("none");
	release[0]();
	await expect(page.locator(".metrics a")).toHaveText("1");
	const request = page.waitForRequest("**/dashboard?*");
	await page.getByLabel("Refresh activity").click();
	await request;
	await expect(page.getByLabel("Refresh activity")).toHaveAttribute(
		"aria-busy",
		"true",
	);
	await expect(page.locator(".metrics a")).toHaveText("1");
	await expect(page.locator(".loading")).toHaveCount(0);
	release[1]();
	await expect(page.locator(".metrics a")).toHaveText("2");
});

for (const mode of ["http", "live", "polling"]) {
	test("resource links via " + mode, async ({ page }) => {
		if (mode === "http")
			await page.addInitScript(() => localStorage.setItem("live", "false"));
		if (mode === "polling")
			await page.addInitScript(() =>
				Reflect.deleteProperty(window, "EventSource"),
			);
		await page.route("**/dashboard?*", (r) =>
			mode === "live" ? r.abort() : r.fulfill({ json: degraded }),
		);
		await page.route("**/dashboard/stream?*", (r) =>
			r.fulfill({
				contentType: "text/event-stream",
				body:
					"data: " +
					JSON.stringify({
						...degraded,
						transactions: activity.map((t) => ({
							...t,
							"application-transaction": t["application-transaction"]
								? {
										"application-id":
											t["application-transaction"]["application-id"],
									}
								: undefined,
							"asset-transfer-transaction": t["asset-transfer-transaction"]
								? { "asset-id": "89" }
								: undefined,
						})),
					}) +
					"\n\n",
			}),
		);
		await page.goto("/?network=mainnet&tab=assets");
		for (const path of ["app/42", "asset/89", "app/99", "asset/77"])
			await expect(
				page.locator('#transactions a[href="/' + path + '?network=mainnet"]'),
			).toBeVisible();
		// The one-frame SSE fixture closes immediately. Failed fallback polling
		// must retain the streamed links while marking the snapshot stale.
		await expect(
			page.getByText(mode === "live" ? "Stale" : "Partial data", {
				exact: true,
			}),
		).toBeVisible();
		await expect(page.locator('#transactions a[href*="tab="]')).toHaveCount(0);
	});
}
test("Escape stays within search and edited signatures discard pending results", async ({
	page,
}) => {
	const t = activity[0];
	await page.route("**/transactions/**", (r) =>
		r.fulfill({ json: { transaction: t } }),
	);
	await page.goto("/tx/" + t.id + "?network=mainnet");
	const search = page.getByLabel("Search Algorand");
	await search.fill("123");
	const input = page.getByLabel("ARC-4 signature");
	await input.fill("old()void");
	await input.press("Escape");
	await expect(search).toHaveValue("123");
	const request = page.waitForRequest("**/abi/decode");
	await page.route("**/abi/decode", async (r) => {
		await input.fill("new()void");
		await r.fulfill({ json: { signature: "old()void", values: [] } });
	});
	await page.getByText("Decode", { exact: true }).click();
	await request;
	await expect(input).toHaveValue("new()void");
	await expect(page.locator("output")).toBeEmpty();
	await search.press("Escape");
	await expect(search).toHaveValue("");
});
