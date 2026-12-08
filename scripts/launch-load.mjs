#!/usr/bin/env node
// Load the local API. Never call production.
//
// Each request uses its own documentation address, so the production caps
// stay on and the handler runs the allow path. Those addresses count only
// when the API listens on loopback and GIN_MODE is not release.
//
// PL:
//   node scripts/launch-load.mjs --base http://127.0.0.1:18082 --rps 50 --seconds 300 --out docs/internal/launch-load-report.md
//
// The API must be started with ALLAGIO_LOAD_MODE=1 and
// ALLAGIO_LOAD_FIXTURE_ORIGIN set to this script's fixture, which defaults
// to http://127.0.0.1:18083. The script serves that page itself.
//
// Real-work pass: p95 under 2s, zero HTTP 5xx, and every response is the
// handler's success status. A separate one-address burst proves 429 and
// Retry-After. That burst is not the capacity number.

import { createServer } from 'node:http'
import { writeFileSync } from 'node:fs'

const deniedSuffixes = ['allagio.dev', 'railway.app', 'onrender.com', 'neon.tech']
const workPaths = ['/api/preview', '/v1/agent-tokens', '/orp/join']
const limiterAddress = '192.0.2.50'

export function assertSafeBase(base, allowStaging = false) {
  let url
  try {
    url = new URL(base)
  } catch {
    throw new Error(`refusing ${base}: not a URL`)
  }
  if (url.protocol !== 'http:' && url.protocol !== 'https:') {
    throw new Error(`refusing ${base}: only http or https`)
  }
  const host = url.hostname.toLowerCase().replace(/^\[|\]$/g, '')
  for (const suffix of deniedSuffixes) {
    if (host === suffix || host.endsWith('.' + suffix)) {
      throw new Error(`refusing ${host}: this script never calls production`)
    }
  }
  const loopback = host === 'localhost' || host === '127.0.0.1' || host === '::1'
  if (!loopback && !(allowStaging && host.includes('staging'))) {
    throw new Error(`refusing ${host}: pass a loopback URL, or a staging host with --allow-staging`)
  }
  return url
}

export function assertFixtureOrigin(raw) {
  const url = new URL(raw)
  if (url.protocol !== 'http:') throw new Error(`refusing fixture ${raw}: http only`)
  const host = url.hostname.toLowerCase().replace(/^\[|\]$/g, '')
  if (host !== '127.0.0.1' && host !== '::1') throw new Error(`refusing fixture ${host}: loopback only`)
  if (!url.port) throw new Error(`refusing fixture ${raw}: an explicit port is required`)
  if (url.pathname !== '/' || url.search || url.username) throw new Error(`refusing fixture ${raw}: origin only`)
  return url
}

export function documentationAddresses() {
  const out = []
  for (const prefix of ['198.51.100', '203.0.113']) {
    for (let i = 0; i < 256; i++) out.push(`${prefix}.${i}`)
  }
  return out
}

export function assignment(i, addresses = documentationAddresses()) {
  return {
    path: workPaths[i % workPaths.length],
    address: addresses[i % addresses.length],
  }
}

export function percentile(samples, p) {
  if (samples.length === 0) return 0
  const sorted = [...samples].sort((a, b) => a - b)
  const index = Math.min(sorted.length - 1, Math.max(0, Math.ceil((p / 100) * sorted.length) - 1))
  return sorted[index]
}

const fixtureHTML = `<!DOCTYPE html>
<html><head><title>Launch load fixture</title></head>
<body><article><p>A local page for the launch load run. It has enough text to parse.</p></article></body></html>`

export function startFixture(origin) {
  const url = assertFixtureOrigin(origin)
  const server = createServer((req, res) => {
    res.writeHead(200, { 'content-type': 'text/html; charset=utf-8', 'cache-control': 'no-store' })
    res.end(fixtureHTML)
  })
  return new Promise((resolve, reject) => {
    server.once('error', reject)
    server.listen(Number(url.port), url.hostname, () => {
      resolve({
        origin: url.origin,
        close: () => new Promise((done, fail) => server.close((err) => err ? fail(err) : done())),
      })
    })
  })
}

function emptyEndpoint(path) {
  return { path, samples: [], statuses: new Map(), http_5xx: 0, transport_errors: 0, retry_after_60: 0 }
}

