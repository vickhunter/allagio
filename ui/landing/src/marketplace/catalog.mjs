import { adaptOffers, sortOffers } from './trust.mjs'

let devRows = null

export function setCatalogSource(rows) {
  devRows = typeof rows === 'function' ? rows : null
}

export function wantsCatalogFixtures() {
  if (typeof window === 'undefined') return false
  return new URLSearchParams(window.location.search).get('catalogFixtures') === '1'
}

export async function loadCatalog(fetchImpl = fetch) {
  if (devRows && wantsCatalogFixtures()) {
    return sortOffers(adaptOffers(devRows()))
  }
  let res
  try {
    res = await fetchImpl('/v1/offers')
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
  return sortOffers(adaptOffers(rows))
}
