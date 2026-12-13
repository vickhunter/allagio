import assert from 'node:assert/strict'
import { copyFileSync, existsSync, mkdirSync, readFileSync, readdirSync, statSync } from 'node:fs'
import { createServer } from 'vite'
import { chromium } from 'playwright-core'
import { dirname, join, relative, resolve } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { laneLine, painLine, tokenNote, tokenSnippet, peaceLine, shortLine, testedClientsLine, tryHref } from './hero-copy.mjs'
import { installs } from '../agents/facts.mjs'

const landing = resolve(dirname(fileURLToPath(import.meta.url)), '../..')
const repo = resolve(landing, '../..')
const artifacts = process.env.LANDING_TEST_ARTIFACTS || '/opt/cursor/artifacts'
const chrome = [process.env.CHROME_BIN, '/usr/local/bin/google-chrome', '/usr/bin/google-chrome'].find((path) => path && existsSync(path))
const readmePath = resolve(repo, 'README.md')
const aboutPath = resolve(repo, 'docs/overview.md')
const ogPath = resolve(landing, 'public/brand/social-preview.png')

const otherClients = /\bGrok\b|\bCodex\b|\bChatGPT\b|\bDevin\b|\bWindsurf\b/
const openSource = /open[\s-]?source/i
const stillBanned = /\bads?\b|fully automatic/i

function walk(dir, accept, out = []) {
  for (const name of readdirSync(dir)) {
    if (name === 'node_modules' || name === 'dist' || name === 'generated') continue
    const path = join(dir, name)
    if (statSync(path).isDirectory()) walk(path, accept, out)
    else if (accept(name, path)) out.push(path)
  }
  return out
}

function contrast(rgb, paper) {
  const channel = (value) => {
    const c = value / 255
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }
  const lum = (color) => 0.2126 * channel(color[0]) + 0.7152 * channel(color[1]) + 0.0722 * channel(color[2])
  const lighter = Math.max(lum(rgb), lum(paper))
  const darker = Math.min(lum(rgb), lum(paper))
  return (lighter + 0.05) / (darker + 0.05)
}

function visibleCopy(text) {
  return text.replace(/\[([^\]]+)\]\([^)]+\)/g, '$1')
}

function strayClients(text) {
  const stripped = text.replaceAll('Claude Code', '').replaceAll('Cursor CLI', '')
  return otherClients.test(stripped) || /\bClaude\b|\bCursor\b/.test(stripped)
}

function githubHtml(markdown) {
  const light = readFileSync(resolve(repo, 'docs/media/hero-light.png')).toString('base64')
  const dark = readFileSync(resolve(repo, 'docs/media/hero-dark.png')).toString('base64')
  const parts = []
  for (const line of markdown.split('\n')) {
    if (line.startsWith('# ')) parts.push(`<h1>${line.slice(2)}</h1>`)
    else if (line.startsWith('<')) parts.push(line
      .replaceAll('docs/media/hero-dark.png', `data:image/png;base64,${dark}`)
      .replaceAll('docs/media/hero-light.png', `data:image/png;base64,${light}`))
    else if (line.trim()) parts.push(`<p>${visibleCopy(line)}</p>`)
    if (line.includes('Any MCP client should work.')) break
  }
  return `<!doctype html><html><head><style>
    body{margin:0 auto;max-width:1012px;padding:24px 16px;font:16px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",Helvetica,Arial,sans-serif}
    h1{margin:0 0 .4em;font-size:2em;font-weight:600;line-height:1.25;letter-spacing:-.02em}
    p{margin:0 0 16px}
    img{max-width:100%;height:auto}
    @media (prefers-color-scheme: dark){
      body{background:#0d1117;color:#e6edf3}
      h1{border-bottom:1px solid #30363d}
    }
    @media (prefers-color-scheme: light){
      body{background:#ffffff;color:#1f2328}
      h1{border-bottom:1px solid #d0d7de}
    }
  </style></head><body>${parts.join('\n')}</body></html>`
}