function finishEndpoint(endpoint) {
  const statuses = Object.fromEntries([...endpoint.statuses.entries()].sort((a, b) => Number(a[0]) - Number(b[0])))
  return {
    path: endpoint.path,
    requests: endpoint.samples.length,
    statuses,
    p50_ms: Number(percentile(endpoint.samples, 50).toFixed(1)),
    p95_ms: Number(percentile(endpoint.samples, 95).toFixed(1)),
    p99_ms: Number(percentile(endpoint.samples, 99).toFixed(1)),
    http_5xx: endpoint.http_5xx,
    transport_errors: endpoint.transport_errors,
    retry_after_60: endpoint.retry_after_60,
  }
}

function successStatus(path) {
  return path === '/api/preview' ? 200 : 201
}

export function endpointPass(endpoint) {
  const want = String(successStatus(endpoint.path))
  const codes = Object.keys(endpoint.statuses)
  return endpoint.requests > 0 &&
    endpoint.p95_ms < 2000 &&
    endpoint.http_5xx === 0 &&
    endpoint.transport_errors === 0 &&
    codes.length === 1 &&
    codes[0] === want &&
    endpoint.statuses[want] === endpoint.requests
}

async function pump({ origin, rps, seconds, fetchImpl, fixtureOrigin, addressFor }) {
  const total = rps * seconds
  const gap = 1000 / rps
  const byPath = new Map(workPaths.map((path) => [path, emptyEndpoint(path)]))
  const inflight = new Set()
  const startedAt = performance.now()
  let next = startedAt

  function track(promise) {
    inflight.add(promise)
    promise.finally(() => inflight.delete(promise))
  }

  async function one(i) {
    const path = workPaths[i % workPaths.length]
    const address = addressFor(i)
    const endpoint = byPath.get(path)
    const started = performance.now()
    let status = 0
    let retryAfter = ''
    try {
      const body = path === '/api/preview'
        ? JSON.stringify({ url: `${fixtureOrigin}/p/${i}` })
        : '{}'
      const response = await fetchImpl(origin + path, {
        method: 'POST',
        headers: {
          'content-type': 'application/json',
          'user-agent': 'AllagioLoad/0.1 (+http://127.0.0.1)',
          'x-forwarded-for': address,
        },
        body,
      })
      status = response.status
      retryAfter = response.headers.get('retry-after') || ''
      await response.arrayBuffer()
    } catch {
      endpoint.transport_errors += 1
      status = 0
    }
    endpoint.samples.push(performance.now() - started)
    endpoint.statuses.set(status, (endpoint.statuses.get(status) || 0) + 1)
    if (status >= 500) endpoint.http_5xx += 1
    if (status === 429 && retryAfter === '60') endpoint.retry_after_60 += 1
  }

  for (let i = 0; i < total; i++) {
    const wait = next - performance.now()
    if (wait > 0) await new Promise((resolve) => setTimeout(resolve, wait))
    next += gap
    track(one(i))
    if (inflight.size > 500) await Promise.race(inflight)
  }
  await Promise.all(inflight)
  const endpoints = workPaths.map((path) => finishEndpoint(byPath.get(path)))
  const requests = endpoints.reduce((sum, endpoint) => sum + endpoint.requests, 0)
  const http5xx = endpoints.reduce((sum, endpoint) => sum + endpoint.http_5xx, 0)
  const transport = endpoints.reduce((sum, endpoint) => sum + endpoint.transport_errors, 0)
  return {
    base: origin,
    fixture: fixtureOrigin,
    rps,
    seconds,
    requests,
    wall_s: Number(((performance.now() - startedAt) / 1000).toFixed(3)),
    http_5xx: http5xx,
    transport_errors: transport,
    endpoints,
  }
}

export async function runLoad({ base, rps = 50, seconds = 300, fetchImpl = globalThis.fetch, allowStaging = false, fixtureOrigin, addresses = documentationAddresses() }) {
  const origin = assertSafeBase(base, allowStaging).origin
  const fixture = assertFixtureOrigin(fixtureOrigin).origin
  if (addresses.length < 512) throw new Error('the real-work pool needs 512 documentation addresses')
  return pump({
    origin,
    rps,
    seconds,
    fetchImpl,
    fixtureOrigin: fixture,
    addressFor: (i) => addresses[i % addresses.length],
  })
}

