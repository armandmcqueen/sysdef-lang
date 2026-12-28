// Screenshot a page and report its console errors. Safe to run many at once.
//   node shot.mjs <page.html[?query]> <out.png> [--w 1440] [--h 900] [--full] [--wait ms]
//                 [--do "<js run in the page before the shot>"]... [--eval "<js whose value is printed>"]
// --do may be given several times; each runs in order with a 400ms pause after it.
// Use --do to click things: --do "document.querySelector('[data-node=\"Codex.Core\"]').click()"
import { createRequire } from "node:module";
// Needs Playwright: run where @playwright/test is installed, or point PLAYWRIGHT_FROM at a package.json that has it.
const require = createRequire(process.env.PLAYWRIGHT_FROM || import.meta.url);
const { chromium } = require("@playwright/test");
const args = process.argv.slice(2);
const [page_, out] = args;
const opt = (k, d) => { const i = args.indexOf(k); return i > 0 ? args[i + 1] : d; };
const all = (k) => args.flatMap((a, i) => (a === k ? [args[i + 1]] : []));
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: +opt("--w", 1440), height: +opt("--h", 900) } });
const problems = [];
page.on("console", (m) => { if (m.type() === "error") problems.push("console.error: " + m.text()); });
page.on("pageerror", (e) => problems.push("exception: " + e.message));
page.on("response", (r) => { if (r.status() >= 400) problems.push(r.status() + " " + r.url()); });
await page.goto(page_.startsWith("http") ? page_ : (process.env.VIEWERS_URL || "http://localhost:4645/") + page_, { waitUntil: "networkidle" });
await page.waitForTimeout(+opt("--wait", 600));
for (const js of all("--do")) { try { await page.evaluate(js); } catch (e) { problems.push("--do failed: " + e.message); } await page.waitForTimeout(400); }
for (const js of all("--eval")) { try { console.log("eval:", JSON.stringify(await page.evaluate(js))); } catch (e) { problems.push("--eval failed: " + e.message); } }
await page.screenshot({ path: out, fullPage: args.includes("--full") });
console.log(problems.length ? "PROBLEMS\n" + problems.join("\n") : "no console errors", "→", out);
await browser.close();
