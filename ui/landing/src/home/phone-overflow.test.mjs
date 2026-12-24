import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import test from 'node:test'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => path && existsSync(path))
const widths = [360, 390, 414]

test('home does not scroll sideways on a phone', { timeout: 120_000 }, async () => {
  assert.ok(chrome, 'chrome is required')
  const server = await createServer({
    root,
    configFile: resolve(root, 'vite.config.ts'),
    server: { host: '127.0.0.1', port: 0 },
    logLevel: 'error',
  })
  await server.listen()
  const address = server.httpServer?.address()
  assert.ok(address && typeof address === 'object')
  const origin = `http://127.0.0.1:${address.port}`
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--no-sandbox', '--disable-gpu'] })
  try {
    for (const width of widths) {
      const context = await browser.newContext({
        viewport: { width, height: 844 },
        reducedMotion: 'reduce',
        colorScheme: 'light',
        deviceScaleFactor: 1,
      })
      const page = await context.newPage()
      await page.goto(`${origin}/landing-v9/`, { waitUntil: 'networkidle' })
      await page.locator('h1').first().waitFor()
      await page.locator('[role="tablist"]').first().scrollIntoViewIfNeeded()
      const last = page.getByRole('tab', { name: 'Podcast' })
      await last.waitFor()
      const box = await last.boundingBox()
      assert.ok(box, 'podcast tab is visible')
      assert.ok(box.x >= 0 && box.x + box.width <= width + 1, `podcast tab sticks out at ${width}`)
      const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth)
      assert.ok(scrollWidth <= width, `home scrollWidth ${scrollWidth} at ${width}`)
      await context.close()
    }
  } finally {
    await browser.close()
    await server.close()
  }
})
