#!/usr/bin/env node
// Load the local API. Never call production.
//
// PL:
//   node scripts/launch-load.mjs --base http://127.0.0.1:18082 --rps 50 --seconds 300 --out docs/internal/launch-load-report.md
//
// Pass is p95 under 2s and zero HTTP 5xx. 429 is the per-address cap, not a failure.

import { writeFileSync } from 'node:fs'

const deniedSuffixes = ['allagio.dev', 'railway.app', 'onrender.com', 'neon.tech']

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

export function percentile(samples, p) {
  if (samples.length === 0) return 0
  const sorted = [...samples].sort((a, b) => a - b)
  const index = Math.min(sorted.length - 1, Math.max(0, Math.ceil((p / 100) * sorted.length) - 1))
  return sorted[index]
}

const paths = ['/api/preview', '/v1/agent-tokens', '/orp/join']

function bodyFor(path) {
  if (path === '/api/preview') return JSON.stringify({ url: 'https://example.com/launch-load' })
  return '{}'
}

export async function runLoad({ base, rps = 50, seconds = 300, fetchImpl = globalThis.fetch, allowStaging = false }) {
  const origin = assertSafeBase(base, allowStaging).origin
  const total = rps * seconds
  const gap = 1000 / rps
  const samples = []
  const statuses = new Map()
  let fivexx = 0
  let transportErrors = 0
  const inflight = new Set()
  let startedAt = 0

  function track(promise) {
    inflight.add(promise)
    promise.finally(() => inflight.delete(promise))
  }

  async function one(i) {
    const path = paths[i % paths.length]
    const started = performance.now()
    let status = 0
    try {
      const response = await fetchImpl(origin + path, {
        method: 'POST',
        headers: {
          'content-type': 'application/json',
          'user-agent': 'AllagioLoad/0.1 (+http://127.0.0.1)',
        },
        body: bodyFor(path),
      })
      status = response.status
      await response.arrayBuffer()
    } catch {
      transportErrors += 1
      status = 0
    }
    const elapsed = performance.now() - started
    samples.push(elapsed)
    statuses.set(status, (statuses.get(status) || 0) + 1)
    if (status >= 500) fivexx += 1
  }

  startedAt = performance.now()
  let next = startedAt
  for (let i = 0; i < total; i++) {
    const wait = next - performance.now()
    if (wait > 0) await new Promise((resolve) => setTimeout(resolve, wait))
    next += gap
    track(one(i))
    if (inflight.size > 500) await Promise.race(inflight)
  }
  await Promise.all(inflight)
  const wall = (performance.now() - startedAt) / 1000
  return {
    base: origin,
    rps,
    seconds,
    requests: samples.length,
    wall_s: Number(wall.toFixed(3)),
    p50_ms: Number(percentile(samples, 50).toFixed(1)),
    p95_ms: Number(percentile(samples, 95).toFixed(1)),
    p99_ms: Number(percentile(samples, 99).toFixed(1)),
    http_5xx: fivexx,
    transport_errors: transportErrors,
    statuses: Object.fromEntries([...statuses.entries()].sort((a, b) => a[0] - b[0])),
  }
}

export function reportMarkdown(result) {
  const pass = result.p95_ms < 2000 && result.http_5xx === 0 && result.transport_errors === 0 && result.requests === result.rps * result.seconds
  const lines = [
    '# Launch load report',
    '',
    'Local only. This run did not call production.',
    '',
    '```',
    `base: ${result.base}`,
    `rps: ${result.rps}`,
    `seconds: ${result.seconds}`,
    `requests: ${result.requests}`,
    `wall_s: ${result.wall_s}`,
    `p50_ms: ${result.p50_ms}`,
    `p95_ms: ${result.p95_ms}`,
    `p99_ms: ${result.p99_ms}`,
    `http_5xx: ${result.http_5xx}`,
    `transport_errors: ${result.transport_errors}`,
    `pass: ${pass}`,
    '```',
    '',
    'Status counts:',
    '',
    ...Object.entries(result.statuses).map(([code, count]) => `- ${code}: ${count}`),
    '',
    'The per-address caps stay on during this run. Extra token mints, joins, and previews from one address are HTTP 429, and 429 is not a 5xx. The pass line is p95 under 2s and zero 5xx.',
    '',
  ]
  return lines.join('\n')
}

function arg(name, fallback) {
  const index = process.argv.indexOf(name)
  if (index === -1 || !process.argv[index + 1]) return fallback
  return process.argv[index + 1]
}

const isMain = process.argv[1] && process.argv[1].endsWith('launch-load.mjs')
if (isMain) {
  const base = arg('--base', '')
  if (!base) {
    console.error('pass --base http://127.0.0.1:<port>')
    process.exit(2)
  }
  const allowStaging = process.argv.includes('--allow-staging')
  const result = await runLoad({
    base,
    rps: Number(arg('--rps', '50')),
    seconds: Number(arg('--seconds', '300')),
    allowStaging,
  })
  const text = reportMarkdown(result)
  const out = arg('--out', '')
  if (out) writeFileSync(out, text)
  process.stdout.write(text)
  if (!(result.p95_ms < 2000) || result.http_5xx !== 0 || result.transport_errors !== 0) process.exit(1)
}
