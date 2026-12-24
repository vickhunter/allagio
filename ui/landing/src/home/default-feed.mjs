// Proposed default feed (D-161). The post list is the titles and dates.
// The offer pairing comes from GET /api/preview/default-offers.

import { absoluteHttp } from './preview-contract.mjs'

const author = 'Victor Motricala'

export const defaultFeed = [
  {
    channel: 'blog',
    url: 'https://www.victormotricala.it/ai/connettori-plugin-claude',
    title: 'Connettori Claude e plugin: quali attivare e come funzionano',
    text: '',
    author,
    date: '2026-11-27',
    dateLabel: '27 Nov 2026',
  },
  {
    channel: 'blog',
    url: 'https://www.victormotricala.it/ai/cursor-meetup-h-farm',
    title: 'Cursor Meetup a H-FARM: cosa ho mostrato sul palco',
    text: '',
    author,
    date: '2026-11-26',
    dateLabel: '26 Nov 2026',
  },
  {
    channel: 'blog',
    url: 'https://www.victormotricala.it/ai/qwen-4-max',
    title: 'Qwen 4 Max: cos’è, quanto costa e come lo usi nel marketing',
    text: '',
    author,
    date: '2026-11-16',
    dateLabel: '16 Nov 2026',
  },
  {
    channel: 'blog',
    url: 'https://www.victormotricala.it/ai/mcp-server',
    title: 'MCP server: cos’è, come funziona e come usarlo davvero',
    text: '',
    author,
    date: '2026-11-10',
    dateLabel: '10 Nov 2026',
  },
  {
    channel: 'x',
    url: 'https://x.com/VictorMotricala/status/2120200364754432397',
    title: '1,000 Claude Fable 5.2 agents formalized Fermat\'s Last Theorem in Lean in 30 hours.',
    text: 'Opus 5.5 got 26% of the way.\n\nAs someone who studied logic, that\'s the number I care about most. What\'s new, what it costs, how to use it, in under a minute.\n\nVideo, copy and analysis by @bot',
    author,
    date: '2026-11-10',
    dateLabel: '10 Nov 2026',
  },
]

export function feedFor(channel) {
  return defaultFeed.filter((item) => item.channel === channel)
}

export function parseDefaultOffers(body) {
  const rows = body && typeof body === 'object' && Array.isArray(body.offers) ? body.offers : []
  const byKey = {}
  for (const row of rows) {
    if (!row || typeof row !== 'object' || typeof row.key !== 'string') continue
    if (row.listing_trust !== 'joined') continue
    byKey[row.key] = {
      name: typeof row.name === 'string' ? row.name.trim() : '',
      blurb: typeof row.blurb === 'string' ? row.blurb.trim() : '',
      applyUrl: absoluteHttp(row.apply_url),
    }
  }
  return byKey
}

// canonicalPostKey matches the server paste key: no query, no fragment,
// no trailing slash, www stripped, and twitter.com read as x.com.
export function canonicalPostKey(raw) {
  let parsed
  try { parsed = new URL(String(raw || '').trim()) } catch { return '' }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return ''
  let host = parsed.hostname.toLowerCase().replace(/\.$/, '')
  if (host.startsWith('www.')) host = host.slice(4)
  if (host === 'twitter.com') host = 'x.com'
  const path = decodeURIComponent(parsed.pathname).replace(/\/+$/, '').toLowerCase()
  return `https://${host}${path}`
}

export function parseDefaultPairings(body) {
  const rows = body && typeof body === 'object' && Array.isArray(body.pairings) ? body.pairings : []
  const out = []
  for (const row of rows) {
    if (!row || typeof row !== 'object' || typeof row.url !== 'string' || typeof row.key !== 'string') continue
    out.push({ url: row.url, key: row.key })
  }
  return out
}

export function pairingKey(url, pairings) {
  const want = canonicalPostKey(url)
  if (!want) return ''
  for (const row of pairings || []) {
    if (canonicalPostKey(row.url) === want) return row.key
  }
  return ''
}

export function feedOffer(item, seed, pairings) {
  const key = pairingKey(item && item.url, pairings)
  if (!key) return null
  const row = seed && seed[key]
  if (!row || !row.name) return null
  return {
    name: row.name,
    blurb: row.blurb || '',
    applyUrl: row.applyUrl || '',
  }
}