export async function runLimiter({ base, rps = 50, seconds = 1, fetchImpl = globalThis.fetch, allowStaging = false, fixtureOrigin, address = limiterAddress }) {
  const origin = assertSafeBase(base, allowStaging).origin
  const fixture = assertFixtureOrigin(fixtureOrigin).origin
  return pump({
    origin,
    rps,
    seconds,
    fetchImpl,
    fixtureOrigin: fixture,
    addressFor: () => address,
  })
}

export function workPass(work) {
  return work.requests === work.rps * work.seconds &&
    work.http_5xx === 0 &&
    work.transport_errors === 0 &&
    work.endpoints.every(endpointPass)
}

export function limiterProved(limiter) {
  return limiter.endpoints.every((endpoint) => (endpoint.statuses[429] || 0) > 0 && endpoint.retry_after_60 > 0 && endpoint.http_5xx === 0)
}

function endpointBlock(endpoint) {
  const mix = Object.entries(endpoint.statuses).map(([code, count]) => `${code}:${count}`).join(', ') || 'none'
  return [
    `### ${endpoint.path}`,
    `requests: ${endpoint.requests}`,
    `statuses: ${mix}`,
    `p50_ms: ${endpoint.p50_ms}`,
    `p95_ms: ${endpoint.p95_ms}`,
    `p99_ms: ${endpoint.p99_ms}`,
    `http_5xx: ${endpoint.http_5xx}`,
    `retry_after_60: ${endpoint.retry_after_60}`,
  ]
}

export function reportMarkdown({ work, limiter }) {
  const pass = workPass(work)
  const proved = limiterProved(limiter)
  const lines = [
    '# Launch load report',
    '',
    'Local only. This run did not call production.',
    '',
    'Each request carries its own documentation address, so the production caps stay on and the handler runs the allow path. Those addresses count only for a loopback process that is not a release build.',
    '',
    '## Real work',
    '',
    '```',
    `base: ${work.base}`,
    `fixture: ${work.fixture}`,
    `rps: ${work.rps}`,
    `seconds: ${work.seconds}`,
    `requests: ${work.requests}`,
    `wall_s: ${work.wall_s}`,
    `http_5xx: ${work.http_5xx}`,
    `transport_errors: ${work.transport_errors}`,
    `pass: ${pass}`,
    '```',
    '',
    ...work.endpoints.flatMap((endpoint) => [...endpointBlock(endpoint), '']),
    'Pass is p95 under 2s and zero 5xx, with every response on the success status for that handler. Preview is a fetch and parse of the local fixture. Token mint and join insert a row.',
    '',
    '## Limiter',
    '',
    'One address, a one-second burst. This section proves HTTP 429 and Retry-After: 60. It is not the capacity number.',
    '',
    '```',
    `requests: ${limiter.requests}`,
    `http_5xx: ${limiter.http_5xx}`,
    `limiter_proved: ${proved}`,
    '```',
    '',
    ...limiter.endpoints.flatMap((endpoint) => [...endpointBlock(endpoint), '']),
  ]
  return lines.join('\n')
}

function arg(argv, name, fallback) {
  const index = argv.indexOf(name)
  if (index === -1 || !argv[index + 1]) return fallback
  return argv[index + 1]
}

const isMain = process.argv[1] && process.argv[1].endsWith('launch-load.mjs')
if (isMain) {
  const base = arg(process.argv, '--base', '')
  if (!base) {
    console.error('pass --base http://127.0.0.1:<port>')
    process.exit(2)
  }
  const fixtureOrigin = arg(process.argv, '--fixture', 'http://127.0.0.1:18083')
  const allowStaging = process.argv.includes('--allow-staging')
  const rps = Number(arg(process.argv, '--rps', '50'))
  const seconds = Number(arg(process.argv, '--seconds', '300'))
  const fixture = await startFixture(fixtureOrigin)
  try {
    const limiter = await runLimiter({ base, fetchImpl: globalThis.fetch, allowStaging, fixtureOrigin: fixture.origin })
    const work = await runLoad({ base, rps, seconds, allowStaging, fixtureOrigin: fixture.origin })
    const text = reportMarkdown({ work, limiter })
    const out = arg(process.argv, '--out', '')
    if (out) writeFileSync(out, text)
    process.stdout.write(text)
    if (!workPass(work) || !limiterProved(limiter)) process.exitCode = 1
  } finally {
    await fixture.close()
  }
}
