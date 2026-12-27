import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import test from 'node:test'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => path && existsSync(path))

test('the agent guide keeps its headings clear of the header on every screen', { timeout: 60_000 }, async () => {
  assert.ok(chrome, 'chrome is required to measure the fold')
  const server = await createServer({
    root,
    configFile: resolve(root, 'vite.config.ts'),
    server: { host: '127.0.0.1', port: 0 },
    logLevel: 'error',
  })
  await server.listen()
  const address = server.httpServer?.address()
  assert.ok(address && typeof address === 'object')
  const base = `http://127.0.0.1:${address.port}/landing-v9/`
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--disable-gpu'] })
  try {
    for (const viewport of [
      { width: 320, height: 720 },
      { width: 390, height: 844 },
      { width: 768, height: 1024 },
      { width: 1440, height: 600 },
    ]) {
      const context = await browser.newContext({ viewport, reducedMotion: 'reduce' })
      const page = await context.newPage()
      const headingIsClear = (id) => {
        const heading = document.getElementById(id)
        const { top, left, bottom } = heading.getBoundingClientRect()
        return top >= document.querySelector('header').getBoundingClientRect().bottom
          && bottom < innerHeight
          && heading.contains(document.elementFromPoint(left + 5, top + 5))
      }
      await page.goto(`${base}agents/#tools`)
      await page.waitForFunction(headingIsClear, 'tools-h')
      const contents = page.getByRole('navigation', { name: 'On this page' })
      if (viewport.width < 768) {
        const box = await contents.boundingBox()
        assert.ok(box && box.y + box.height < 0, 'mobile contents should scroll offscreen')
      }
      await contents.getByRole('link', { name: 'Connect a client', exact: true }).click()
      await page.waitForFunction(headingIsClear, 'install-h')
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), `guide overflows at ${viewport.width}px`)
      await context.close()
    }
  } finally {
    await browser.close()
    await server.close()
  }
})
