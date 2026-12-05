import { defineConfig, devices } from "@playwright/test";

// Expects the stack to be running: Postgres, runner, API and `npm start` (or dev) on :3000.
export default defineConfig({
  testDir: "./e2e",
  timeout: 90_000,
  expect: { timeout: 15_000 },
  // E2E_BASE_URL=https://localhost tests the production stack, whose local certificate is self-signed
  use: {
    baseURL: process.env.E2E_BASE_URL ?? "http://localhost:3000",
    ignoreHTTPSErrors: Boolean(process.env.E2E_BASE_URL),
    trace: "retain-on-failure",
  },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 960 } } }],
});
