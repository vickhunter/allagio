import { existsSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import AxeBuilder from '@axe-core/playwright'
import { chromium } from 'playwright-core'
import { createServer } from 'vite'

const landing = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const chrome = [
  process.env.CHROME_BIN,
  '/usr/local/bin/google-chrome',
  '/usr/bin/google-chrome',
  '/opt/pw-browsers/chromium',
].find((path) => path && existsSync(path))

export const phone = { width: 390, height: 844 }
export const smallPhone = { width: 320, height: 720 }
export const tablet = { width: 768, height: 1024 }
export const desktop = { width: 1440, height: 900 }
export const everyScreen = [smallPhone, phone, tablet, desktop]

export async function openLanding(t, answers = {}) {
  if (!chrome) throw new Error('chrome is required')
  const server = await createServer({
    root: landing,
    configFile: resolve(landing, 'vite.config.ts'),
    server: { host: '127.0.0.1', port: 0 },
    logLevel: 'error',
  })
  await server.listen()
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--no-sandbox', '--disable-gpu'] })
  t.after(async () => {
    await browser.close()
    await server.close()
  })
  const origin = `http://127.0.0.1:${server.httpServer.address().port}`

  return async function visit(path, viewport, options = {}) {
    const context = await browser.newContext({ viewport, reducedMotion: 'reduce', ...options })
    const page = await context.newPage()
    for (const [pattern, answer] of Object.entries(answers)) {
      await page.route(pattern, (route) => route.fulfill({ json: answer }))
    }
    await page.goto(`${origin}/landing-v9/${path}`, { waitUntil: 'networkidle' })
    return page
  }
}

export const sidewaysScroll = (page) => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)

export async function accessibilityProblems(page) {
  const { violations } = await new AxeBuilder({ page }).analyze()
  return violations.map(({ id, nodes }) => `${id}: ${nodes.map((node) => node.target.join(' ')).join(', ')}`)
}
