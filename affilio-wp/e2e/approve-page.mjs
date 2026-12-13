import { chromium } from '@playwright/test'
import { existsSync } from 'node:fs'
import { mkdir, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { createRequire } from 'node:module'

function loadPNG() {
  const anchors = [
    new URL('../../ui/landing/package.json', import.meta.url),
    import.meta.url,
  ]
  for (const anchor of anchors) {
    try {
      return createRequire(anchor)('pngjs').PNG
    } catch {
      /* The pixel count is local proof. CI still runs the approval journey. */
    }
  }
  return null
}

const PNG = loadPNG()

let input = ''
for await (const chunk of process.stdin) input += chunk
const fixture = JSON.parse(input)
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => path && existsSync(path))
const browser = await chromium.launch({
  headless: true,
  executablePath: chrome,
  args: ['--no-sandbox', '--disable-gpu'],
})
const shots = fixture.screenshots

async function shot(page, name) {
  if (!shots) return
  await mkdir(shots, { recursive: true })
  await page.evaluate(() => window.scrollTo(0, 0))
  await page.screenshot({ path: join(shots, name), animations: 'disabled' })
}

async function open(cookie, width, path) {
  const context = await browser.newContext({
    viewport: { width, height: width === 390 ? 844 : 900 },
    reducedMotion: 'reduce',
    colorScheme: 'light',
    deviceScaleFactor: 1,
    hasTouch: width <= 700,
  })
  if (cookie) {
    await context.addCookies([{
      name: cookie.name,
      value: cookie.value,
      url: fixture.base,
      httpOnly: true,
      sameSite: 'Lax',
    }])
  }
  const page = await context.newPage()
  const failures = []
  page.on('pageerror', (error) => failures.push(error.message))
  await page.route('**/*', (route) => {
    if (route.request().url().startsWith(fixture.base)) return route.continue()
    return route.abort()
  })
  const response = await page.goto(fixture.base + path, { waitUntil: 'domcontentloaded', timeout: 15000 })
  if (!response || response.status() >= 400) throw new Error(`document ${response && response.status()} ${path}`)
  return { context, page, failures }
}

async function see(page, locator) {
  try {
    await locator.waitFor({ timeout: 10000 })
  } catch (error) {
    const text = await page.locator('body').innerText().catch(() => '')
    throw new Error(`${error.message}\n${text.slice(0, 600)}`)
  }
}

async function fits(page) {
  const width = page.viewportSize().width
  const scroll = await page.evaluate(() => document.documentElement.scrollWidth)
  if (scroll > width) throw new Error(`scrollWidth ${scroll} at ${width}`)
}

const proof = { polls: [] }

async function poll(dealID) {
  const response = await fetch(fixture.base + '/orp/deals/' + dealID, {
    headers: { Authorization: 'Bearer ' + fixture.bearer },
  })
  const body = await response.json()
  proof.polls.push({ status: response.status, state: body.body && body.body.state, waiting: body.body && body.body.waiting })
  if (proof.polls.length !== 1 && proof.polls.filter((item) => item.state === 'active').length > 1) {
    throw new Error('more than one approving poll')
  }
  return body
}

