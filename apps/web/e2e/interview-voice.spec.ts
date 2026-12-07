import path from "node:path";
import { expect, type Page, test } from "@playwright/test";
import { JD, RESUME } from "./fixtures/interview";

// A fake microphone plays a recorded answer (synthetic speech), so the whole voice path runs without a person.
// Needs the brain, the voice service and Ollama running.
const WAV = path.resolve(__dirname, "fixtures/answer-loop.wav");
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

test("voice interview: speak an answer, hear the next question, measure the pause", async ({ page }) => {
  await register(page, "iv-voice");
  await page.goto("/interview/new");
  await page.getByLabel("Job description").fill(JD);
  await page.getByLabel("Your resume").fill(RESUME);
  await page.getByRole("button", { name: "10", exact: true }).click();
  await page.getByRole("button", { name: "Voice", exact: true }).click();
  await page.getByRole("button", { name: "Prepare my interview" }).click();
  await page.getByRole("button", { name: "Start interview" }).click({ timeout: 120_000 });
  await expect(page).toHaveURL(/\/live$/);

  await page.getByRole("button", { name: "Start with voice" }).click();
  const heard = page.getByRole("region", { name: "What I heard" });
  // the recorded answer is recognised, sent, and the interviewer answers with a new question
  await expect(heard).toContainText(/library|loans|books|members/i, { timeout: 90_000 });
  await expect(page.getByLabel("Conversation so far")).toContainText("You:", { timeout: 60_000 });
  await expect.poll(async () => page.evaluate(() => (window.__ivTimings ?? []).filter((t) => t.endOfSpeechToFirstSoundMs >= 0).length), { timeout: 60_000 }).toBeGreaterThan(0);
  const timings = await page.evaluate(() => window.__ivTimings);
  console.log("TIMINGS", JSON.stringify(timings));
  console.log("TRACE", JSON.stringify(await page.evaluate(() => window.__ivTrace)));
  await page.getByRole("button", { name: "End interview" }).click();
  await page.getByRole("button", { name: "Yes, end" }).click();
  await expect(page).toHaveURL(/\/interview\/[0-9a-f-]+$/);
});
