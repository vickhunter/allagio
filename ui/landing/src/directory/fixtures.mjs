// TEST members for the directory client tests and the proof server.
// The live page does not import this module.

export const testMakers = [
  {
    slug: 'test-vibesales',
    kind: 'maker',
    name: 'TEST Vibe Sales',
    url: 'https://vibesales.example',
    summary: 'TEST maker. A short note about a product an agent can offer.',
    languages: ['en', 'it'],
    categories: ['ai-coding'],
    open_offers: 2,
    offers: [
      { title: 'A mention for people who send invoices', place: 'web.article', pay: [{ per: 'deal', amount: { amount_minor: 25000, currency: 'EUR' } }, { per: 'conversion', rate_bps: 1000 }] },
      { title: 'TEST Vibe Sales', pay: [{ per: 'conversion', rate_bps: 2500 }], link: '/marketplace/offer-1' },
    ],
    verified: true,
  },
  {
    slug: 'test-field-kit',
    kind: 'maker',
    name: 'TEST Field Kit',
    url: 'https://fieldkit.example',
    summary: 'TEST maker. Notes for people who write by hand.',
    languages: ['en'],
    categories: ['notes'],
    open_offers: 1,
    verified: false,
  },
]

export const testPublishers = [
  {
    slug: 'test-journal',
    kind: 'publisher',
    name: 'TEST Field Journal',
    url: 'https://journal.example',
    summary: 'TEST publisher. A journal with a few public posts.',
    languages: ['en'],
    topics: ['ai', 'dev-tools'],
    audience: '1k-10k',
    open_offers: 1,
    offers: [{ title: 'Two spots for a mention', place: 'app.slot' }],
    welcomes: ['Tools for people who work alone', 'Apps with a free way to try them'],
    refuses: ['Gambling and crypto tokens'],
    verified: true,
  },
  {
    slug: 'test-notes',
    kind: 'publisher',
    name: 'TEST Notes Weekly',
    url: 'https://notes.example',
    summary: 'TEST publisher. One post a week.',
    languages: ['it'],
    topics: ['notes'],
    audience: '<1k',
    open_offers: 1,
    verified: false,
  },
]

function matches(item, query) {
  const q = String(query.q || '').trim().toLowerCase()
  const lang = String(query.lang || '').trim().toLowerCase()
  const category = String(query.category || '').trim().toLowerCase()
  const topic = String(query.topic || '').trim().toLowerCase()
  if (q && !`${item.name} ${item.summary} ${item.slug}`.toLowerCase().includes(q)) return false
  if (lang && !item.languages.map((value) => value.toLowerCase()).includes(lang)) return false
  if (category && !(item.categories || []).map((value) => value.toLowerCase()).includes(category)) return false
  if (topic && !(item.topics || []).map((value) => value.toLowerCase()).includes(topic)) return false
  return true
}

export function fixtureList(kind, query = {}) {
  const all = (kind === 'maker' ? testMakers : testPublishers).filter((item) => matches(item, query))
  const limit = Number(query.limit || 24)
  const start = query.cursor ? Number(query.cursor) || 0 : 0
  const items = all.slice(start, start + limit)
  const next = start + limit < all.length ? String(start + limit) : null
  return { items, next_cursor: next, total: all.length }
}

export function fixtureMember(kind, slug) {
  return (kind === 'maker' ? testMakers : testPublishers).find((entry) => entry.slug === slug) || null
}
