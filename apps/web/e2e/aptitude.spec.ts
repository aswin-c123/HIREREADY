import { expect, type Page, test } from "@playwright/test";

async function register(page: Page, tag: string) {
  await page.goto("/register");
  await page.getByLabel("Name").fill("Aspirant");
  await page.getByLabel("Email").fill(`${tag}-${Date.now()}@test.dev`);
  await page.getByLabel("Password").fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
}

test("practice a topic: answer, see the solution, stats and the dashboard", async ({ page }) => {
  await register(page, "apt-practice");
  await page.getByRole("link", { name: "Aptitude" }).click();
  await expect(page.getByRole("heading", { name: "Aptitude", exact: true })).toBeVisible();
  await expect(page.getByText("Verbal ability, coming soon")).toBeVisible();

  await page.getByRole("link", { name: /^Percentages/ }).click();
  await expect(page.getByRole("heading", { name: "Percentages", exact: true })).toBeVisible();
  const check = page.getByRole("button", { name: "Check answer" });
  await expect(check).toBeDisabled();

  await page.getByRole("group", { name: "Answer options" }).getByRole("button").first().click();
  await check.click();
  await expect(page.getByRole("status").filter({ hasText: /Correct|Not quite/ })).toBeVisible();
  await expect(page.getByRole("group", { name: "Answer options" }).getByRole("button").first()).toBeDisabled();
  await expect(page.getByText("1 of 1 correct").or(page.getByText("0 of 1 correct"))).toBeVisible();

  await page.getByRole("button", { name: "Next question" }).click();
  await expect(page.getByRole("button", { name: "Check answer" })).toBeDisabled();

  await page.getByRole("link", { name: "Dashboard" }).click();
  await expect(page.getByText("Aptitude", { exact: true }).first()).toBeVisible();
  await expect(page.getByText(/Based on .*Aptitude/)).toBeVisible();
});

test("take a mock exam: answer, flag, submit and review", async ({ page }) => {
  await register(page, "apt-exam");
  await page.goto("/aptitude/exams");
  await expect(page.getByRole("heading", { name: "Mock exams" })).toBeVisible();

  // a custom exam keeps the test short and does not need 20 questions in a topic
  await page.getByRole("button", { name: "Percentages", exact: true }).click();
  await page.getByLabel("Questions (5 to 50)").fill("5");
  await page.getByLabel("Minutes (5 to 120)").fill("10");
  await page.getByRole("button", { name: "Start custom exam" }).click();
  await expect(page).toHaveURL(/\/aptitude\/exam\/[0-9a-f-]+$/);
  await expect(page.getByRole("timer")).toBeVisible();
  await expect(page.getByText("0 of 5 answered")).toBeVisible();

  const options = page.getByRole("group", { name: "Answer options" }).getByRole("button");
  await options.nth(1).click();
  await expect(page.getByText("1 of 5 answered")).toBeVisible();
  await page.getByRole("button", { name: "Flag for review" }).click();
  await expect(page.getByRole("button", { name: "Remove flag" })).toBeVisible();
  await page.getByRole("button", { name: "Save and next" }).click();
  await expect(page.getByText("Question 2 of 5")).toBeVisible();
  await options.first().click();
  await page.getByRole("button", { name: "Question 1, answered, flagged" }).click();
  await expect(page.getByText("Question 1 of 5")).toBeVisible();
  await expect(options.nth(1)).toHaveAttribute("aria-pressed", "true"); // the saved answer is still marked

  await expect(page.getByText("could not be saved")).toHaveCount(0); // every save succeeded

  // reload mid-exam: the answers and the clock come back from the server
  await page.reload();
  await expect(page.getByText("2 of 5 answered")).toBeVisible();

  // a second exam cannot start while this one runs
  await page.goto("/aptitude/exams");
  await expect(page.getByText("You have an exam running")).toBeVisible();
  await page.getByRole("link", { name: "Continue exam" }).click();

  await page.getByRole("button", { name: "Submit exam" }).first().click();
  await expect(page.getByText(/3 questions are unanswered and will score 0/)).toBeVisible();
  await page.getByRole("button", { name: "Submit exam" }).last().click();

  await expect(page).toHaveURL(/\/result$/);
  await expect(page.getByRole("heading", { name: "Custom exam" })).toBeVisible();
  await expect(page.getByText("3 skipped", { exact: false })).toBeVisible();
  await expect(page.getByText("Custom exams are not ranked")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Answer sheet" })).toBeVisible();
  await page.getByRole("tab", { name: "All questions" }).click();
  await expect(page.getByText(/^Q5$/)).toBeVisible();
  await expect(page.getByText(/Correct answer: [A-E]\./).first()).toBeVisible();
});
