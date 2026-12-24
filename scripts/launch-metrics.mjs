// Prints one public launch-metrics CSV row. It only sends GET requests.
// It never prints ALLAGIO_OWNER_TOKEN.

import { pathToFileURL } from 'node:url'

export const launchMetricsHeader = 'date,product,stars,waitlist_total,waitlist_by_ref,businesses_using,notes'

const githubRepo = 'https://api.github.com/repos/vickhunter/allagio'
const npmWeek = 'https://api.npmjs.org/downloads/point/last-week/'

export async function launchMetricsRow({ fetchImpl = globalThis.fetch, env = process.env, now = new Date() } = {}) {
  const stats = await loadLaunchStats(fetchImpl, env, now)
  return formatLaunchRow(stats)
}

export function formatLaunchRow(stats) {
  const notes = [
    `forks=${stats.forks}`,
    `watchers=${stats.watchers}`,
    `open_issues=${stats.openIssues}`,
    `npm_weekly=${stats.npmWeekly}`,
  ].join(';')
  return [
    stats.date,
    'allagio',
    stats.stars,
    stats.waitlistTotal,
    stats.waitlistByRef,
    '',
    notes,
  ].join(',')
}

async function loadLaunchStats(fetchImpl, env, now) {
  const github = await readJSON(fetchImpl, githubRepo, {
    accept: 'application/vnd.github+json',
    'user-agent': 'Allagio-Launch-Metrics/1.0 (+https://allagio.dev)',
    'x-github-api-version': '2022-11-28',
  })
  const npmWeekly = await npmDownloads(fetchImpl)
  const waitlist = await ownerWaitlist(fetchImpl, env)
  return {
    date: utcDate(now),
    stars: numberField(github, 'stargazers_count'),
    forks: numberField(github, 'forks_count'),
    watchers: numberField(github, 'subscribers_count'),
    openIssues: numberField(github, 'open_issues_count'),
    npmWeekly,
    waitlistTotal: waitlist.total,
    waitlistByRef: waitlist.byRef,
  }
}

function utcDate(now) {
  return now.toISOString().slice(0, 10)
}

function numberField(body, key) {
  if (!body || typeof body[key] !== 'number') return ''
  return String(body[key])
}

async function npmDownloads(fetchImpl) {
  for (const name of ['allagio', 'offer-rails']) {
    const body = await readJSON(fetchImpl, npmWeek + name)
    if (body && typeof body.downloads === 'number') return String(body.downloads)
  }
  return ''
}

async function ownerWaitlist(fetchImpl, env) {
  const token = env.ALLAGIO_OWNER_TOKEN || ''
  if (!token) return { total: '', byRef: '' }
  const base = (env.ALLAGIO_METRICS_URL || 'https://allagio.dev').replace(/\/$/, '')
  const body = await readJSON(fetchImpl, `${base}/v1/launch-metrics`, { 'x-admin-key': token })
  if (!body || typeof body.waitlist_total !== 'number') return { total: '', byRef: '' }
  const byRef = body.waitlist_by_ref && typeof body.waitlist_by_ref === 'object' ? body.waitlist_by_ref : {}
  const parts = Object.keys(byRef).sort().map((key) => `${key}=${byRef[key]}`)
  return { total: String(body.waitlist_total), byRef: parts.join(';') }
}

async function readJSON(fetchImpl, url, headers = {}) {
  let response
  try {
    response = await fetchImpl(url, { method: 'GET', headers })
  } catch {
    return null
  }
  if (!response || !response.ok) return null
  try {
    return await response.json()
  } catch {
    return null
  }
}

async function main() {
  if (process.argv.includes('--header')) {
    process.stdout.write(launchMetricsHeader + '\n')
    return
  }
  const row = await launchMetricsRow()
  process.stdout.write(row + '\n')
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main()
}
