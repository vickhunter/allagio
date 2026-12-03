// Proposed default feed (D-161), pending approval. Swap this list here.
// Offer links are not stored in this module. The page asks
// GET /api/preview/default-offers and uses apply_url from that response.

import { absoluteHttp } from './preview-contract.mjs'

export const approvedOfferNames = ['ElevenLabs', 'Brevo', 'Leadpages', 'Later', 'Instapage']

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
    offerKey: 'brevo',
    offerName: 'Brevo',
  },
  {
    channel: 'blog',
    url: 'https://www.victormotricala.it/ai/cursor-meetup-h-farm',
    title: 'Cursor Meetup a H-FARM: cosa ho mostrato sul palco',
    text: '',
    author,
    date: '2026-11-26',
    dateLabel: '26 Nov 2026',
    offerKey: 'later',
    offerName: 'Later',
  },
  {
    channel: 'blog',
    url: 'https://www.victormotricala.it/ai/qwen-4-max',
    title: 'Qwen 4 Max: cos’è, quanto costa e come lo usi nel marketing',
    text: '',
    author,
    date: '2026-11-16',
    dateLabel: '16 Nov 2026',
    offerKey: 'leadpages',
    offerName: 'Leadpages',
  },
  {
    channel: 'blog',
    url: 'https://www.victormotricala.it/ai/mcp-server',
    title: 'MCP server: cos’è, come funziona e come usarlo davvero',
    text: '',
    author,
    date: '2026-11-10',
    dateLabel: '10 Nov 2026',
    offerKey: 'instapage',
    offerName: 'Instapage',
  },
  {
    channel: 'x',
    url: 'https://x.com/VictorMotricala/status/2120200364754432397',
    title: '1,000 Claude Fable 5.2 agents formalized Fermat\'s Last Theorem in Lean in 30 hours.',
    text: 'Opus 5.5 got 26% of the way.\n\nAs someone who studied logic, that\'s the number I care about most. What\'s new, what it costs, how to use it, in under a minute.\n\nVideo, copy and analysis by @bot',
    author,
    date: '2026-11-10',
    dateLabel: '10 Nov 2026',
    offerKey: 'elevenlabs',
    offerName: 'ElevenLabs',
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

export function feedOffer(item, seed) {
  if (!item || !approvedOfferNames.includes(item.offerName)) return null
  const row = seed && seed[item.offerKey]
  if (!row) return null
  return {
    name: row.name || item.offerName,
    blurb: row.blurb || '',
    applyUrl: row.applyUrl || '',
  }
}
