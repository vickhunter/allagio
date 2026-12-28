// Catalog adapter for the public offer shelf (GET /v1/offers).
//
// GET /v1/offers returns, on every object in `{offers:[]}`:
//   listing_trust, last_checked (YYYY-MM-DD or ""), source_url,
//   commission_text, commission_source, apply_url.
// The server never sends an empty listing_trust. A missing, blank, or unknown
// value still renders as unverified. Optional trust= is sent on the request.
// The server orders verified, then makers' own unproved listings, then joined,
// then collected public programs, then by category,
// then a quoted commission before terms on application, then last_checked
// descending (nulls last), then offer id ascending. This adapter keeps that
// order. trust=verified with no verified rows is an empty list. Pages carry
// next_cursor; the client does not re-sort a live response.
//
// "Is this yours? Claim it" opens the existing maker check: sign in, then
// /owner/products, where "Check readiness" runs the assessment
// (POST /owner/api/products/:id/assess, MCP run_assessment). claim_offer is
// carried on that return path and is ignored by the products page today.
// After a claim, this UI shows verified only when the feed says so.

import { categories } from './categories.mjs'

const CONTROL = /[\u0000-\u001F\u007F]/

export const TRUSTS = ['verified', 'joined', 'unverified']

export const pageTitle = 'The marketplace'
export const ownedHeading = 'Offers from their owners'
export const ownedNote = 'The people behind these listed them here, so your agent can deal with them.'
export const noOwned = 'No owner has an offer here yet.'
export const collectedHeading = 'Affiliate programs we collected'
export const collectedNote = 'Allagio found these on public pages. The companies didn’t list them here and may not know Allagio, so there is nobody to negotiate with. You apply on their own site, and they pay you.'
export const agentLine = 'An agent lists these offers in one call: browse_offers.'
export const filterAll = 'All'
export const filterVerified = 'Verified'
export const filterJoined = 'Joined'
export const filterPublic = 'Public info'
export const loadingLine = 'Loading offers.'
export const errorLine = 'The offer list could not load.'
export const errorNext = 'Try again, or call browse_offers.'
export const retryLabel = 'Retry'
export const emptyLine = 'No offers are listed yet.'
export const emptyNext = 'List a product, then run the readiness check.'
export const makerCheckLabel = 'Open the maker check'
export const verifiedLabel = 'Verified'
export const joinedLabel = 'Affiliate link on file'
export const unverifiedTag = 'Listed by Allagio from public program info. Not a partner of Allagio.'
export const makerListingTag = 'Listed by the maker. Domain not proved yet.'
export const joinedNote = 'Not open for publisher placement yet.'
export const programPageLabel = 'Program page'
export const quotedFromLabel = 'Quoted from the program page'
export const lastCheckedLabel = 'Last checked'
export const applyLabel = 'Apply on their page'
export const claimLabel = 'Is this yours? Claim it'
export const productPageLabel = 'Product page'
export const filterEmptyLine = 'Nothing in this list.'
export const seeAllLabel = 'See every offer'
export const searchLabel = 'Search offers'
export const categoryLabel = 'Category'
export const allCategoriesLabel = 'All categories'
export const searchButton = 'Search'
export const clearFiltersLabel = 'Clear filters'
export const clearFiltersHint = 'Clear the filters to see every offer.'
export const noSearchMatch = 'No offers match this search.'
export const noCategoryMatch = 'No offers in this category.'
export const noVerified = 'No verified offers.'
export const noJoined = 'No joined offers.'
export const noFilterMatch = 'No offers match these filters.'
export const offerMissing = 'That offer is not listed.'
export const backToOffers = 'All offers'
export const makerHeading = 'Maker'
export const termsHeading = 'Terms'
export const commissionLabel = 'Commission'
export const cookieLabel = 'Cookie window'
export const refundLabel = 'Refund window'
export const quoteHeading = 'Quote'
export const howAgentHeading = 'How an agent takes this'
export const howAgentNote = 'browse_offers lists this offer. join_offer takes it for a publisher site.'
export const loadMoreLabel = 'Load more'
export const loadingMoreLabel = 'Loading more offers.'
export const moreErrorLine = 'The next page could not load.'
export const limitErrorLine = 'The page size was refused.'

export function showingLine(count) {
  const n = Number(count) || 0
  return `Showing ${n} ${n === 1 ? 'offer' : 'offers'}`
}

export function endLine(count) {
  const n = Number(count) || 0
  return `That's all ${n} ${n === 1 ? 'offer' : 'offers'}.`
}

function categoryOptions() {
  return categories.map((item) => `<option value="${item.slug}">${item.label}</option>`).join('')
}

