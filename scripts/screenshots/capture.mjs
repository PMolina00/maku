// Logs in to a running demo instance and saves the README screenshots.
// Usage: node capture.mjs <base-url> <output-dir>   (see capture.sh)
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { chromium } = require("playwright");

const [base, out] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, colorScheme: "dark", locale: "en-US" });

const shot = async (name, mask = []) => {
	await page.waitForLoadState("networkidle");
	await page.screenshot({ path: `${out}/${name}.png`, mask, maskColor: "#0b1412" });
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

// Free space, CPU, memory and network readings are those of the machine running the script:
// mask them so the published image says nothing about it.
await page.goto(`${base}/admin`);
const host = ["libre", "cpu", "ram", "red"].flatMap((k) => [
	page.locator(`[data-med="${k}"] [data-lectura]`),
	page.locator(`[data-med="${k}"] [data-seg]`),
]);
await shot("admin", host);

await browser.close();
