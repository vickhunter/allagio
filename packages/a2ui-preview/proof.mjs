import assert from "node:assert/strict";
import { mkdir } from "node:fs/promises";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";
import { chromium } from "playwright";

const output = new URL("../../docs/internal/proof/d234/", import.meta.url);
const axe = createRequire(import.meta.url).resolve("axe-core/axe.min.js");
await mkdir(output, { recursive: true });
const browser = await chromium.launch({ executablePath: process.env.CHROME_BIN });

async function check(page, name) {
  await page.evaluate(() => document.fonts.ready);
  const overflow = await page.evaluate(() => {
    const nodes = document.querySelectorAll("html, main, article, section, aside, button, a, h1, h2, h3, p");
    return Array.from(nodes).filter(node => node.scrollWidth > node.clientWidth + 1 && node.clientWidth)
      .map(node => node.tagName + "." + node.className);
  });
  assert.deepEqual(overflow, [], name + " has horizontal overflow");
  const violations = await page.evaluate(async () => {
    const result = await window.axe.run({ runOnly: ["color-contrast"] });
    return result.violations.map(issue => issue.nodes.map(node => node.failureSummary));
  });
  assert.deepEqual(violations, [], name + " has low contrast");
  await page.screenshot({ fullPage: true, path: fileURLToPath(new URL(name + ".png", output)) });
  console.log(name, "passed");
}

try {
  for (const width of [390, 1440]) {
    const page = await browser.newPage({ viewport: { width, height: width === 390 ? 844 : 960 } });
    await page.goto(new URL("index.html", import.meta.url).href);
    await page.addScriptTag({ path: axe });
    for (const mode of ["Light", "Dark"]) {
      await page.getByRole("button", { name: mode }).click();
      await page.mouse.move(0, 0);
      assert.equal(await page.getByText("Sponsored", { exact: true }).count(), 2);
      assert.ok(await page.getByRole("button", { name: "Approve" }).isVisible());
      assert.ok(await page.getByRole("button", { name: "Decline" }).isVisible());
      await check(page, "react-" + mode.toLowerCase() + "-" + width);
    }
    await page.getByRole("link", { name: /WordPress article/ }).click();
    await page.waitForURL("**/wordpress.html");
    await page.addScriptTag({ path: axe });
    const card = page.getByRole("region", { name: "Sponsored placement" });
    assert.ok(await card.getByText("Sponsored", { exact: true }).isVisible());
    assert.equal(await card.getByRole("link").getAttribute("rel"), "sponsored noopener noreferrer");
    assert.ok(await card.evaluate(node => {
      const style = getComputedStyle(node);
      const article = getComputedStyle(node.closest("article"));
      return style.fontFamily === article.fontFamily && style.lineHeight === article.lineHeight &&
        style.color === "rgb(49, 61, 50)" && style.backgroundColor === "rgb(250, 246, 233)";
    }));
    await check(page, "wordpress-" + width);
    await page.close();
  }
} finally {
  await browser.close();
}