export const staticShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <h1>${pageTitle}</h1>
      <p>${agentLine}</p>
      <form method="get" role="search">
        <p><label for="offer-q">${searchLabel}</label></p>
        <p><input id="offer-q" name="q" type="search" value=""></p>
        <p><label for="offer-category">${categoryLabel}</label></p>
        <p><select id="offer-category" name="category"><option value="">${allCategoriesLabel}</option>${categoryOptions()}</select></p>
        <!--market-trust-->
        <p><button type="submit" style="display:inline-flex;min-height:44px;align-items:center">${searchButton}</button></p>
      </form>
      <!--market-results-->
      <p>The offer cards load in this page.</p>
      <p>${emptyNext}</p>
      <p><a href="/auth/login?return_to=%2Fowner%2Fproducts" style="display:inline-flex;min-height:44px;align-items:center">${makerCheckLabel}</a></p>
    </main>
  </div>`

export function httpsUrl(value) {
  if (typeof value !== 'string' || value.length === 0 || CONTROL.test(value)) return null
  try {
    const url = new URL(value)
    if (url.protocol !== 'https:' || url.username || url.password) return null
    return url.href
  } catch {
    return null
  }
}

function citation(value) {
  if (typeof value !== 'string') return { href: null, text: '' }
  const href = httpsUrl(value)
  if (href) return { href, text: '' }
  const text = value.trim()
  if (!text || CONTROL.test(text) || /^(javascript|data):/i.test(text)) return { href: null, text: '' }
  return { href: null, text }
}

function cleanText(value) {
  return typeof value === 'string' ? value.trim() : ''
}

function cleanAmount(value) {
  const n = Number(value)
  if (!Number.isFinite(n) || n <= 0) return 0
  return n
}

function cleanDays(value) {
  const n = Number(value)
  if (!Number.isFinite(n) || n <= 0) return 0
  return Math.trunc(n)
}

export function adaptPlacementHistory(raw) {
  if (!raw || typeof raw !== 'object') return null
  const { verified_placements_90d, window_days } = raw
  const last_verified_at = cleanText(raw.last_verified_at)
  if (!Number.isSafeInteger(verified_placements_90d) || verified_placements_90d <= 0 || window_days !== 90 || !Number.isFinite(Date.parse(last_verified_at))) return null
  return { verified_placements_90d, last_verified_at, window_days }
}

export function placementHistoryLine(history) {
  const count = history?.verified_placements_90d ?? 0
  if (count <= 0) return ''
  return `${count} verified ${count === 1 ? 'placement' : 'placements'} in the last ${history.window_days} days`
}

export function adaptOffer(raw) {
  if (!raw || typeof raw !== 'object') return null
  const id = cleanText(raw.offer_id)
  const name = cleanText(raw.product_name)
  if (!id || !name) return null
  const trust = TRUSTS.includes(raw.listing_trust) ? raw.listing_trust : 'unverified'
  const source = citation(raw.commission_source)
  return {
    id,
    name,
    tagline: cleanText(raw.product_tagline),
    listing_trust: trust,
    maker_listing: raw.listing_trust === 'unverified' && !cleanText(raw.source_url),
    category: cleanText(raw.category),
    terms_rank: cleanText(raw.commission_text).toLowerCase() === 'terms on application' ? 1 : 0,
    last_checked: cleanText(raw.last_checked),
    source_url: trust === 'unverified' ? httpsUrl(raw.source_url) : null,
    commission_text: trust === 'unverified' ? cleanText(raw.commission_text) : '',
    commission_source_href: trust === 'unverified' ? source.href : null,
    commission_source_text: trust === 'unverified' ? source.text : '',
    apply_url: trust === 'unverified' ? httpsUrl(raw.apply_url) : null,
    website_url: trust === 'verified' ? httpsUrl(raw.website_url) : null,
    maker: cleanText(raw.maker_name),
    terms: cleanText(raw.terms),
    commission_value: cleanAmount(raw.commission_value),
    commission_type: cleanText(raw.commission_type),
    commission_currency: cleanText(raw.commission_currency),
    cookie_duration_days: cleanDays(raw.cookie_duration_days),
    refund_window_days: cleanDays(raw.refund_window_days),
    quote: cleanText(raw.commission_text),
    quote_href: source.href,
    quote_text: source.text,
    placement_history: adaptPlacementHistory(raw.placement_history),
  }
}

export function adaptOffers(rows) {
  if (!Array.isArray(rows)) return []
  return rows.map(adaptOffer).filter(Boolean)
}

function checkedTime(offer) {
  const value = offer.last_checked
  if (!value) return 0
  const parsed = Date.parse(value.length === 10 ? `${value}T00:00:00Z` : value)
  return Number.isNaN(parsed) ? 0 : parsed
}

export function isCollected({ listing_trust, maker_listing }) {
  return listing_trust !== 'verified' && !maker_listing
}

function shelfRank(offer) {
  if (offer.listing_trust === 'verified') return 0
  if (!isCollected(offer)) return 1
  return offer.listing_trust === 'joined' ? 2 : 3
}

export function sortOffers(offers) {
  return offers.slice().sort((a, b) => {
    const tier = shelfRank(a) - shelfRank(b)
    if (tier !== 0) return tier
    const category = (a.category || '').localeCompare(b.category || '')
    if (category !== 0) return category
    const terms = (a.terms_rank || 0) - (b.terms_rank || 0)
    if (terms !== 0) return terms
    const checked = checkedTime(b) - checkedTime(a)
    if (checked !== 0) return checked
    if (a.id < b.id) return -1
    if (a.id > b.id) return 1
    return 0
  })
}

export function trustFromSearch(search) {
  const value = new URLSearchParams(search || '').get('trust')
  return TRUSTS.includes(value) ? value : null
}

export function offersUrl(search, cursor) {
  const params = new URLSearchParams()
  const source = new URLSearchParams(search || '')
  const trust = trustFromSearch(search)
  const q = (source.get('q') || '').trim()
  const category = (source.get('category') || '').trim()
  const limit = source.get('limit')
  if (q) params.set('q', q)
  if (trust) params.set('trust', trust)
  if (category) params.set('category', category)
  if (limit != null && limit.trim() !== '') params.set('limit', limit.trim())
  if (source.get('related') === '1' && !cursor) params.set('related', '1')
  if (cursor) params.set('cursor', cursor)
  const query = params.toString()
  return query ? '/v1/offers?' + query : '/v1/offers'
}

export function formatChecked(value) {
  if (!value) return ''
  const parsed = new Date(value.length === 10 ? `${value}T00:00:00Z` : value)
  if (Number.isNaN(parsed.getTime())) return ''
  return new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' }).format(parsed)
}

export function makerVerifyReturn(offerId) {
  return '/owner/products?claim_offer=' + encodeURIComponent(offerId)
}

export function emptyFilterCopy({ q, category, trust }) {
  if (q) return noSearchMatch
  if (category) return noCategoryMatch
  if (trust === 'verified') return noVerified
  if (trust === 'joined') return noJoined
  return noFilterMatch
}

export function commissionLine(offer) {
  const value = Number(offer && offer.commission_value)
  if (!Number.isFinite(value) || value <= 0) return ''
  const shown = Number.isInteger(value) ? String(value) : String(value)
  if (offer.commission_type === 'percentage') return `${shown}%`
  const currency = cleanText(offer.commission_currency)
  return currency ? `${currency} ${shown}` : shown
}

export function dayWindow(days) {
  const n = Number(days)
  if (!Number.isFinite(n) || n <= 0) return ''
  return `${Math.trunc(n)} days`
}

export function agentTakeCall(id) {
  return `join_offer\n{"offer_id":${JSON.stringify(id)}}`
}

export function offerIdFromPath(path) {
  const clean = String(path || '').split('?')[0].split('#')[0].replace(/\/+$/, '')
  const parts = clean.split('/').filter(Boolean)
  const at = parts.lastIndexOf('marketplace')
  if (at < 0 || at !== parts.length - 2) return ''
  let id = parts[at + 1]
  try {
    id = decodeURIComponent(id)
  } catch {
    return ''
  }
  if (!id || id === 'index.html') return ''
  return id
}

export function offerHref(id) {
  const safe = encodeURIComponent(id)
  if (typeof window !== 'undefined' && window.location.pathname.includes('/landing-v9/marketplace')) {
    return `/landing-v9/marketplace/${safe}`
  }
  return `/marketplace/${safe}`
}

export function offersHomeHref() {
  if (typeof window !== 'undefined' && window.location.pathname.includes('/landing-v9/marketplace')) {
    return '/landing-v9/marketplace/'
  }
  return '/marketplace/'
}

export function renderedCopy(offers) {
  const lines = [
    pageTitle, ownedHeading, ownedNote, noOwned, collectedHeading, collectedNote, agentLine, filterAll, filterVerified, filterJoined, filterPublic,
    loadingLine, errorLine, errorNext, retryLabel, emptyLine, emptyNext, makerCheckLabel,
    verifiedLabel, joinedLabel, unverifiedTag, makerListingTag, joinedNote, programPageLabel, quotedFromLabel,
    lastCheckedLabel, applyLabel, claimLabel, productPageLabel, filterEmptyLine, seeAllLabel,
    searchLabel, categoryLabel, allCategoriesLabel, searchButton, clearFiltersLabel, clearFiltersHint,
    noSearchMatch, noCategoryMatch, noVerified, noJoined, noFilterMatch, offerMissing, backToOffers,
    makerHeading, termsHeading, commissionLabel, cookieLabel, refundLabel, quoteHeading,
    howAgentHeading, howAgentNote,
    loadMoreLabel, loadingMoreLabel, moreErrorLine, limitErrorLine, showingLine(100), endLine(100),
    staticShell,
  ]
  for (const offer of offers) {
    lines.push(offer.name, offer.tagline, offer.commission_text, offer.commission_source_text)
    if (offer.last_checked) lines.push(`${lastCheckedLabel} ${formatChecked(offer.last_checked)}`)
  }
  return lines.filter(Boolean).join('\n')
}
