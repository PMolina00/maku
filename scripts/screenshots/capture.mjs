// Logs in to a running demo instance and saves the README screenshots.
// Usage: node capture.mjs <base-url> <output-dir>   (see capture.sh)
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { chromium } = require("playwright");

const [base, out] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, colorScheme: "dark" });

const shot = async (name) => {
	await page.waitForLoadState("networkidle");
	await page.screenshot({ path: `${out}/${name}.png` });
	console.log(`saved ${name}.png`);
};

await page.goto(`${base}/login`);
await shot("login");
await page.fill('input[name="usuario"]', "demo");
await page.fill('input[name="clave"]', "demo-password-123");
await Promise.all([page.waitForNavigation(), page.press('input[name="clave"]', "Enter")]);

// The first scan runs in the background right after startup: wait until it has found the titles.
for (let i = 0; i < 60; i++) {
	await page.goto(`${base}/`);
	if ((await page.locator('a[href^="/title/"]').count()) >= 4) break;
	await page.waitForTimeout(500);
}
await shot("home");

await page.goto(base + (await page.locator('a[href^="/title/"]').first().getAttribute("href")));
await shot("title");

await page.goto(`${base}/admin`);
await shot("admin");

await browser.close();
