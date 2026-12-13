import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readFileSync } from 'node:fs'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import { dirname, join, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { heroSampleLabel, outcomeHeadline, outcomeSubline, peaceLine, testModeMark, trustHref, tryHref, tryLabel } from './hero-copy.mjs'

const landing = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const repo = resolve(landing, '../..')
const artifacts = process.env.LANDING_TEST_ARTIFACTS || '/opt/cursor/artifacts'
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => path && existsSync(path))

test('outcome hero', { timeout: 90_000 }, async () => {
  assert.ok(chrome, 'chrome is required')
  assert.equal(outcomeHeadline, 'Paste a post. See the sponsor that fits. Nothing goes live without your yes.')
  assert.equal(outcomeSubline, 'Works with Claude Code, Cursor CLI and MCP-compatible agents.')
  assert.equal(testModeMark, 'Test mode · No money moves')
  assert.equal(tryHref, '/try')
  const server = await createServer({
    root: landing,
    configFile: resolve(landing, 'vite.config.ts'),
    server: { host: '127.0.0.1', port: 0 },
    logLevel: 'error',
  })
  await server.listen()
  const address = server.httpServer?.address()
  assert.ok(address && typeof address === 'object')
  const base = `http://127.0.0.1:${address.port}/landing-v9/`
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--disable-gpu'] })
  mkdirSync(artifacts, { recursive: true })
  try {
    for (const viewport of [
      { width: 390, height: 844 },
      { width: 1440, height: 900 },
    ]) {
      const context = await browser.newContext({ viewport, reducedMotion: 'reduce', colorScheme: 'light', deviceScaleFactor: 1 })
      const page = await context.newPage()
      await page.goto(base, { waitUntil: 'networkidle' })
      assert.equal(await page.evaluate(() => window.scrollY), 0)
      const hero = page.locator('#hero')
      assert.equal(await hero.getByRole('heading', { level: 1 }).innerText(), outcomeHeadline)
      const cta = hero.locator('[data-primary-action]')
      assert.equal(await cta.innerText(), tryLabel)
      assert.equal(await cta.getAttribute('href'), '/try')
      assert.equal(new URL(await cta.getAttribute('href'), base).search, '')
      const mode = hero.locator('[data-test-mode]')
      assert.equal(await mode.innerText(), peaceLine)
      const sample = hero.locator('[data-outcome-label]')
      assert.equal(await sample.innerText(), heroSampleLabel)
      const offer = hero.locator('[data-outcome-card] [data-x-offer]')
      assert.match(await offer.innerText(), /Sponsored/)
      assert.equal(await offer.locator('[data-labelled-offer-label]').count(), 0)
      const labelBox = await sample.boundingBox()
      const postBox = await hero.locator('[data-outcome-card] article').boundingBox()
      assert.ok(labelBox && postBox && labelBox.y + labelBox.height <= postBox.y + 1, `${viewport.width} label sits above the post`)
      const trust = hero.locator('[data-hero-trust]')
      const linkStyle = await trust.locator('a').evaluate((el) => {
        const style = getComputedStyle(el)
        return { display: style.display, paddingTop: style.paddingTop, paddingBottom: style.paddingBottom }
      })
      assert.equal(linkStyle.display, 'inline')
      assert.equal(linkStyle.paddingTop, '0px')
      assert.equal(linkStyle.paddingBottom, '0px')
      assert.equal((await hero.innerText()).split('Test mode').length - 1, 1)
      assert.match(await trust.innerText(), /Offers come from public program pages/)
      assert.match(await trust.innerText(), /Every placement is labelled Sponsored/)
      assert.match(await trust.innerText(), /Nothing is published without your approval/)
      assert.equal(await trust.locator('a').getAttribute('href'), trustHref)
      for (const node of [hero.getByRole('heading', { level: 1 }), cta, mode]) {
        const box = await node.boundingBox()
        assert.ok(box, `${viewport.width} missing box`)
        assert.ok(box.y + box.height < viewport.height, `${viewport.width} ${await node.evaluate((el) => el.tagName)} bottom ${box.y + box.height}`)
      }
      const code = await page.evaluate((height) => {
        return [...document.querySelectorAll('pre, code')].filter((node) => {
          const box = node.getBoundingClientRect()
          return box.width > 0 && box.height > 0 && box.top < height && box.bottom > 0
        }).map((node) => node.textContent.slice(0, 80))
      }, viewport.height)
      assert.deepEqual(code, [], `${viewport.width} code above the fold`)
      const heroText = await hero.innerText()
      assert.doesNotMatch(heroText, /curl -fsS|mcpServers|\{[\s\S]*"mcpServers"/)
      assert.doesNotMatch(heroText, /autopilot|runs your business|MCP for contracts|open source|\?ref=/i)
      await page.screenshot({ path: join(artifacts, `d193-home-${viewport.width}-light.png`) })
      await page.screenshot({ path: join(artifacts, `d193-home-${viewport.width}-light-full.png`), fullPage: true })
      await context.close()
    }
  } finally {
    await browser.close()
    await server.close()
  }
})

test('outcome hero readme', { timeout: 60_000 }, async () => {
  assert.ok(chrome, 'chrome is required')
  const markdown = readFileSync(resolve(repo, 'README.md'), 'utf8')
  const light = readFileSync(resolve(repo, 'docs/media/hero-light.png')).toString('base64')
  const dark = readFileSync(resolve(repo, 'docs/media/hero-dark.png')).toString('base64')
  const html = `<!doctype html><html><head><style>
    body{margin:0 auto;max-width:760px;padding:32px 24px;font:16px/1.5 Georgia,serif}
    h1{margin:0 0 12px;font-size:32px;line-height:1.2}
    p{margin:0 0 12px}
    img{max-width:100%;height:auto}
    @media (prefers-color-scheme: dark){ body{background:#0d1117;color:#e6edf3} }
    @media (prefers-color-scheme: light){ body{background:#fff;color:#1f2328} }
  </style></head><body>
    <h1>${outcomeHeadline}</h1>
    <p>${outcomeSubline}</p>
    <p>${peaceLine}</p>
    <picture><source media="(prefers-color-scheme: dark)" srcset="data:image/png;base64,${dark}"><img alt="" src="data:image/png;base64,${light}"></picture>
  </body></html>`
  assert.ok(markdown.startsWith(`# ${outcomeHeadline}\n<p>${outcomeSubline}</p>\n<p>${peaceLine}</p>\n`))
  assert.equal(markdown.split('\n').slice(0, 4).join('\n').split('Test mode').length - 1, 1)
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--disable-gpu'] })
  mkdirSync(artifacts, { recursive: true })
  try {
    for (const scheme of ['light', 'dark']) {
      const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, colorScheme: scheme, deviceScaleFactor: 1 })
      const page = await context.newPage()
      await page.setContent(html, { waitUntil: 'networkidle' })
      assert.equal(await page.getByRole('heading', { level: 1 }).innerText(), outcomeHeadline)
      await page.screenshot({ path: join(artifacts, `d193-readme-hero-${scheme}.png`) })
      await context.close()
    }
  } finally {
    await browser.close()
  }
})
