// FO-101 and FO-102: the test guides in the backlog, automated.
import { expect, test, type Page } from "@playwright/test";
import { spawn, type ChildProcess } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const names = ["Formulate", "Recipes", "Market", "Orders", "Suppliers", "Ingredients", "Profiles", "Baselines", "System status"];
let dataDir: string;
let service: ChildProcess;

async function start() {
  service = spawn("../bin/feedoptima", { env: { ...process.env, FEEDOPTIMA_PORT: "8099", FEEDOPTIMA_DATA_DIR: dataDir }, stdio: "ignore" });
  await expect(async () => expect((await fetch("http://localhost:8099/api/health")).ok).toBe(true)).toPass({ timeout: 20_000 });
}

async function stop() {
  if (service.exitCode !== null) return;
  const exited = new Promise((resolve) => service.once("exit", resolve));
  service.kill();
  await exited;
}

async function follow(page: Page, name: string) {
  const menu = page.getByRole("button", { name: "Menu" });
  if (await menu.isVisible()) await menu.click();
  await page.getByRole("navigation").getByRole("link", { name, exact: true }).click();
}

test.beforeEach(async () => {
  dataDir = mkdtempSync(join(tmpdir(), "feedoptima-"));
  await start();
});
test.afterEach(async () => {
  await stop();
  rmSync(dataDir, { recursive: true, force: true });
});

test("every navigation item opens a page", async ({ page }) => {
  await page.goto("/");
  await expect(page.locator("nav a")).toHaveText(names);
  for (const name of names) {
    await follow(page, name);
    await expect(page.getByRole("heading", { level: 1, name })).toBeVisible();
    if (name !== "System status") await expect(page.getByText(/Not built yet This page arrives with FO-\d{3}/)).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  }
});

test("System status survives a refresh, and Back works", async ({ page }) => {
  await page.goto("/");
  await follow(page, "System status");
  await expect(page.getByText("Ready", { exact: true })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("heading", { name: "System status" })).toBeVisible();
  await expect(page.getByText("Ready", { exact: true })).toBeVisible();
  await page.goBack();
  await expect(page.getByRole("heading", { name: "Good feed at the lowest cost" })).toBeVisible();
});

test("unknown address shows Page not found", async ({ page }) => {
  const response = await page.goto("/nothing-here");
  expect(response?.status()).toBe(404);
  await expect(page.getByRole("heading", { name: "Page not found" })).toBeVisible();
  await page.getByRole("link", { name: "Go to the home page" }).click();
  await expect(page).toHaveURL("/");
});

test("a stopped service shows a banner, and Retry recovers", async ({ page }) => {
  await page.goto("/");
  await stop();
  await follow(page, "System status");
  await expect(page.getByRole("alert")).toContainText("Can't reach the FeedOptima service");
  await start();
  await page.getByRole("button", { name: "Retry" }).click();
  await expect(page.getByText("Ready", { exact: true })).toBeVisible();
  await expect(page.getByRole("alert")).toBeEmpty();
});

test("a damaged database is explained", async ({ page }) => {
  await stop();
  for (const suffix of ["-wal", "-shm"]) rmSync(join(dataDir, `feedoptima.db${suffix}`), { force: true });
  writeFileSync(join(dataDir, "feedoptima.db"), "not a database ".repeat(200));
  await start();
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "The database can't be used" })).toBeVisible();
  await expect(page.getByText("feedoptima.db")).toBeVisible();
});

test("the Database panel shows a seeded, protected schema", async ({ page }) => {
  await page.goto("/status");
  const value = (name: string) => page.locator("dl div", { has: page.getByText(name, { exact: true }) }).locator("dd");
  await expect(value("Schema version")).toHaveText("1");
  await expect(value("Foreign keys")).toHaveText("On");
  await expect(value("Event log protection")).toHaveText("On");
  await expect(value("Money columns")).toHaveText("All whole kobo");

  const rows = page.getByRole("table", { name: "Tables" }).getByRole("row");
  const before = await rows.allTextContents();
  for (const expected of ["animal_profiles12", "baselines12", "ingredients2,050", "suppliers520"]) expect(before).toContain(expected);
  for (const text of (await page.getByRole("table", { name: "Money columns" }).getByRole("row").allTextContents()).slice(1)) expect(text).toMatch(/INTEGERkobo$/);

  await page.getByRole("button", { name: "Run schema self-test" }).click();
  await expect(page.getByText("Blocked", { exact: true })).toHaveCount(3);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);

  await stop();
  await start();
  await page.reload();
  await expect(value("Schema version")).toHaveText("1");
  expect(await rows.allTextContents()).toEqual(before);
});
