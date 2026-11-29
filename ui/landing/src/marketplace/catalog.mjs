import { adaptOffers, offersUrl, sortOffers, trustFromSearch } from './trust.mjs'

let devRows = null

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

export function catalogFromRows(rows, search) {
  const offers = sortOffers(adaptOffers(rows))
  const trust = trustFromSearch(searchOf(search))
  if (!trust) return offers
  return offers.filter((offer) => offer.listing_trust === trust)
}

export async function loadCatalog(fetchImpl = fetch, search) {
  const query = searchOf(search)
  if (devRows && wantsCatalogFixtures()) return catalogFromRows(devRows(), query)
  let res
  try {
    res = await fetchImpl(offersUrl(query))
  } catch {
    throw new Error('network')
  }
  if (!res.ok) throw new Error('offers ' + res.status)
  let body
  try {
    body = await res.json()
  } catch {
    throw new Error('json')
  }
  const rows = body && Array.isArray(body.offers) ? body.offers : []
  return adaptOffers(rows)
}
