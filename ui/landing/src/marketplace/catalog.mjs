import { adaptOffer, adaptOffers, offersUrl, sortOffers, trustFromSearch } from './trust.mjs'

let devRows = null

const CURSOR_CODES = new Set(['cursor_invalid', 'cursor_filter'])

export class OfferPageError extends Error {
  constructor(code, message, status) {
    super(message || code)
    this.name = 'OfferPageError'
    this.code = code
    this.status = status
  }
}

export function setCatalogSource(rows) {
  devRows = typeof rows === 'function' ? rows : null
}

export function wantsCatalogFixtures() {
  if (typeof window === 'undefined') return false
  return new URLSearchParams(window.location.search).get('catalogFixtures') === '1'
}

function searchOf(search) {
  if (typeof search === 'string') return search
  if (typeof window === 'undefined') return ''
  return window.location.search
}

function queryOf(search) {
  return (new URLSearchParams(searchOf(search)).get('q') || '').trim()
}

function categoryOf(search) {
  return (new URLSearchParams(searchOf(search)).get('category') || '').trim()
}

export function pageLimit(search) {
  const raw = new URLSearchParams(searchOf(search)).get('limit')
  if (raw == null || raw.trim() === '') return 50
  if (!/^\d+$/.test(raw.trim())) return null
  const n = Number(raw)
  if (n < 1 || n > 100) return null
  return n
}

export function catalogFromRows(rows, search) {
  const offers = sortOffers(adaptOffers(rows))
  const trust = trustFromSearch(searchOf(search))
  if (!trust) return offers
  return offers.filter((offer) => offer.listing_trust === trust)
}

function offerHaystack(offer) {
  return [offer.name, offer.tagline, offer.maker, offer.terms, offer.quote].join('\n').toLowerCase()
}

function filteredRows(rows, search) {
  const q = queryOf(search).toLowerCase()
  const category = categoryOf(search)
  return catalogFromRows(rows, search).filter((offer) => (!q || offerHaystack(offer).includes(q)) && (!category || offer.category === category))
}

export function fixtureCursor(search, id) {
  return 'fix:' + encodeURIComponent(JSON.stringify({
    trust: trustFromSearch(searchOf(search)) || '',
    q: queryOf(search),
    category: categoryOf(search),
    id,
  }))
}

function readFixtureCursor(cursor, search) {
  if (typeof cursor !== 'string' || !cursor.startsWith('fix:')) {
    throw new OfferPageError('cursor_invalid', 'cursor is not valid', 400)
  }
  let payload
  try {
    payload = JSON.parse(decodeURIComponent(cursor.slice(4)))
  } catch {
    throw new OfferPageError('cursor_invalid', 'cursor is not valid', 400)
  }
  if (!payload || typeof payload.id !== 'string') {
    throw new OfferPageError('cursor_invalid', 'cursor is not valid', 400)
  }
  const trust = trustFromSearch(searchOf(search)) || ''
  if ((payload.trust || '') !== trust || (payload.q || '') !== queryOf(search) || (payload.category || '') !== categoryOf(search)) {
    throw new OfferPageError('cursor_filter', 'cursor does not match the q, trust, or category filter', 400)
  }
  return payload.id
}

export function pageFromRows(rows, search, cursor) {
  const limit = pageLimit(search)
  if (limit == null) throw new OfferPageError('limit_invalid', 'limit must be from 1 to 100', 400)
  const offers = filteredRows(rows, search)
  let start = 0
  if (cursor) {
    const id = readFixtureCursor(cursor, search)
    const index = offers.findIndex((offer) => offer.id === id)
    if (index < 0) throw new OfferPageError('cursor_invalid', 'cursor is not valid', 400)
    start = index + 1
  }
  const slice = offers.slice(start, start + limit)
  const nextCursor = start + limit < offers.length && slice.length ? fixtureCursor(search, slice[slice.length - 1].id) : null
  return { offers: slice, nextCursor }
}

function nextCursorOf(body) {
  const value = body && body.next_cursor
  return typeof value === 'string' && value !== '' ? value : null
}

export async function fetchOfferPage(fetchImpl = fetch, search, cursor) {
  const query = searchOf(search)
  if (devRows && wantsCatalogFixtures()) return pageFromRows(devRows(), query, cursor || null)
  let res
  try {
    res = await fetchImpl(offersUrl(query, cursor || null))
  } catch {
    throw new OfferPageError('network', 'The offer list could not load.', 0)
  }
  let body = null
  try {
    body = await res.json()
  } catch {
    body = null
  }
  if (res.status === 400) {
    const code = body && typeof body.code === 'string' ? body.code : 'bad_request'
    const message = body && typeof body.error === 'string' ? body.error : 'The offer list could not load.'
    throw new OfferPageError(code, message, 400)
  }
  if (!res.ok) throw new OfferPageError('server', 'The offer list could not load.', res.status)
  if (!body || !Array.isArray(body.offers)) throw new OfferPageError('json', 'The offer list could not load.', res.status)
  const relatedOffers = Array.isArray(body.related_offers) ? body.related_offers.flatMap((row) => {
    const offer = adaptOffer(row)
    return offer && typeof row.reason === 'string' ? [{ offer, reason: row.reason }] : []
  }) : []
  return { offers: adaptOffers(body.offers), nextCursor: nextCursorOf(body), relatedOffers }
}

export function retryableOfferError(error) {
  if (!(error instanceof OfferPageError)) return true
  if (error.status === 400) return false
  return error.code === 'network' || error.status >= 500 || error.status === 0
}

// One cursor error reloads page one. A second failure stops. limit_invalid never reloads.
export async function continueOffers(fetchImpl, search, cursor) {
  try {
    const page = await fetchOfferPage(fetchImpl, search, cursor || null)
    return { kind: 'page', page, restarted: false }
  } catch (error) {
    if (cursor && error instanceof OfferPageError && CURSOR_CODES.has(error.code)) {
      try {
        const page = await fetchOfferPage(fetchImpl, search, null)
        return { kind: 'page', page, restarted: true }
      } catch (again) {
        return { kind: 'error', error: again, restarted: true }
      }
    }
    return { kind: 'error', error, restarted: false }
  }
}

export function appendOffers(current, incoming) {
  const seen = new Set(current.map((offer) => offer.id))
  const added = []
  for (const offer of incoming) {
    if (seen.has(offer.id)) continue
    seen.add(offer.id)
    added.push(offer)
  }
  return { offers: current.concat(added), added }
}

export async function loadCatalog(fetchImpl = fetch, search) {
  const page = await fetchOfferPage(fetchImpl, search, null)
  return page.offers
}

export async function fetchOffer(fetchImpl = fetch, id) {
  let res
  try {
    res = await fetchImpl('/v1/offers/' + encodeURIComponent(id))
  } catch {
    throw new OfferPageError('network', 'The offer could not load.', 0)
  }
  let body = null
  try {
    body = await res.json()
  } catch {
    body = null
  }
  if (res.status === 404) return null
  if (!res.ok) throw new OfferPageError('server', 'The offer could not load.', res.status)
  const offer = adaptOffer(body && body.offer)
  if (!offer) throw new OfferPageError('json', 'The offer could not load.', res.status)
  return offer
}
