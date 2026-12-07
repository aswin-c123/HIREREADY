import { expect, type Page, test } from "@playwright/test";
import { JD, RESUME } from "./fixtures/interview";

// Needs the brain running (real model or BRAIN_FAKE=1) and Ollama if real.
test.setTimeout(480_000);

async function register(page: Page, tag: string) {
  await page.goto("/register");
  await page.getByLabel("Name").fill("Aspirant");
  await page.getByLabel("Email").fill(`${tag}-${Date.now()}@test.dev`);
  await page.getByLabel("Password").fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
}

const ANSWER =
  "I built a library management system in Java with Spring Boot and MySQL. I designed the loans and members tables, wrote the REST endpoints, and added an index so searches stayed fast. A hash map gives constant time lookups on average, and I used a team of three on the job portal where I led the work and we reviewed each other's code.";

test("text interview: set up, review the plan, answer every question, read the report", async ({ page }) => {
  await register(page, "iv-text");
  await page.getByRole("link", { name: "Mock interview" }).click();
  await expect(page.getByRole("heading", { name: "Mock interview" })).toBeVisible();
  await page.getByRole("link", { name: "New interview" }).click();

  await page.getByLabel("Job description").fill(JD);
  await page.getByLabel("Your resume").fill(RESUME);
  await page.getByRole("button", { name: "10", exact: true }).click();
  await page.getByRole("button", { name: "Prepare my interview" }).click();

  // plan review
  await expect(page.getByRole("button", { name: "Start interview" })).toBeVisible({ timeout: 120_000 });
  await expect(page.getByText("The job against your resume")).toBeVisible();
  await page.getByRole("button", { name: "Start interview" }).click();

  // live room
  await expect(page).toHaveURL(/\/live$/);
  const heard = page.getByLabel("The interviewer");
  await expect(heard).toContainText("Hello", { timeout: 20_000 });
  for (let i = 0; i < 40 && /\/live$/.test(page.url()); i++) {
    const box = page.getByLabel("Your answer");
    if (!(await box.isVisible())) break;
    const before = (await heard.innerText()).trim();
    if (!(await box.fill(ANSWER, { timeout: 5000 }).then(() => true, () => false))) continue;
    if (!(await page.getByRole("button", { name: "Send answer" }).click({ timeout: 5000 }).then(() => true, () => false))) continue;
    await expect
      .poll(async () => !/\/live$/.test(page.url()) || ((await heard.count()) > 0 && (await heard.innerText({ timeout: 2000 }).catch(() => before)).trim() !== before), { timeout: 60_000 })
      .toBe(true);
  }

  // report
  await expect(page).toHaveURL(/\/interview\/[0-9a-f-]+$/, { timeout: 30_000 });
  await expect(page.getByText("Question by question")).toBeVisible({ timeout: 60_000 });
  await expect(page.getByRole("region", { name: "Scores" })).toBeVisible({ timeout: 180_000 });
  await expect(page.getByText(/Checked against a reference answer|AI judgement only/).first()).toBeVisible();
});

test("an unreadable resume file shows a plain message and keeps the page usable", async ({ page }) => {
  await register(page, "iv-file");
  await page.goto("/interview/new");
  await page.locator("#resume-file").setInputFiles({ name: "resume.pdf", mimeType: "application/pdf", buffer: Buffer.from("not really a pdf") });
  await expect(page.getByRole("alert").filter({ hasText: /./ }).first()).toBeVisible();
  await page.getByLabel("Your resume").fill(RESUME);
  await expect(page.getByRole("button", { name: "Prepare my interview" })).toBeEnabled();
});
