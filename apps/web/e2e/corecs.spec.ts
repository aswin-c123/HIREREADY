import { expect, type Page, test } from "@playwright/test";

async function register(page: Page, tag: string) {
  await page.goto("/register");
  await page.getByLabel("Name").fill("Aspirant");
  await page.getByLabel("Email").fill(`${tag}-${Date.now()}@test.dev`);
  await page.getByLabel("Password").fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
}

test("core cs: subjects, background note, practice, and it stays apart from Aptitude", async ({ page }) => {
  await register(page, "cs-practice");
  await page.getByRole("link", { name: "Core CS" }).click();
  await expect(page.getByRole("heading", { name: "Core CS", exact: true })).toBeVisible();
  await expect(page.getByText("DBMS and SQL, coming soon")).toBeVisible();
  await expect(page.getByText("Object-oriented programming, coming soon")).toBeVisible();

  // switch subject: the topic cards follow
  await page.getByRole("button", { name: "Computer networks" }).click();
  await expect(page.getByRole("heading", { name: "Computer networks topics" })).toBeVisible();
  await page.getByRole("link", { name: /^Transport layer/ }).click();
  await expect(page.getByRole("heading", { name: "Transport layer", exact: true })).toBeVisible();

  // the Wikipedia note is shown with its source and licence, and there is no difficulty tag
  const note = page.getByText("Background: Transport layer");
  await note.click();
  await expect(page.getByRole("link", { name: "Wikipedia, Transport layer" })).toBeVisible();
  await expect(page.getByText("CC BY-SA 4.0")).toBeVisible();
  await expect(page.getByText(/^(Easy|Medium|Hard)$/)).toHaveCount(0);

  await page.getByRole("group", { name: "Answer options" }).getByRole("button").first().click();
  await page.getByRole("button", { name: "Check answer" }).click();
  await expect(page.getByRole("status").filter({ hasText: /Correct|Not quite/ })).toBeVisible();

  // the answer counts for Core CS, not for Aptitude
  await page.goto("/aptitude");
  await expect(page.getByText("Appears after your first answer")).toBeVisible();
  await page.goto("/core-cs");
  await expect(page.getByText(/Accuracy over your last 1 answers?/)).toBeVisible();

  await page.getByRole("link", { name: "Dashboard" }).click();
  await expect(page.getByText(/Based on .*Core CS/)).toBeVisible();
});

test("core cs: a mock exam starts from its own list and reviews under /core-cs", async ({ page }) => {
  await register(page, "cs-exam");
  await page.goto("/core-cs/exams");
  await expect(page.getByRole("heading", { name: "Mock exams" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Operating systems round" })).toBeVisible();
  // Aptitude's exams are not offered here
  await expect(page.getByRole("heading", { name: "Quantitative mini mock" })).toHaveCount(0);

  await page.getByRole("button", { name: "Bus", exact: true }).click();
  await page.getByLabel("Questions (5 to 50)").fill("5");
  await page.getByLabel("Minutes (5 to 120)").fill("10");
  await page.getByRole("button", { name: "Start custom exam" }).click();
  await expect(page).toHaveURL(/\/core-cs\/exam\/[0-9a-f-]+$/);
  await expect(page.getByText("0 of 5 answered")).toBeVisible();

  const options = page.getByRole("group", { name: "Answer options" }).getByRole("button");
  for (let i = 0; i < 4; i++) {
    await options.first().click();
    await page.getByRole("button", { name: "Save and next" }).click();
  }
  await options.first().click();

  // the one-exam-at-a-time rule spans modules, and Continue leads back to the right module
  await page.goto("/aptitude/exams");
  await expect(page.getByText("You have an exam running")).toBeVisible();
  await page.getByRole("link", { name: "Continue exam" }).click();
  await expect(page).toHaveURL(/\/core-cs\/exam\/[0-9a-f-]+$/);

  await page.getByRole("button", { name: "Submit exam" }).first().click();
  await page.getByRole("button", { name: "Submit exam" }).last().click();
  await expect(page).toHaveURL(/\/core-cs\/exam\/[0-9a-f-]+\/result$/);
  await expect(page.getByRole("heading", { name: "Custom exam" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Back to Core CS" })).toBeVisible();
});
