import assert from 'node:assert/strict'
import { existsSync } from 'node:fs'
import { createRequire } from 'node:module'
import { dirname, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import AxeBuilder from '@axe-core/playwright'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const require = createRequire(resolve(root, 'package.json'))
const { chromium } = require('playwright-core')
const chrome = ['/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => existsSync(path))
const origin = 'http://127.0.0.1:8080/'
const xUrl = 'https://x.com/VictorMotricala/status/2122427873642332320'
const blogUrl = 'https://www.victormotricala.it/ai/connettori-plugin-claude'
const instagramUrl = 'https://www.instagram.com/p/example'
const blockedUrl = 'http://127.0.0.1/post'

async function shot(page, name) {
  await page.evaluate(() => {
    const header = document.querySelector('header')
    const heading = document.querySelector('#preview-h') || document.querySelector('#post-preview')
    const top = (header?.getBoundingClientRect().height || 0) + 12
    const y = heading.getBoundingClientRect().top + window.scrollY - top
    window.scrollTo(0, Math.max(0, y))
  })
  await page.waitForTimeout(150)
  await page.locator('#post-preview').screenshot({ path: `/opt/cursor/artifacts/${name}.png` })
}

async function paste(page, url) {
  const field = page.getByLabel('Paste a post URL')
  await field.fill(url)
  const [response] = await Promise.all([
    page.waitForResponse((item) => item.url().includes('/api/preview') && item.request().method() === 'POST'),
    page.getByRole('button', { name: 'Preview this post' }).click(),
  ])
  return response
}

test('live preview tabs follow the contract at 390 and 1440', { timeout: 180_000 }, async () => {
  assert.ok(chrome, 'chrome is required')
  const probe = await fetch(origin).catch(() => null)
  assert.ok(probe && probe.ok, 'the local server must be serving the landing')
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--disable-gpu', '--no-sandbox'] })
  try {
    for (const viewport of [
      { width: 390, height: 844, tag: '390' },
      { width: 1440, height: 900, tag: '1440' },
    ]) {
      const context = await browser.newContext({ viewport, reducedMotion: 'reduce' })
      const page = await context.newPage()
      await page.goto(origin, { waitUntil: 'networkidle' })
      const tablist = page.getByRole('tablist', { name: 'Channels' })
      await tablist.getByRole('tab', { name: 'X' }).click()
      const xResponse = await paste(page, xUrl)
      assert.equal(xResponse.status(), 200)
      const xCard = page.locator('[data-pasted-card][data-channel-card="x"]')
      await xCard.waitFor()
      const xText = await xCard.innerText()
      assert.match(xText, /Victor Motricala|stay tuned/i)
      assert.equal(xText.includes('The post text sits here.'), false)
      assert.equal(await page.locator('[data-post-preview]').count(), 1)
      await shot(page, `d160-x-${viewport.tag}`)

      await tablist.getByRole('tab', { name: 'Blog' }).click()
      const blogResponse = await paste(page, blogUrl)
      assert.equal(blogResponse.status(), 200)
      const blogCard = page.locator('[data-pasted-card][data-channel-card="blog"]')
      await blogCard.waitFor()
      assert.match(await blogCard.innerText(), /Connettori/)
      assert.equal(await page.locator('[data-pasted-card][data-channel-card="x"]').count(), 0)
      await shot(page, `d160-blog-${viewport.tag}`)

      await tablist.getByRole('tab', { name: 'Instagram' }).click()
      const igResponse = await paste(page, instagramUrl)
      assert.equal(igResponse.status(), 422)
      const unsupported = page.locator('[data-unsupported]')
      await unsupported.waitFor()
      assert.match(await unsupported.innerText(), /can't be read yet/)
      assert.equal(await page.locator('[data-pasted-card]').count(), 0)
      await shot(page, `d160-instagram-${viewport.tag}`)

      await tablist.getByRole('tab', { name: 'X' }).click()
      const blocked = await paste(page, blockedUrl)
      assert.equal(blocked.status(), 400)
      const issue = page.locator('[data-preview-issue]')
      await issue.waitFor()
      assert.match(await issue.innerText(), /not public/)
      assert.match(await issue.innerText(), /Paste a public post link/)
      assert.equal(await page.locator('[data-pasted-card]').count(), 0)
      await shot(page, `d160-400-${viewport.tag}`)

      const overflow = await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1)
      assert.equal(overflow, true)
      const axe = await new AxeBuilder({ page }).include('#post-preview').analyze()
      const serious = axe.violations.filter((item) => item.impact === 'serious' || item.impact === 'critical')
      assert.deepEqual(serious.map((item) => `${item.id}: ${item.help}`), [])
      await context.close()
    }
  } finally {
    await browser.close()
  }
})