try {
  for (const width of [390, 1440]) {
    const signedOut = await open(null, width, fixture.approvePath)
    await see(signedOut.page, signedOut.page.getByRole('link', { name: 'Sign in' }))
    const href = await signedOut.page.getByRole('link', { name: 'Sign in' }).getAttribute('href')
    if (!href.includes(encodeURIComponent(fixture.approvePath))) throw new Error('sign-in return ' + href)
    await fits(signedOut.page)
    await shot(signedOut.page, `d205-401-${width}.png`)
    await signedOut.context.close()
  }

  for (const width of [390, 1440]) {
    const forbidden = await open(fixture.wrong, width, fixture.denyPath)
    await see(forbidden.page, forbidden.page.getByRole('heading', { name: /different owner/ }))
    await fits(forbidden.page)
    await forbidden.context.close()

    const expired = await open(fixture.listingOwner, width, fixture.expiredPath)
    await see(expired.page, expired.page.getByRole('heading', { name: /expired/ }))
    await fits(expired.page)
    await expired.context.close()
  }

  const wide = await open(fixture.owner, 1440, fixture.approvePath)
  await see(wide.page, wide.page.getByRole('heading', { name: /wants to accept/ }))
  const focused = await wide.page.evaluate(() => document.activeElement?.hasAttribute('data-approve') === true)
  if (!focused) throw new Error('approve button is not focused')
  const deskActions = await wide.page.locator('[data-approve]').evaluate((el) => {
    const deny = el.parentElement.querySelector('[data-deny]').getBoundingClientRect()
    const box = el.getBoundingClientRect()
    const hint = getComputedStyle(el.parentElement.parentElement.querySelector('.keys')).display
    return { inline: Math.abs(deny.top - box.top) < 2 && deny.left > box.right - 1, hint }
  })
  if (!deskActions.inline || deskActions.hint === 'none') throw new Error('desktop actions ' + JSON.stringify(deskActions))
  await fits(wide.page)
  await shot(wide.page, 'd205-waiting-1440.png')
  await wide.context.close()

  const waiting = await open(fixture.owner, 390, fixture.approvePath)
  await see(waiting.page, waiting.page.getByRole('heading', { name: /wants to accept/ }))
  const phoneActions = await waiting.page.locator('[data-approve]').evaluate((el) => {
    const deny = el.parentElement.querySelector('[data-deny]').getBoundingClientRect()
    const box = el.getBoundingClientRect()
    const hint = getComputedStyle(el.parentElement.parentElement.querySelector('.keys')).display
    return { stacked: deny.top >= box.bottom - 1 && Math.abs(deny.width - box.width) < 2, hint }
  })
  if (!phoneActions.stacked || phoneActions.hint !== 'none') throw new Error('phone actions ' + JSON.stringify(phoneActions))
  await fits(waiting.page)
  await shot(waiting.page, 'd205-waiting-390.png')
  await waiting.page.getByRole('button', { name: 'Approve' }).click()
  await see(waiting.page, waiting.page.getByRole('heading', { name: 'You approved this.' }))
  await shot(waiting.page, 'd205-approved-390.png')
  await waiting.page.setViewportSize({ width: 1440, height: 900 })
  await shot(waiting.page, 'd205-approved-1440.png')
  if (waiting.failures.length) throw new Error(waiting.failures.join('\n'))
  const body = await poll(fixture.approveDeal)
  if (proof.polls.length !== 1 || body.body.state !== 'active' || body.body.waiting) {
    throw new Error('first poll ' + JSON.stringify(proof))
  }
  await waiting.context.close()

  const denied = await open(fixture.owner, 390, fixture.denyPath)
  await see(denied.page, denied.page.getByRole('heading', { name: /wants to accept/ }))
  await denied.page.getByRole('button', { name: 'Deny' }).click()
  await see(denied.page, denied.page.getByRole('heading', { name: 'You denied this.' }))
  await fits(denied.page)
  await shot(denied.page, 'd205-denied-390.png')
  await denied.page.setViewportSize({ width: 1440, height: 900 })
  await shot(denied.page, 'd205-denied-1440.png')
  await denied.context.close()
  const denyPoll = await fetch(fixture.base + '/orp/deals/' + fixture.denyDeal, {
    headers: { Authorization: 'Bearer ' + fixture.denyBearer },
  })
  const denyBody = await denyPoll.json()
  if (denyBody.body.state !== 'declined' || denyBody.body.waiting) throw new Error('deny poll ' + JSON.stringify(denyBody.body))

  for (const width of [390, 1440]) {
    const listed = await open(fixture.listingOwner, width, fixture.listingPath)
    await see(listed.page, listed.page.getByRole('heading', { name: /wants to list this offer/ }))
    await fits(listed.page)
    await shot(listed.page, `d205-listing-${width}.png`)
    await listed.context.close()
  }

  for (const width of [390, 1440]) {
    const missing = await open(fixture.owner, width, '/owner/approve/esc_unknownid')
    await see(missing.page, missing.page.getByRole('heading', { name: /unknown or already decided/ }))
    await fits(missing.page)
    await shot(missing.page, `d205-404-${width}.png`)
    await missing.context.close()
  }

  const home = []
  for (const width of [390, 768, 1440]) {
    const height = width === 768 ? 1024 : width === 390 ? 844 : 900
    const pair = []
    for (const label of ['a', 'b']) {
      const context = await browser.newContext({
        viewport: { width, height },
        reducedMotion: 'reduce',
        colorScheme: 'light',
        deviceScaleFactor: 1,
      })
      const page = await context.newPage()
      await page.route('**/*', (route) => {
        if (route.request().url().startsWith(fixture.base)) return route.continue()
        return route.abort()
      })
      await page.goto(fixture.base + '/', { waitUntil: 'domcontentloaded', timeout: 15000 })
      await page.locator('h1').first().waitFor()
      await page.evaluate(() => document.fonts.ready)
      const buffer = await page.screenshot({ animations: 'disabled', fullPage: false })
      pair.push(buffer)
      if (shots && label === 'a') {
        await mkdir(shots, { recursive: true })
        await writeFile(join(shots, `d205-home-${width}.png`), buffer)
      }
      await context.close()
    }
    home.push({ width, ...count(pair[0], pair[1]) })
  }
  proof.home = home
  if (shots) await writeFile(join(shots, 'd205-proof.json'), JSON.stringify(proof, null, 2))
  console.log(JSON.stringify(proof))
} finally {
  await browser.close()
}

function count(aBuf, bBuf) {
  if (!PNG) return { pixels: null, same: null, skipped: 'pngjs' }
  const a = PNG.sync.read(aBuf)
  const b = PNG.sync.read(bBuf)
  if (a.width !== b.width || a.height !== b.height) return { pixels: -1, same: false }
  let n = 0
  for (let i = 0; i < a.data.length; i += 4) {
    if (a.data[i] !== b.data[i] || a.data[i + 1] !== b.data[i + 1] || a.data[i + 2] !== b.data[i + 2] || a.data[i + 3] !== b.data[i + 3]) n++
  }
  return { pixels: n, total: a.width * a.height, same: n === 0 }
}
