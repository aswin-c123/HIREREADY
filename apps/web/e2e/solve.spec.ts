import { expect, type Page, test } from "@playwright/test";

const WRONG = "class Solution:\n    def maxProfit(self, prices):\n        return max(prices) - min(prices)\n";
const RIGHT = "class Solution:\n    def maxProfit(self, prices):\n        low, best = 10**9, 0\n        for p in prices:\n            low = min(low, p)\n            best = max(best, p - low)\n        return best\n";

async function setCode(page: Page, code: string) {
  await page.waitForFunction(() => (window as unknown as { monaco?: { editor: { getModels(): unknown[] } } }).monaco?.editor.getModels().length);
  await page.evaluate((c) => {
    (window as unknown as { monaco: { editor: { getModels(): { setValue(v: string): void }[] } } }).monaco.editor.getModels()[0].setValue(c);
  }, code);
}

test("solve a problem and see it on the roadmap and dashboard", async ({ page }) => {
  await page.goto("/register");
  await page.getByLabel("Name").fill("Solver");
  await page.getByLabel("Email").fill(`solve-${Date.now()}@test.dev`);
  await page.getByLabel("Password").fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/dashboard$/);

  await page.getByRole("link", { name: "DSA roadmap" }).click();
  await page.getByRole("button", { name: /^Sliding window, 0 of \d+ solved$/ }).click();
  await page.getByRole("link", { name: /Best day to sell stock/ }).click();
  await expect(page.getByRole("heading", { name: "Best day to sell stock" })).toBeVisible();

  await setCode(page, WRONG);
  await page.getByRole("button", { name: "Run" }).click();
  await expect(page.getByText("Wrong answer", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("Expected: 5")).toBeVisible();

  await setCode(page, RIGHT);
  await page.getByRole("button", { name: "Submit" }).click();
  await expect(page.getByText("Accepted, every hidden test passed")).toBeVisible();
  await expect(page.getByText(/^Solved\./)).toBeVisible();

  await page.getByRole("tab", { name: "Submissions" }).click();
  await expect(page.getByRole("cell", { name: "Accepted" })).toBeVisible();

  await page.getByRole("link", { name: "Back to sliding window" }).click();
  await expect(page.getByRole("button", { name: /^Sliding window, 1 of \d+ solved$/ })).toBeVisible();

  await page.getByRole("link", { name: "Dashboard" }).click();
  await expect(page.getByText(/^1 of \d+$/)).toBeVisible(); // DSA tile: 1 solved of the whole catalogue
  await expect(page.getByText("Based on DSA so far.", { exact: false })).toBeVisible();
  await expect(page.getByRole("cell", { name: "Accepted, 20 of 20" })).toBeVisible();
});
