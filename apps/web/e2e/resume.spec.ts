import { readFile } from "node:fs/promises";
import path from "node:path";
import { expect, type Page, test } from "@playwright/test";

// Needs the API and the brain running. The fixture resume is made up. SHOTS=dir saves screenshots.
test.setTimeout(240_000);

const JD = `Requirements:
Strong Python and Django or Flask.
REST APIs, PostgreSQL, Redis, Docker, unit testing, Git.
Good communication.
Nice to have: AWS, Kubernetes.`;

async function register(page: Page, tag: string) {
  await page.goto("/register");
  await page.getByLabel("Name").fill("Aspirant");
  await page.getByLabel("Email").fill(`${tag}-${Date.now()}@test.dev`);
  await page.getByLabel("Password").fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
}

const shot = async (page: Page, name: string) => {
  if (process.env.SHOTS) await page.screenshot({ path: path.join(process.env.SHOTS, `${name}.png`), fullPage: true });
};

test("resume review: score, tick what is true, download, and delete", async ({ page }) => {
  await register(page, "rs");
  await page.getByRole("link", { name: "Resume review" }).click();
  await expect(page.getByRole("heading", { name: "Resume review" })).toBeVisible();
  const check = page.getByRole("button", { name: "Check my resume" });
  await expect(check).toBeDisabled();

  await page.locator("#resume-file").setInputFiles(path.join(__dirname, "fixtures", "resume.pdf"));
  await expect(page.getByText("Found:")).toBeVisible();
  await page.getByLabel("Job title").fill("Backend Developer");
  await page.getByLabel("Job description").fill(JD);
  await shot(page, "1-start");
  await check.click();

  const estimate = page.getByRole("region", { name: "Match estimate" });
  await expect(estimate.getByText("Job keywords")).toBeVisible();
  const before = Number(await estimate.locator(".score").innerText());
  expect(before).toBeGreaterThan(20);
  await expect(page.getByRole("region", { name: "Keywords from the job" }).getByText("Missing").first()).toBeVisible();
  await shot(page, "2-report");

  await page.getByRole("link", { name: "Improve my resume" }).click();
  await expect(page.getByText("Writing suggestions")).toBeHidden({ timeout: 150_000 });
  await expect(page.getByRole("region", { name: "Summary" })).toBeVisible();
  const score = page.getByTestId("score");
  const download = page.getByRole("button", { name: "Review and download" });
  const preview = page.getByRole("region", { name: "Resume preview" });
  await expect(score).toHaveText(String(before));

  // a skill, then a new line with a blank that has to be filled
  await page.getByRole("region", { name: "Skills", exact: true }).getByRole("button", { name: "Redis" }).click();
  await expect.poll(async () => Number(await score.innerText())).toBeGreaterThan(before);
  await expect(preview).toContainText("Redis");
  const fresh = page.getByRole("button", { name: "This is true, add it" }).first();
  await fresh.click();
  const blank = page.getByLabel(/^Fill in:/).first();
  await expect(blank).toBeVisible();
  await expect(page.getByText(/before you can download/)).toBeVisible();
  await expect(download).toBeDisabled();
  for (const box of await page.getByLabel(/^Fill in:/).all()) await box.fill("40 percent");
  await expect(download).toBeEnabled();
  await expect(preview).toContainText("40 percent");

  await page.getByRole("button", { name: "I am building it, add as In progress" }).click();
  await expect(preview).toContainText("(In progress)");
  await shot(page, "3-improve");

  // ticks are still there after a reload
  await expect(download).toBeEnabled();
  await page.reload();
  await expect(preview).toContainText("(In progress)");
  await expect(preview).toContainText("40 percent");

  await download.click();
  await expect(page.getByRole("heading", { name: "Your new resume" })).toBeVisible();
  await preview.getByRole("button", { name: /Library Portal/ }).click();
  await page.getByLabel("Edit line").fill("College Library Portal | Django, MySQL");
  await page.getByRole("button", { name: "Save line" }).click();
  await expect(preview).toContainText("College Library Portal");
  await shot(page, "4-download");

  for (const [button, ext, magic] of [["Download PDF", "pdf", "%PDF-"], ["Download Word", "docx", "PK"]]) {
    const wait = page.waitForEvent("download");
    await page.getByRole("button", { name: button }).click();
    const file = await wait;
    expect(file.suggestedFilename()).toBe(`MEERA C resume.${ext}`);
    expect((await readFile(await file.path())).subarray(0, magic.length).toString()).toBe(magic);
  }

  await page.getByRole("link", { name: "Start a mock interview with this resume" }).click();
  await expect(page.getByLabel("Your resume")).toHaveValue(/College Library Portal/);
  await expect(page.getByLabel("Job description")).toHaveValue(/Backend Developer/);

  await page.getByRole("link", { name: "Dashboard" }).click();
  await expect(page.getByRole("link", { name: /ATS score/ })).toContainText("of 100");

  await page.getByRole("link", { name: "Resume review" }).click();
  await expect(page.getByRole("region", { name: "Earlier checks" })).toContainText("Backend Developer");
  await shot(page, "5-saved");
  page.on("dialog", (d) => d.accept());
  await page.getByRole("button", { name: "Delete" }).click();
  await expect(page.getByRole("region", { name: "Saved resumes" })).toBeHidden();
  await expect(page.getByText("Your checks show up here.")).toBeVisible();
});

