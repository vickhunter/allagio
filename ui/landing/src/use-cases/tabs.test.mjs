import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import { dirname, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

const landing = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const chrome = [process.env.CHROME_BIN, '/home/ubuntu/.local/bin/google-chrome', '/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => path && existsSync(path))

test('use case tabs separate live marketing cases from protocol examples and keep deep links', { timeout: 60_000 }, async () => {
  assert.ok(chrome, 'chrome is required')
  const server = await createServer({
    root: landing,
    configFile: resolve(landing, 'vite.config.ts'),
    server: { host: '127.0.0.1', port: 0 },
    logLevel: 'error',
  })
  await server.listen()
  const address = server.httpServer?.address()
  assert.ok(address && typeof address === 'object')
  const base = `http://127.0.0.1:${address.port}/landing-v9/use-cases/`
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--disable-gpu'] })
  try {
    const page = await browser.newPage({ viewport: { width: 390, height: 844 }, reducedMotion: 'reduce' })
    await page.goto(base, { waitUntil: 'networkidle' })
    const tabs = page.getByRole('tab')
    assert.equal(await tabs.count(), 2)
    await page.getByRole('tab', { name: /Live in test mode/ }).waitFor()
    await page.getByRole('tab', { name: /Protocol horizon/ }).waitFor()
    assert.equal(await page.locator('#affiliate-marketing').count(), 1)
    assert.equal(await page.locator('#ai-procurement').isHidden(), true)
    const boxes = await tabs.evaluateAll((nodes) => nodes.map((node) => {
      const rect = node.getBoundingClientRect()
      return { left: rect.left, right: rect.right }
    }))
    assert.ok(boxes.every((box) => box.left >= 0 && box.right <= 390), JSON.stringify(boxes))
    await page.getByRole('tab', { name: /Live in test mode/ }).focus()
    await page.keyboard.press('ArrowRight')
    await page.getByRole('tab', { name: /Protocol horizon/ }).waitFor({ state: 'visible' })
    assert.equal(await page.getByRole('tab', { name: /Protocol horizon/ }).getAttribute('data-selected'), 'true')
    assert.equal(await page.locator('#ai-procurement').isVisible(), true)
    assert.equal(await page.getByText('Coming soon').count(), 3)
    await page.close()

    const deep = await browser.newPage({ viewport: { width: 1280, height: 800 }, reducedMotion: 'reduce' })
    await deep.goto(`${base}#ai-procurement`, { waitUntil: 'networkidle' })
    await deep.waitForTimeout(100)
    assert.equal(await deep.getByRole('tab', { name: /Protocol horizon/ }).getAttribute('data-selected'), 'true')
    assert.equal(await deep.locator('#ai-procurement').isVisible(), true)
    assert.equal(await deep.locator('#affiliate-marketing').isHidden(), true)

    await deep.getByRole('tab', { name: /Live in test mode/ }).click()
    assert.equal(await deep.evaluate(() => window.location.hash), '')
    await deep.getByRole('link', { name: /Use cases/ }).first().hover()
    const procurementLink = deep.getByRole('link', { name: 'AI procurement' })
    await procurementLink.evaluate((node) => node.setAttribute('href', `${window.location.pathname}${window.location.search}#ai-procurement`))
    await procurementLink.click()
    await deep.waitForTimeout(100)
    assert.equal(await deep.getByRole('tab', { name: /Protocol horizon/ }).getAttribute('data-selected'), 'true')
    assert.equal(await deep.locator('#ai-procurement').isVisible(), true)
    await deep.close()
  } finally {
    await browser.close()
    await server.close()
  }
})
