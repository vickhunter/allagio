import assert from 'node:assert/strict'
import { existsSync, mkdirSync } from 'node:fs'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import { dirname, join, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { compatibilityLine, heroH1, heroPrimaryLabel, heroSupport, peaceLine, tryHref, tryLabel } from './hero-copy.mjs'

const landing = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const artifacts = process.env.LANDING_TEST_ARTIFACTS || '/opt/cursor/artifacts'
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome', '/home/ubuntu/.local/bin/google-chrome'].find((path) => path && existsSync(path))

test('agent-connect hero stays clear and usable on mobile, tablet, and desktop', { timeout: 90_000 }, async () => {
  assert.ok(chrome, 'chrome is required')
  assert.equal(heroH1, 'Find a sponsor for your WordPress tutorial.')
  assert.equal(heroSupport, 'Connect the agent you already use. It finds a relevant SaaS sponsor for an existing WordPress tutorial, negotiates the commission, and prepares a disclosed placement you approve before it goes live.')
  assert.equal(peaceLine, 'Nothing publishes without your approval · Test mode · No money moves')
  assert.equal(compatibilityLine, 'Works with Claude Code, Cursor CLI, and MCP-compatible agents.')
  assert.equal(heroPrimaryLabel, 'Connect your agent')
  assert.equal(tryHref, '/try')
  assert.equal(tryLabel, 'Try a tutorial — no signup')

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
      { width: 390, height: 844, name: 'mobile' },
      { width: 768, height: 1024, name: 'tablet' },
      { width: 1440, height: 900, name: 'desktop' },
    ]) {
      const context = await browser.newContext({ viewport, reducedMotion: 'reduce', colorScheme: 'light', deviceScaleFactor: 1 })
      await context.grantPermissions(['clipboard-read', 'clipboard-write'])
      const page = await context.newPage()
      await page.goto(base, { waitUntil: 'networkidle' })
      assert.equal(await page.evaluate(() => window.scrollY), 0)
      const hero = page.locator('#hero')
      assert.equal(await hero.getByRole('heading', { level: 1 }).innerText(), heroH1)
      assert.match(await hero.innerText(), new RegExp(heroSupport.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')))
      assert.match(await hero.innerText(), /Nothing publishes without your approval/)
      assert.match(await hero.innerText(), new RegExp(compatibilityLine.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')))

      const connect = hero.getByRole('button', { name: /Connect your agent/ })
      assert.equal(await connect.count(), 1)
      assert.equal(await connect.locator('img').count(), 3)
      const connectBox = await connect.boundingBox()
      assert.ok(connectBox, `${viewport.name} connect box`)
      assert.ok(connectBox.y + connectBox.height < viewport.height, `${viewport.name} connect is above the fold`)
      assert.ok(connectBox.height >= 48, `${viewport.name} connect target height ${connectBox.height}`)
      if (viewport.width < 640) assert.ok(connectBox.width >= viewport.width - 40, `${viewport.name} connect is close to full width`)

      const tryLink = hero.getByRole('link', { name: tryLabel, exact: true })
      assert.equal(await tryLink.getAttribute('href'), tryHref)
      assert.equal(await hero.locator('[data-primary-action]').getAttribute('href'), tryHref)
      const tryBox = await tryLink.boundingBox()
      assert.ok(tryBox && tryBox.y + tryBox.height < viewport.height, `${viewport.name} try action is above the fold`)
      assert.ok(tryBox.height >= 48, `${viewport.name} try target height`)

      const headingBox = await hero.getByRole('heading', { level: 1 }).boundingBox()
      assert.ok(headingBox && headingBox.y + headingBox.height < tryBox.y, `${viewport.name} heading sits before the primary action`)
      assert.ok(headingBox.y + headingBox.height < viewport.height, `${viewport.name} heading is visible`)

      const visibleCode = await page.evaluate((height) => [...document.querySelectorAll('pre, code')]
        .filter((node) => {
          const box = node.getBoundingClientRect()
          return box.width > 0 && box.height > 0 && box.top < height && box.bottom > 0
        })
        .map((node) => node.textContent.slice(0, 80)), viewport.height)
      assert.deepEqual(visibleCode, [], `${viewport.name} code above the fold`)
      assert.equal(await hero.locator('pre').count(), 0)
      assert.doesNotMatch(await hero.innerText(), /curl -fsS|mcpServers/)

      const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth)
      assert.ok(scrollWidth <= viewport.width, `${viewport.name} horizontal overflow ${scrollWidth}`)
      await page.screenshot({ path: join(artifacts, `agent-connect-hero-${viewport.name}.png`) })
      await context.close()
    }
  } finally {
    await browser.close()
    await server.close()
  }
})
