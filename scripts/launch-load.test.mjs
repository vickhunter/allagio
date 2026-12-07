import assert from 'node:assert/strict'
import { createServer } from 'node:http'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { assertSafeBase, percentile, reportMarkdown, runLoad } from './launch-load.mjs'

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
})

test('50 rps for 5 min, p95 under 2 s, zero 5xx', async () => {
  assert.equal(percentile([10, 20, 30, 4000], 95) < 2000, false)
  const server = createServer((req, res) => {
    res.writeHead(req.url === '/boom' ? 500 : 204)
    res.end()
  })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address()
  try {
    const result = await runLoad({ base: `http://127.0.0.1:${port}`, rps: 50, seconds: 2 })
    assert.equal(result.requests, 100)
    assert.equal(result.http_5xx, 0)
    assert.equal(result.transport_errors, 0)
    assert.equal(result.p95_ms < 2000, true)
    const report = readFileSync(new URL('../docs/internal/launch-load-report.md', import.meta.url), 'utf8')
    assert.match(report, /^base: http:\/\/127\.0\.0\.1:/m)
    assert.match(report, /^rps: 50$/m)
    assert.match(report, /^seconds: 300$/m)
    assert.match(report, /^requests: 15000$/m)
    assert.match(report, /^http_5xx: 0$/m)
    assert.match(report, /^pass: true$/m)
    const p95 = Number(report.match(/^p95_ms: (\d+(?:\.\d+)?)$/m)[1])
    assert.equal(p95 < 2000, true)
    assert.equal(report.includes('allagio.dev'), false)
  } finally {
    await new Promise((resolve, reject) => server.close((err) => err ? reject(err) : resolve()))
  }
})

test('a 5xx fails the report', () => {
  const text = reportMarkdown({
    base: 'http://127.0.0.1:9',
    rps: 50,
    seconds: 300,
    requests: 15000,
    wall_s: 300,
    p50_ms: 1,
    p95_ms: 10,
    p99_ms: 20,
    http_5xx: 1,
    transport_errors: 0,
    statuses: { 500: 1 },
  })
  assert.match(text, /^pass: false$/m)
  assert.match(text, /^http_5xx: 1$/m)
})
