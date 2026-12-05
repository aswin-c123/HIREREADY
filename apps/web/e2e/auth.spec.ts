import { expect, test } from "@playwright/test";

test("register, see the dashboard, sign out, sign back in", async ({ page }) => {
  const email = `e2e-${Date.now()}@test.dev`;
  await page.goto("/register");
  await page.getByLabel("Name").fill("E2E Student");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();

  await expect(page).toHaveURL(/\/dashboard$/);
  await expect(page.getByRole("heading", { name: "Dashboard" })).toBeVisible();
  await expect(page.getByText("Solve your first problem to start the score.")).toBeVisible();

  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(/\/$/);

  await page.goto("/dashboard");
  await expect(page).toHaveURL(/\/signin\?next=%2Fdashboard/);
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill("wrong-password");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page.getByText("That email and password do not match.")).toBeVisible();

  await page.getByLabel("Password").fill("password123");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
});

test("duplicate email is a field error", async ({ page }) => {
  const email = `dupe-${Date.now()}@test.dev`;
  const register = async () => {
    await page.goto("/register");
    await page.getByLabel("Name").fill("Dupe");
    await page.getByLabel("Email").fill(email);
    await page.getByLabel("Password").fill("password123");
    await page.getByRole("button", { name: "Create account" }).click();
  };
  await register();
  await expect(page).toHaveURL(/\/dashboard$/);
  await page.context().clearCookies();
  await register();
  await expect(page.getByText("An account with this email already exists. Sign in instead.")).toBeVisible();
});
