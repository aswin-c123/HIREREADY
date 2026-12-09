// Which elements shift on the workspace page (fast 4G profile)? Prints each layout shift with its source nodes.
import { createRequire } from "node:module";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
const here = path.dirname(fileURLToPath(import.meta.url));
const require = createRequire(path.join(here, "../../apps/web/package.json"));
const { chromium } = require("@playwright/test");
const world = JSON.parse(fs.readFileSync(path.join(here, "../results/world.json"), "utf8"));
const b = await chromium.launch(); const ctx = await b.newContext({ viewport: { width: 1440, height: 900 } });
const p = await ctx.newPage();
await p.goto("http://127.0.0.1:3100/signin"); await p.getByLabel("Email").fill("perfuser0007@perf.test"); await p.getByLabel("Password").fill("PerfTest-12345");
await p.getByRole("button", { name: "Sign in" }).click(); await p.waitForURL(/dashboard/);
const q = await ctx.newPage(); const c = await ctx.newCDPSession(q);
await c.send("Network.enable"); await c.send("Network.setCacheDisabled", { cacheDisabled: true });
await c.send("Network.emulateNetworkConditions", { offline: false, downloadThroughput: (9e6) / 8, uploadThroughput: 3e6 / 8, latency: 170 });
await q.addInitScript(() => { window.__s = []; new PerformanceObserver((l) => { for (const e of l.getEntries()) if (!e.hadRecentInput) window.__s.push({ t: Math.round(e.startTime), v: +e.value.toFixed(3), n: (e.sources || []).map((s) => (s.node && (s.node.nodeName + "." + (s.node.className || "").toString().slice(0, 40) + "#" + (s.node.id || ""))) + " " + JSON.stringify(s.previousRect) + "->" + JSON.stringify(s.currentRect)) }); }).observe({ type: "layout-shift", buffered: true }); });
await q.goto(`http://127.0.0.1:3100/problems/${world.problems[3].slug}`, { waitUntil: "networkidle" }); await q.waitForTimeout(1000);
console.log(JSON.stringify(await q.evaluate(() => window.__s), null, 1)); await b.close();
