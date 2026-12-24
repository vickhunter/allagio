import { existsSync } from 'node:fs'
import { mkdir, writeFile } from 'node:fs/promises'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright-core'
import QRCode from 'qrcode'

const share = resolve(dirname(fileURLToPath(import.meta.url)), '../public/share')
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => path && existsSync(path))
if (!chrome) throw new Error('chrome is required')

const codes = {
  padova: 'https://allagio.dev/try?ref=padova',
  amb: 'https://allagio.dev/try?ref=amb',
}

await mkdir(share, { recursive: true })
for (const [name, url] of Object.entries(codes)) {
  const svg = await QRCode.toString(url, {
    type: 'svg',
    errorCorrectionLevel: 'Q',
    margin: 4,
    color: { dark: '#232720', light: '#fbf7f0' },
  })
  await writeFile(resolve(share, `${name}-qr.svg`), svg)
}

const shots = [
  ['padova-square.html', 'padova-square.png', 1],
  ['padova-story.html', 'padova-story.png', 1],
  ['amb-story.html', 'amb-story.png', 1],
  ['amb-a5.html', 'amb-a5.png', 2],
]

const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--disable-gpu', '--no-sandbox'] })
try {
  for (const [html, png, scale] of shots) {
    const page = await browser.newPage({ deviceScaleFactor: scale, viewport: { width: 1200, height: 2100 } })
    await page.goto('file://' + resolve(share, html))
    await page.evaluate(() => document.fonts.ready)
    await page.locator('#card').screenshot({ path: resolve(share, png) })
    await page.close()
  }
  const page = await browser.newPage({ viewport: { width: 800, height: 1200 } })
  await page.goto('file://' + resolve(share, 'amb-a5.html'))
  await page.evaluate(() => document.fonts.ready)
  await page.pdf({
    path: resolve(share, 'amb-a5.pdf'),
    printBackground: true,
    preferCSSPageSize: true,
    margin: { top: '0', right: '0', bottom: '0', left: '0' },
  })
  await page.close()
} finally {
  await browser.close()
}
