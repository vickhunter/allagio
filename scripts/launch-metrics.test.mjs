import { spawnSync } from 'node:child_process'
import assert from 'node:assert/strict'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

import { formatLaunchRow, launchMetricsHeader, launchMetricsRow } from './launch-metrics.mjs'

test('metrics script prints a valid CSV row', async () => {
  assert.equal(launchMetricsHeader, 'date,product,stars,waitlist_total,waitlist_by_ref,businesses_using,notes')
  const calls = []
  const fetchImpl = async (url, options = {}) => {
    const method = options.method || 'GET'
    calls.push({ url: String(url), method, headers: options.headers || {} })
    if (method !== 'GET') throw new Error('write')
    const target = String(url)
    if (target.includes('api.github.com/repos/vickhunter/allagio')) {
      return json({ stargazers_count: 4, forks_count: 2, subscribers_count: 3, open_issues_count: 5 })
    }
    if (target.endsWith('/allagio')) return { ok: false, status: 404, json: async () => ({}) }
    if (target.endsWith('/offer-rails')) return json({ downloads: 9 })
    if (target.endsWith('/v1/launch-metrics')) {
      return json({ waitlist_total: 6, waitlist_by_ref: { hn: 2, padova: 4 } })
    }
    throw new Error('unexpected ' + target)
  }
  const row = await launchMetricsRow({
    fetchImpl,
    env: { ALLAGIO_OWNER_TOKEN: 'owner-token-secret', ALLAGIO_METRICS_URL: 'https://allagio.dev' },
    now: new Date('2026-12-07T15:04:00Z'),
  })
  const columns = row.split(',')
  assert.equal(columns.length, launchMetricsHeader.split(',').length)
  assert.deepEqual(columns.slice(0, 6), ['2026-12-07', 'allagio', '4', '6', 'hn=2;padova=4', ''])
  assert.equal(columns[6], 'forks=2;watchers=3;open_issues=5;npm_weekly=9')
  assert.equal(row.includes('owner-token-secret'), false)
  const metricsCall = calls.find((call) => call.url.endsWith('/v1/launch-metrics'))
  assert.equal(metricsCall.headers['x-admin-key'], 'owner-token-secret')
  assert.equal(calls.every((call) => call.method === 'GET'), true)

  const empty = await launchMetricsRow({
    fetchImpl: async (url) => {
      if (String(url).includes('github.com')) return json({ stargazers_count: 1, forks_count: 0, subscribers_count: 0, open_issues_count: 0 })
      return { ok: false, status: 404, json: async () => ({}) }
    },
    env: {},
    now: new Date('2026-12-07T00:00:00Z'),
  })
  assert.equal(empty, '2026-12-07,allagio,1,,,,forks=0;watchers=0;open_issues=0;npm_weekly=')
  const script = fileURLToPath(new URL('./launch-metrics.mjs', import.meta.url))
  const header = spawnSync(process.execPath, [script, '--header'], { encoding: 'utf8' })
  assert.equal(header.status, 0)
  assert.equal(header.stdout, launchMetricsHeader + '\n')
  assert.equal(header.stdout.includes('owner-token-secret'), false)
  assert.equal(formatLaunchRow({
    date: '2026-12-07', stars: '', forks: '', watchers: '', openIssues: '', npmWeekly: '', waitlistTotal: '', waitlistByRef: '',
  }).split(',').length, 7)
})

function json(body) {
  return { ok: true, status: 200, json: async () => body }
}
