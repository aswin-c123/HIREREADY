import path from "node:path";
import { expect, type Page, test } from "@playwright/test";
import { JD, RESUME } from "./fixtures/interview";

// A fake microphone plays only keyboard clicks, mouse thumps and fan hum. None of it is speech, so no answer may be sent.
// Needs the brain, the voice service and Ollama running.
const WAV = path.resolve(__dirname, "fixtures/noise-loop.wav");
test.use({
  permissions: ["microphone"],
  launchOptions: { args: ["--use-fake-ui-for-media-stream", "--use-fake-device-for-media-stream", `--use-file-for-fake-audio-capture=${WAV}`, "--autoplay-policy=no-user-gesture-required"] },
});
test.setTimeout(240_000);

async function register(page: Page, tag: string) {
  await page.goto("/register");
  await page.getByLabel("Name").fill("Aspirant");
  await page.getByLabel("Email").fill(`${tag}-${Date.now()}@test.dev`);
  await page.getByLabel("Password").fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
}

test("voice interview: keyboard clicks and room noise are not taken for an answer", async ({ page }) => {
  await register(page, "iv-noise");
  await page.goto("/interview/new");
  await page.getByLabel("Job description").fill(JD);
  await page.getByLabel("Your resume").fill(RESUME);
  await page.getByRole("button", { name: "10", exact: true }).click();
  await page.getByRole("button", { name: "Voice", exact: true }).click();
  await page.getByRole("button", { name: "Prepare my interview" }).click();
  await page.getByRole("button", { name: "Start interview" }).click({ timeout: 120_000 });
  await expect(page).toHaveURL(/\/live$/);

  await page.getByRole("button", { name: "Start with voice" }).click();
  // let the greeting finish, then give the noise 30 seconds to fool the detector
  await expect(page.getByText(/your turn/i).first()).toBeVisible({ timeout: 60_000 });
  await page.waitForTimeout(30_000);
  await expect(page.getByLabel("Conversation so far")).not.toContainText("You:");
  // the detector never even fired: no "I did not catch that" either
  await expect(page.getByText("I did not catch that")).toHaveCount(0);
  const heard = (await page.getByRole("region", { name: "What I heard" }).innerText()).replace(/\s+/g, " ");
  expect(heard).toContain("Start speaking when you are ready.");
  // and typing mode closes the microphone altogether
  await page.getByRole("button", { name: "Type instead" }).click();
  await page.waitForTimeout(8_000);
  await expect(page.getByLabel("Conversation so far")).not.toContainText("You:");
  await page.getByRole("button", { name: "End interview" }).click();
  await page.getByRole("button", { name: "Yes, end" }).click();
  await expect(page).toHaveURL(/\/interview\/[0-9a-f-]+$/);
});