test("a resume file that cannot be read offers pasting instead", async ({ page }) => {
  await register(page, "rs-file");
  await page.goto("/resume");
  await page.locator("#resume-file").setInputFiles({ name: "resume.pdf", mimeType: "application/pdf", buffer: Buffer.from("not really a pdf") });
  await expect(page.getByRole("alert").filter({ hasText: "Upload a PDF or a Word" })).toBeVisible();
  await page.getByRole("button", { name: "Paste the text instead" }).click();
  const text = (await readFile(path.join(__dirname, "fixtures", "interview.ts"), "utf-8")).match(/RESUME = `([\s\S]*?)`/)?.[1];
  await page.getByLabel("Resume text").fill(text ?? `Asha Verma\nasha@example.com\nPROJECTS\nLibrary system\n- ${"Built a loans module for the library in Java. ".repeat(6)}`);
  await page.getByRole("button", { name: "Use this text" }).click();
  await expect(page.getByText("Found:")).toBeVisible();
});

test("a skill spelled unlike the job's can take the job's spelling", async ({ page }) => {
  await register(page, "rs-words");
  await page.goto("/resume");
  await page.getByRole("button", { name: "Paste the text instead" }).click();
  await page.getByLabel("Resume text").fill(`Asha Verma
asha@example.com
SKILLS
Backend: REST APIs, Django, MySQL
EXPERIENCE
Intern | Acme | 2025
- Developed REST APIs in Django for the order and billing screens of a small shop.
- Wrote MySQL queries for the daily sales report that the store managers read.`);
  await page.getByRole("button", { name: "Use this text" }).click();
  await page.getByLabel("Job title").fill("Backend Developer");
  await page.getByLabel("Job description").fill("Requirements: RESTful APIs, Django, MySQL.");
  await page.getByRole("button", { name: "Check my resume" }).click();
  await page.getByRole("link", { name: "Improve my resume" }).click();
  await expect(page.getByText("Writing suggestions")).toBeHidden({ timeout: 150_000 });
  await expect(page.getByText("The job's spelling: RESTful APIs")).toBeVisible();

  const preview = page.getByRole("region", { name: "Resume preview" });
  const card = page.getByRole("region", { name: "Spelling and order" });
  await expect(card).toContainText("REST APIs as RESTful APIs");
  await card.getByRole("button", { name: "Use this wording" }).click();
  await expect(preview).toContainText("RESTful APIs, Django, MySQL");

  await page.getByRole("button", { name: "Review and download" }).click();
  const wait = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download PDF" }).click();
  expect((await readFile(await (await wait).path())).subarray(0, 5).toString()).toBe("%PDF-");
});