test('README line 1 is the pain line, GIF within 5 lines, readable at 390 and desktop', { timeout: 60_000 }, async () => {
  assert.ok(chrome, 'chrome is required')
  const markdown = readFileSync(readmePath, 'utf8')
  const lines = markdown.split('\n')
  assert.equal(lines[0], `# ${painLine}`)
  assert.equal(lines[1], `<p>${laneLine}</p>`)
  assert.equal(lines[2], `<p>${peaceLine}</p>`)
  const head = lines.slice(0, 5).join('\n')
  assert.match(head, /docs\/media\/hero-light\.png/)
  assert.match(head, /docs\/media\/hero-dark\.png/)
  assert.match(head, /prefers-color-scheme:\s*dark/)
  assert.equal(head.split('Test mode').length - 1, 1)
  assert.ok(markdown.indexOf(shortLine) > markdown.indexOf('hero-light.png'))
  assert.equal(strayClients(head), false)
  assert.ok(visibleCopy(markdown).includes(testedClientsLine))
  assert.match(markdown, /\]\(docs\/mcp\.md\)/)
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--disable-gpu'] })
  mkdirSync(artifacts, { recursive: true })
  try {
    for (const width of [390, 768, 1440]) {
      for (const scheme of ['light', 'dark']) {
        const context = await browser.newContext({ viewport: { width, height: 900 }, colorScheme: scheme, deviceScaleFactor: 1 })
        const page = await context.newPage()
        await page.setContent(githubHtml(markdown), { waitUntil: 'networkidle' })
        const heading = page.getByRole('heading', { level: 1 })
        assert.equal(await heading.innerText(), painLine)
        const colors = await heading.evaluate((node) => {
          const style = getComputedStyle(node)
          const body = getComputedStyle(document.body)
          const parse = (value) => value.match(/\d+/g).slice(0, 3).map(Number)
          return { ink: parse(style.color), paper: parse(body.backgroundColor) }
        })
        assert.ok(contrast(colors.ink, colors.paper) >= 4.5, `${scheme} ${width} contrast`)
        const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth)
        assert.ok(scrollWidth <= width, `readme scroll ${scrollWidth} at ${width} ${scheme}`)
        const image = page.locator('img')
        await image.evaluate((node) => node.decode())
        assert.ok(await image.evaluate((node) => node.naturalWidth) > 0)
        await page.screenshot({ path: join(artifacts, `d184-readme-${width}-${scheme}.png`), fullPage: true })
        if (width === 1440) {
          await page.getByText(testedClientsLine).screenshot({ path: join(artifacts, `d184-readme-agent-${scheme}.png`) })
        }
        await context.close()
      }
    }
  } finally {
    await browser.close()
  }
})

