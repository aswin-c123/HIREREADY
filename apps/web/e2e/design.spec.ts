import { expect, type Page, test } from "@playwright/test";

const WRONG = "class MinStack:\n    def __init__(self):\n        self.s = []\n    def push(self, val):\n        self.s.append(val)\n    def pop(self):\n        self.s.pop()\n    def top(self):\n        return self.s[-1]\n    def getMin(self):\n        return self.s[-1]\n";
const RIGHT = "class MinStack:\n    def __init__(self):\n        self.s = []\n    def push(self, val):\n        self.s.append((val, min(val, self.s[-1][1]) if self.s else val))\n    def pop(self):\n        self.s.pop()\n    def top(self):\n        return self.s[-1][0]\n    def getMin(self):\n        return self.s[-1][1]\n";

async function setCode(page: Page, code: string) {
  await page.waitForFunction(() => (window as unknown as { monaco?: { editor: { getModels(): unknown[] } } }).monaco?.editor.getModels().length);
  await page.evaluate((c) => {
    (window as unknown as { monaco: { editor: { getModels(): { setValue(v: string): void }[] } } }).monaco.editor.getModels()[0].setValue(c);
  }, code);
}

test("solve a design (class) problem", async ({ page }) => {
  await page.goto("/register");
  await page.getByLabel("Name").fill("Designer");
  await page.getByLabel("Email").fill(`design-${Date.now()}@test.dev`);
  await page.getByLabel("Password").fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/dashboard$/);

  await page.goto("/problems/min-stack");
  await expect(page.getByRole("heading", { name: "Stack with constant-time minimum" })).toBeVisible();
  await expect(page.getByText("Calls:  MinStack(), push(-2), push(0), push(-3), getMin(), pop(), top(), getMin()")).toBeVisible();

  await setCode(page, WRONG);
  await page.getByRole("button", { name: "Run" }).click();
  await expect(page.getByText("Wrong answer", { exact: true }).first()).toBeVisible();
  await expect(page.getByText("First difference at call 8, getMin(): expected -2, got 0")).toBeVisible();

  await page.getByRole("tab", { name: "Custom input" }).click();
  await page.getByLabel(/Custom input/).fill('{"ops": ["MinStack", "push", "push", "getMin"], "args": [[], [3], [1], []]}');
  await setCode(page, RIGHT);
  await page.getByRole("button", { name: "Run" }).click();
  await expect(page.getByText("Sample cases passed")).toBeVisible();
  await expect(page.getByText("Custom, 1 of 1")).toBeVisible();

  await page.getByRole("button", { name: "Submit" }).click();
  await expect(page.getByText("Accepted, every hidden test passed")).toBeVisible();
});
