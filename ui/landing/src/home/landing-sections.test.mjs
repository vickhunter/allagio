import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import test from 'node:test'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const landing = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome', '/home/ubuntu/.local/bin/google-chrome'].find((path) => path && existsSync(path))

test('landing sections stay anchored, labelled, and numerically coherent', { timeout: 90_000 }, async () => {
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
  const base = `http://127.0.0.1:${address.port}/landing-v9/?dealsFixture=1`
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--disable-gpu'] })
  try {
    for (const viewport of [
      { width: 390, height: 844, name: 'mobile' },
      { width: 768, height: 1024, name: 'tablet' },
      { width: 1280, height: 900, name: 'desktop breakpoint' },
      { width: 1440, height: 900, name: 'desktop' },
    ]) {
      const context = await browser.newContext({ viewport, reducedMotion: 'reduce', colorScheme: 'light', deviceScaleFactor: 1 })
      const page = await context.newPage()
      await page.goto(base, { waitUntil: 'networkidle' })
      const menu = page.locator('[aria-controls="site-menu"]')
      if (await menu.isVisible()) await menu.click()
      const github = page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Star Allagio on GitHub' })
      assert.equal(await github.getAttribute('href'), 'https://github.com/vickhunter/allagio')
      assert.equal(await github.getAttribute('target'), '_blank')
      assert.equal(await github.getAttribute('rel'), 'noopener noreferrer')
      const githubBox = await github.boundingBox()
      assert.ok(githubBox && githubBox.height >= 44 && githubBox.x >= 0 && githubBox.x + githubBox.width <= viewport.width, `${viewport.name} GitHub target fits the menu`)
      const menuFits = await page.locator('#site-menu').evaluate((nav) => nav.scrollWidth <= nav.clientWidth)
      assert.ok(menuFits, `${viewport.name} menu does not overflow horizontally`)
      if (!(await menu.isVisible())) {
        const clearance = await page.locator('#site-menu').evaluate((nav) =>
          nav.nextElementSibling.firstElementChild.getBoundingClientRect().left - nav.getBoundingClientRect().right)
        assert.ok(clearance >= 0, `${viewport.name} menu overlaps the header actions by ${-clearance}px`)
      }
      if (await menu.isVisible()) await menu.click()
      await page.getByRole('button', { name: /Connect your agent/ }).click()
      const popover = page.locator('.dropdown__popover').first()
      await popover.waitFor()
      const popoverStyle = await popover.evaluate((node) => {
        const style = getComputedStyle(node)
        return { backgroundColor: style.backgroundColor, boxShadow: style.boxShadow }
      })
      assert.notEqual(popoverStyle.backgroundColor, 'rgba(0, 0, 0, 0)', `${viewport.name} transparent connect menu`)
      assert.notEqual(popoverStyle.boxShadow, 'none', `${viewport.name} connect menu missing elevation`)
      await page.keyboard.press('Escape')
      await popover.waitFor({ state: 'hidden' })

      const clientsBox = await page.locator('#clients-h').boundingBox()
      assert.ok(clientsBox, `${viewport.name} missing clients heading`)
      assert.ok(clientsBox.x >= 15, `${viewport.name} clients heading touches left edge at ${clientsBox.x}`)
      assert.ok(clientsBox.x + clientsBox.width <= viewport.width - 15, `${viewport.name} clients heading touches right edge`)
      assert.equal(await page.locator('[data-border-beam]').count(), 0, `${viewport.name} reduced-motion border beam rendered`)

      await page.getByRole('link', { name: 'See how it works', exact: true }).click()
      await page.waitForTimeout(250)
      const clearance = await page.evaluate(() => {
        const header = document.querySelector('header')?.getBoundingClientRect()
        const heading = document.getElementById('how-h')?.getBoundingClientRect()
        return header && heading ? { headerBottom: header.bottom, headingTop: heading.top } : null
      })
      assert.ok(clearance, `${viewport.name} missing header or how heading`)
      assert.ok(clearance.headingTop >= clearance.headerBottom - 1, `${viewport.name} how heading hidden under header: ${JSON.stringify(clearance)}`)

      const margins = await page.evaluate(() => [...document.querySelectorAll('main section[id]')].map((section) => ({ id: section.id, margin: parseFloat(getComputedStyle(section).scrollMarginTop) })))
      for (const section of margins) assert.ok(section.margin >= 80, `${viewport.name} #${section.id} scroll margin ${section.margin}`)

      await page.locator('#makers').scrollIntoViewIfNeeded()
      const makersText = await page.locator('#makers').innerText()
      assert.match(makersText, /There is no Allagio fee/)
      assert.match(makersText, /maker keeps\s*€21\.60/i)
      assert.match(makersText, /€2\.40\s*earned by the publisher/)
      assert.doesNotMatch(makersText, /€0\.48\s*earned by the publisher/)

      await page.locator('#post-preview').scrollIntoViewIfNeeded()
      assert.equal(await page.getByText('Public posts your agent can check', { exact: true }).count(), 1)
      const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth)
      assert.ok(scrollWidth <= viewport.width, `${viewport.name} horizontal overflow ${scrollWidth}`)
      if (viewport.width === 1280) {
        const language = page.locator('.site-bar select:visible')
        for (const locale of await language.locator('option').evaluateAll((options) => options.map((option) => option.value))) {
          await language.selectOption(locale)
          await page.waitForFunction((lang) => document.documentElement.lang === lang, locale)
          const layout = await page.locator('.site-bar').evaluate(async (bar) => {
            await document.fonts.ready
            const logo = bar.firstElementChild
            const nav = bar.querySelector('#site-menu')
            const actions = bar.lastElementChild
            const logoBox = logo.getBoundingClientRect()
            const navBox = nav.getBoundingClientRect()
            const actionsBox = actions.getBoundingClientRect()
            return {
              logoClearance: navBox.left - logoBox.right,
              actionsClearance: actionsBox.left - navBox.right,
              rightClearance: bar.getBoundingClientRect().right - actionsBox.right,
              logoReceivesClick: logo.contains(document.elementFromPoint(logoBox.right - 2, (logoBox.top + logoBox.bottom) / 2)),
            }
          })
          assert.ok(layout.logoClearance >= 0 && layout.logoReceivesClick, `${locale} menu covers the wordmark: ${JSON.stringify(layout)}`)
          assert.ok(layout.actionsClearance >= 0 && layout.rightClearance >= 0, `${locale} header actions do not fit: ${JSON.stringify(layout)}`)
        }
      }
      await context.close()
    }
  } finally {
    await browser.close()
    await server.close()
  }
})