test('landing uses the same pain line', { timeout: 90_000 }, async () => {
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
  const base = `http://127.0.0.1:${address.port}/landing-v9/`
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--disable-gpu'] })
  mkdirSync(artifacts, { recursive: true })
  try {
    for (const width of [390, 768, 1440]) {
      const context = await browser.newContext({
        viewport: { width, height: width === 390 ? 844 : width === 768 ? 1024 : 900 },
        reducedMotion: 'reduce',
        deviceScaleFactor: 1,
      })
      await context.grantPermissions(['clipboard-read', 'clipboard-write'])
      const page = await context.newPage()
      await page.goto(base, { waitUntil: 'networkidle' })
      const hero = page.locator('#hero')
      assert.equal(await hero.getByRole('heading', { level: 1 }).innerText(), painLine)
      assert.match(await hero.innerText(), new RegExp(laneLine.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')))
      assert.match(await hero.innerText(), /Nothing is published without your approval/)
      assert.equal(await hero.getByRole('link', { name: 'Try it on your own post', exact: true }).getAttribute('href'), tryHref)
      assert.equal(await hero.locator('[data-primary-action]').getAttribute('href'), '/try')
      assert.equal(await hero.getByRole('link', { name: 'For makers', exact: true }).count(), 0)
      assert.equal(await hero.getByRole('link', { name: 'For publishers', exact: true }).count(), 0)
      assert.match(await hero.innerText(), /Works with Claude Code, Cursor CLI and MCP-compatible agents\./)
      assert.equal((await hero.innerText()).split('Test mode').length - 1, 1)
      assert.equal(await page.locator('#clients').innerText(), expectClients(await page.locator('#clients').innerText()))
      assert.match(await page.locator('#clients').innerText(), new RegExp(testedClientsLine.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')))
      const localOrigin = new URL(base).origin
      const localTokenSnippet = tokenSnippet.replaceAll('https://allagio.dev', localOrigin)
      const claude = installs.find((install) => install.id === 'claude')
      assert.ok(claude)
      const localInstallSnippet = claude.snippet.replaceAll('https://allagio.dev', localOrigin)
      assert.equal(await hero.locator('pre').count(), 0)
      assert.doesNotMatch(await hero.innerText(), /curl -fsS|mcpServers/)
      assert.equal(await hero.getByRole('link', { name: 'Inspect the commands', exact: true }).count(), 0)
      await page.screenshot({ path: join(artifacts, `d184-hero-${width}.png`) })
      const connect = page.locator('[data-connection-card]').getByRole('button', { name: /Connect your agent/ })
      const connectBox = await connect.boundingBox()
      const viewportHeight = width === 390 ? 844 : width === 768 ? 1024 : 900
      assert.ok(connectBox && connectBox.y >= viewportHeight, `${width} connect stays below the fold`)
      await connect.focus()
      assert.equal(await connect.evaluate((node) => node === document.activeElement), true)
      await page.keyboard.press('Enter')
      const claudeItem = page.getByRole('menuitem', { name: /Claude Code/ })
      await claudeItem.waitFor()
      await claudeItem.click()
      await page.getByRole('status').filter({ hasText: 'Copied Claude Code setup' }).waitFor()
      const expectedSetup = `Allagio MCP setup for ${claude.label}

1. Run this in your terminal to create a 24-hour agent token:
${localTokenSnippet}

2. Add the server to ${claude.label} with this step:
${localInstallSnippet}

${tokenNote}`
      await page.waitForFunction((expected) => navigator.clipboard.readText().then((text) => text === expected), expectedSetup)
      const scrollWidth = await page.evaluate(() => document.documentElement.scrollWidth)
      assert.ok(scrollWidth <= width, `home scroll ${scrollWidth} at ${width}`)
      await context.close()
    }
  } finally {
    await browser.close()
    await server.close()
  }
})

function expectClients(text) {
  assert.equal(strayClients(text), false)
  return text
}

test('open source only where true, copy lint green', () => {
  const allowedLine = (path, line) => {
    const rel = relative(repo, path)
    if (rel === 'README.md' || rel === 'docs/overview.md') return true
    return rel.startsWith('ui/landing/src/i18n/') && /licenseLine:\s*['"]Open source\./.test(line)
  }
  const files = [
    readmePath,
    aboutPath,
    ...walk(resolve(landing, 'src'), (name) => /\.(mjs|ts|tsx)$/.test(name) && !name.endsWith('.test.mjs')),
    ...walk(landing, (name, path) => name.endsWith('.html') && !path.includes('/node_modules/')),
  ]
  const hits = []
  for (const path of files) {
    const text = readFileSync(path, 'utf8')
    const lines = text.split('\n')
    lines.forEach((line, index) => {
      if (!openSource.test(line)) return
      openSource.lastIndex = 0
      if (!allowedLine(path, line)) hits.push(`${relative(repo, path)}:${index + 1}`)
    })
  }
  assert.deepEqual(hits, [])
  assert.match(readFileSync(readmePath, 'utf8'), openSource)
  const about = readFileSync(aboutPath, 'utf8')
  assert.match(about, /## About\n\nAllagio is open source\./)
  const footer = readFileSync(resolve(landing, 'src/i18n/en.ts'), 'utf8')
  assert.match(footer, /licenseLine:\s*'Open source\.'/)
  for (const path of [readmePath, resolve(landing, 'src/home/hero-copy.mjs'), resolve(landing, 'index.html')]) {
    assert.equal(stillBanned.test(readFileSync(path, 'utf8')), false, path)
  }
  const lint = readFileSync(resolve(landing, 'src/lib/public-copy.test.mjs'), 'utf8')
  assert.match(lint, /fully automatic/)
  assert.match(lint, /\\bads\?\\b/)
  const placeholder = readFileSync(resolve(landing, 'src/home/landing-copy-lint.test.mjs'), 'utf8')
  assert.match(placeholder, /illustrative/)
})

test('front door names only the paste-tested clients', () => {
  const skip = new Set([
    'src/agents/facts.mjs',
    'src/components/join-prompt.mjs',
    'src/home/default-feed.mjs',
  ])
  const files = [
    readmePath,
    resolve(landing, 'index.html'),
    resolve(landing, 'scripts/stamp-hosted.mjs'),
    resolve(repo, 'affilio-wp/admin/build/landing-v9/home.md'),
    ...walk(resolve(landing, 'src'), (name, path) => {
      if (!/\.(mjs|ts|tsx)$/.test(name) || name.endsWith('.test.mjs')) return false
      const rel = relative(resolve(landing, 'src'), path)
      return !skip.has(`src/${rel}`)
    }),
  ]
  const frontDoor = new Set([
    relative(repo, readmePath),
    'ui/landing/src/home/hero-copy.mjs',
    'ui/landing/src/components/hero-2.tsx',
    'ui/landing/src/components/client-strip.tsx',
    'ui/landing/scripts/stamp-hosted.mjs',
    'affilio-wp/admin/build/landing-v9/home.md',
  ])
  const hits = []
  for (const path of files) {
    const rel = relative(repo, path)
    const text = visibleCopy(readFileSync(path, 'utf8'))
    const stripped = text.replaceAll('Claude Code', '').replaceAll('Cursor CLI', '')
    const banned = frontDoor.has(rel) ? strayClients(text) : /\bGrok Build\b|\bCodex\b|\bCursor\b/.test(stripped)
    if (banned) hits.push(rel)
  }
  assert.deepEqual(hits, [])
  assert.ok(readFileSync(resolve(landing, 'src/home/hero-copy.mjs'), 'utf8').includes(testedClientsLine))
  assert.match(readFileSync(resolve(landing, 'src/i18n/en.ts'), 'utf8'), /heading: testedClientsLine/)
  assert.ok(visibleCopy(readFileSync(readmePath, 'utf8')).includes(testedClientsLine))
  assert.ok(readFileSync(resolve(repo, 'affilio-wp/admin/build/landing-v9/home.md'), 'utf8').includes(testedClientsLine))
})

test('og image 1280x640', async () => {
  assert.ok(chrome, 'chrome is required')
  const png = readFileSync(ogPath)
  assert.equal(png.subarray(0, 8).toString('hex'), '89504e470d0a1a0a')
  assert.equal(png.readUInt32BE(16), 1280)
  assert.equal(png.readUInt32BE(20), 640)
  const docsCopy = readFileSync(resolve(repo, 'docs/media/social-preview.png'))
  assert.equal(docsCopy.readUInt32BE(16), 1280)
  assert.equal(docsCopy.readUInt32BE(20), 640)
  const html = readFileSync(resolve(landing, 'index.html'), 'utf8')
  assert.match(html, /property="og:image"[^>]+social-preview\.png/)
  assert.match(html, /name="twitter:image"[^>]+social-preview\.png/)
  const browser = await chromium.launch({ headless: true, executablePath: chrome, args: ['--disable-gpu'] })
  try {
    const page = await browser.newPage()
    const href = `data:image/png;base64,${png.toString('base64')}`
    await page.setContent(`<img id="og" alt="" src="${href}">`)
    const size = await page.locator('#og').evaluate((node) => ({ width: node.naturalWidth, height: node.naturalHeight }))
    assert.ok(size.width > 0)
    assert.equal(size.width, 1280)
    assert.equal(size.height, 640)
  } finally {
    await browser.close()
  }
  mkdirSync(artifacts, { recursive: true })
  copyFileSync(ogPath, join(artifacts, 'd184-og.png'))
})
