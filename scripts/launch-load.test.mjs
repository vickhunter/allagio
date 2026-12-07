import assert from 'node:assert/strict'
import { createServer } from 'node:http'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import {
  assertFixtureOrigin,
  assertSafeBase,
  assignment,
  documentationAddresses,
  endpointPass,
  percentile,
  reportMarkdown,
  runLimiter,
  runLoad,
} from './launch-load.mjs'

test('the load script refuses production', () => {
  for (const base of [
    'https://allagio.dev',
    'https://www.allagio.dev/api/preview',
    'https://affilio-production.up.railway.app',
    'https://allagio.onrender.com',
  ]) {
    assert.throws(() => assertSafeBase(base, true), /never calls production/)
  }
  assert.throws(() => assertSafeBase('http://example.com', false), /loopback/)
  assert.equal(assertSafeBase('http://127.0.0.1:18082').hostname, '127.0.0.1')
  assert.throws(() => assertFixtureOrigin('http://example.com/launch-load'), /loopback/)
  assert.throws(() => assertFixtureOrigin('https://127.0.0.1:18083'), /http only/)
  assert.throws(() => assertFixtureOrigin('http://127.0.0.1'), /explicit port/)
  assert.equal(assertFixtureOrigin('http://127.0.0.1:18083').origin, 'http://127.0.0.1:18083')
})

test('documentation addresses stay under the production caps', () => {
  const addresses = documentationAddresses()
  assert.equal(addresses.length, 512)
  const total = 50 * 300
  const gap = 1000 / 50
  const byAddress = new Map()
  for (let i = 0; i < total; i++) {
    const slot = assignment(i, addresses)
    if (!byAddress.has(slot.address)) byAddress.set(slot.address, [])
    byAddress.get(slot.address).push({ at: i * gap, path: slot.path })
  }
  for (const events of byAddress.values()) {
    const writes = events.filter((event) => event.path !== '/api/preview')
    assert.ok(writes.length <= 30, `daily cap ${writes.length}`)
    let writesInMinute = 0
    let left = 0
    for (let right = 0; right < writes.length; right++) {
      while (writes[right].at - writes[left].at >= 60000) left += 1
      writesInMinute = Math.max(writesInMinute, right - left + 1)
    }
    assert.ok(writesInMinute <= 8, `minute cap ${writesInMinute}`)
    const previews = events.filter((event) => event.path === '/api/preview')
    let previewsInMinute = 0
    left = 0
    for (let right = 0; right < previews.length; right++) {
      while (previews[right].at - previews[left].at >= 60000) left += 1
      previewsInMinute = Math.max(previewsInMinute, right - left + 1)
    }
    assert.ok(previewsInMinute <= 10, `preview cap ${previewsInMinute}`)
  }
})

test('50 rps for 5 min, p95 under 2 s, zero 5xx', async () => {
  assert.equal(percentile([10, 20, 30, 4000], 95) < 2000, false)
  const seen = []
  const server = createServer((req, res) => {
    const chunks = []
    req.on('data', (chunk) => chunks.push(chunk))
    req.on('end', () => {
      seen.push({ url: req.url, forwarded: req.headers['x-forwarded-for'], body: Buffer.concat(chunks).toString() })
      const status = req.url === '/api/preview' ? 200 : 201
      res.writeHead(status, { 'content-type': 'application/json' })
      res.end('{}')
    })
  })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address()
  const fixture = 'http://127.0.0.1:18083'
  try {
    const work = await runLoad({ base: `http://127.0.0.1:${port}`, rps: 50, seconds: 2, fixtureOrigin: fixture })
    assert.equal(work.requests, 100)
    assert.equal(work.http_5xx, 0)
    assert.equal(work.transport_errors, 0)
    assert.equal(work.endpoints.every(endpointPass), true)
    const previews = seen.filter((row) => row.url === '/api/preview')
    const urls = previews.map((row) => JSON.parse(row.body).url)
    assert.equal(new Set(urls).size, urls.length)
    assert.ok(urls.every((url) => url.startsWith(fixture + '/p/')))
    assert.ok(new Set(seen.map((row) => row.forwarded)).size > 1)
    const limiter = await runLimiter({
      base: `http://127.0.0.1:${port}`,
      rps: 10,
      seconds: 1,
      fixtureOrigin: fixture,
      fetchImpl: async () => new Response('{}', { status: 429, headers: { 'retry-after': '60' } }),
    })
    const text = reportMarkdown({ work, limiter })
    assert.match(text, /^pass: true$/m)
    assert.match(text, /^limiter_proved: true$/m)
    const missing = await runLimiter({
      base: `http://127.0.0.1:${port}`,
      rps: 10,
      seconds: 1,
      fixtureOrigin: fixture,
      fetchImpl: async () => new Response('{}', { status: 429 }),
    })
    assert.equal(reportMarkdown({ work, limiter: missing }).includes('limiter_proved: true'), false)
    assert.equal(text.includes('allagio.dev'), false)
    assert.equal(text.includes('example.com'), false)
  } finally {
    await new Promise((resolve, reject) => server.close((err) => err ? reject(err) : resolve()))
  }
})

test('a 5xx fails the report', () => {
  const endpoint = {
    path: '/api/preview',
    requests: 1,
    statuses: { 500: 1 },
    p50_ms: 1,
    p95_ms: 10,
    p99_ms: 20,
    http_5xx: 1,
    transport_errors: 0,
    retry_after_60: 0,
  }
  const text = reportMarkdown({
    work: {
      base: 'http://127.0.0.1:9',
      fixture: 'http://127.0.0.1:18083',
      rps: 1,
      seconds: 1,
      requests: 1,
      wall_s: 1,
      http_5xx: 1,
      transport_errors: 0,
      endpoints: [endpoint],
    },
    limiter: {
      requests: 0,
      http_5xx: 0,
      endpoints: [],
    },
  })
  assert.match(text, /^pass: false$/m)
  assert.match(text, /^http_5xx: 1$/m)
})

test('the committed report is the real-work run', () => {
  const report = readFileSync(new URL('../docs/internal/launch-load-report.md', import.meta.url), 'utf8')
  const real = report.split('## Limiter')[0]
  const limiter = report.split('## Limiter')[1]
  assert.match(real, /^base: http:\/\/127\.0\.0\.1:/m)
  assert.match(real, /^fixture: http:\/\/127\.0\.0\.1:/m)
  assert.match(real, /^rps: 50$/m)
  assert.match(real, /^seconds: 300$/m)
  assert.match(real, /^requests: 15000$/m)
  assert.match(real, /^http_5xx: 0$/m)
  assert.match(real, /^pass: true$/m)
  assert.match(limiter, /^limiter_proved: true$/m)
  assert.match(limiter, /429:/)
  assert.match(limiter, /retry_after_60: [1-9]/)
  assert.equal(report.includes('allagio.dev'), false)
  assert.equal(report.includes('example.com'), false)
  for (const path of ['/api/preview', '/v1/agent-tokens', '/orp/join']) {
    const block = real.split(`### ${path}`)[1].split('### ')[0]
    const requests = Number(block.match(/requests: (\d+)/)[1])
    const p95 = Number(block.match(/p95_ms: (\d+(?:\.\d+)?)/)[1])
    const fivexx = Number(block.match(/http_5xx: (\d+)/)[1])
    assert.ok(requests > 0, path)
    assert.equal(p95 < 2000, true, `${path} p95 ${p95}`)
    assert.equal(fivexx, 0, path)
    assert.equal(block.includes('429'), false, path)
  }
  assert.match(real.split('### /api/preview')[1], /statuses: 200:/)
})
