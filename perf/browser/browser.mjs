// Browser test: page timing and weight on the production build (port 3100) against the perf API.
// Run: node perf/browser/browser.mjs [out.json]   (the web server must be started by the perf procedure)
import { createRequire } from "node:module";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
const here = path.dirname(fileURLToPath(import.meta.url));
const require = createRequire(path.join(here, "../../apps/web/package.json"));
const { chromium } = require("@playwright/test");
const BASE = "http://127.0.0.1:3100";
const world = JSON.parse(fs.readFileSync(path.join(here, "../results/world.json"), "utf8"));
const slug = world.problems[3].slug;
const pages = [
  ["landing", "/"], ["dashboard", "/dashboard"], ["dsa roadmap", "/dsa"], ["workspace (Monaco)", `/problems/${slug}`],
  ["aptitude practice", `/aptitude/practice/${world.apt_topics[0]}`], ["core cs practice", `/core-cs/practice/${world.cs_topics[0]}`],
];
const profiles = {
  "local (no throttle)": null,
  "fast 4G (9 Mbit/s down, 170 ms RTT)": { offline: false, downloadThroughput: (9 * 1e6) / 8, uploadThroughput: (3 * 1e6) / 8, latency: 170 },
};
const med = (a) => [...a].sort((x, y) => x - y)[Math.floor(a.length / 2)];

async function measure(page, url) {
  await page.addInitScript(() => {
    window.__lcp = 0; window.__cls = 0;
    new PerformanceObserver((l) => { for (const e of l.getEntries()) window.__lcp = e.startTime; }).observe({ type: "largest-contentful-paint", buffered: true });
    new PerformanceObserver((l) => { for (const e of l.getEntries()) if (!e.hadRecentInput) window.__cls += e.value; }).observe({ type: "layout-shift", buffered: true });
  });
  await page.goto(BASE + url, { waitUntil: "networkidle", timeout: 60000 });
  await page.waitForTimeout(500);
  return page.evaluate(() => {
    const n = performance.getEntriesByType("navigation")[0];
    const fcp = performance.getEntriesByName("first-contentful-paint")[0];
    const res = performance.getEntriesByType("resource");
    const js = res.filter((r) => r.initiatorType === "script" || r.name.endsWith(".js"));
    const sum = (a) => a.reduce((s, r) => s + (r.transferSize || 0), 0);
    return { ttfb: n.responseStart, fcp: fcp ? fcp.startTime : 0, lcp: window.__lcp, cls: window.__cls, dcl: n.domContentLoadedEventEnd, load: n.loadEventEnd,
      requests: res.length, kb: Math.round(sum(res) / 1024), jsKb: Math.round(sum(js) / 1024), finalUrl: location.pathname };
  });
}

const browser = await chromium.launch();
const out = [];
for (const [pname, prof] of Object.entries(profiles)) {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, serviceWorkers: "block" });
  const login = await ctx.newPage();
  await login.goto(BASE + "/signin");
  await login.getByLabel("Email").fill("perfuser0007@perf.test");
  await login.getByLabel("Password").fill("PerfTest-12345");
  await login.getByRole("button", { name: "Sign in" }).click();
  await login.waitForURL(/dashboard/, { timeout: 30000 });
  await login.close();
  for (const [name, url] of pages) {
    const cold = [], warm = [];
    for (let i = 0; i < 3; i++) {
      // cold: new page with the HTTP cache disabled; warm: same URL again with the cache on
      const p1 = await ctx.newPage(); const c1 = await ctx.newCDPSession(p1);
      await c1.send("Network.enable"); await c1.send("Network.setCacheDisabled", { cacheDisabled: true });
      if (prof) await c1.send("Network.emulateNetworkConditions", prof);
      cold.push(await measure(p1, url)); await p1.close();
    }
    for (let i = 0; i < 3; i++) {
      const p2 = await ctx.newPage(); const c2 = await ctx.newCDPSession(p2);
      await c2.send("Network.enable");
      if (prof) await c2.send("Network.emulateNetworkConditions", prof);
      warm.push(await measure(p2, url)); await p2.close();
    }
    const row = { profile: pname, page: name, url, final: cold[0].finalUrl,
      cold: { ttfb: med(cold.map((r) => r.ttfb)), fcp: med(cold.map((r) => r.fcp)), lcp: med(cold.map((r) => r.lcp)), load: med(cold.map((r) => r.load)), cls: med(cold.map((r) => r.cls)), requests: cold[0].requests, kb: med(cold.map((r) => r.kb)), jsKb: med(cold.map((r) => r.jsKb)) },
      warm: { fcp: med(warm.map((r) => r.fcp)), lcp: med(warm.map((r) => r.lcp)), load: med(warm.map((r) => r.load)), kb: med(warm.map((r) => r.kb)) } };
    out.push(row);
    console.log(`${pname.padEnd(38)} ${name.padEnd(20)} cold: TTFB ${row.cold.ttfb.toFixed(0)} FCP ${row.cold.fcp.toFixed(0)} LCP ${row.cold.lcp.toFixed(0)} load ${row.cold.load.toFixed(0)} ms | ${row.cold.requests} req ${row.cold.kb} KB (JS ${row.cold.jsKb}) CLS ${row.cold.cls.toFixed(3)} | warm LCP ${row.warm.lcp.toFixed(0)} ${row.warm.kb} KB | ${row.final}`);
  }
  await ctx.close();
}
await browser.close();
fs.writeFileSync(process.argv[2] || path.join(here, "../results/browser.json"), JSON.stringify(out, null, 1));
