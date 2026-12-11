// Catalog adapter for the public offer shelf (GET /v1/offers).
//
// GET /v1/offers returns, on every object in `{offers:[]}`:
//   listing_trust, last_checked (YYYY-MM-DD or ""), source_url,
//   commission_text, commission_source, apply_url.
// The server never sends an empty listing_trust. A missing, blank, or unknown
// value still renders as unverified. Optional trust= is sent on the request.
// The server orders verified, then joined, then unverified, then by category,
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

const CONTROL = /[\u0000-\u001F\u007F]/

export const TRUSTS = ['verified', 'joined', 'unverified']

export const pageTitle = 'Offers'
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
export const joinedNote = 'Not open for publisher placement yet.'
export const programPageLabel = 'Program page'
export const quotedFromLabel = 'Quoted from the program page'
export const lastCheckedLabel = 'Last checked'
export const applyLabel = 'Apply on their page'
export const claimLabel = 'Is this yours? Claim it'
export const productPageLabel = 'Product page'
export const filterEmptyLine = 'Nothing in this list.'
export const seeAllLabel = 'See every offer'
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

export const staticShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:8px;top:-60px">Skip to content</a>
    <main id="main">
      <h1>${pageTitle}</h1>
      <p>${agentLine}</p>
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
    category: cleanText(raw.category),
    terms_rank: cleanText(raw.commission_text).toLowerCase() === 'terms on application' ? 1 : 0,
    last_checked: cleanText(raw.last_checked),
    source_url: trust === 'unverified' ? httpsUrl(raw.source_url) : null,
    commission_text: trust === 'unverified' ? cleanText(raw.commission_text) : '',
    commission_source_href: trust === 'unverified' ? source.href : null,
    commission_source_text: trust === 'unverified' ? source.text : '',
    apply_url: trust === 'unverified' ? httpsUrl(raw.apply_url) : null,
    website_url: trust === 'verified' ? httpsUrl(raw.website_url) : null,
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

export function sortOffers(offers) {
  return offers.slice().sort((a, b) => {
    const tier = TRUSTS.indexOf(a.listing_trust) - TRUSTS.indexOf(b.listing_trust)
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

export function renderedCopy(offers) {
  const lines = [
    pageTitle, agentLine, filterAll, filterVerified, filterJoined, filterPublic,
    loadingLine, errorLine, errorNext, retryLabel, emptyLine, emptyNext, makerCheckLabel,
    verifiedLabel, joinedLabel, unverifiedTag, joinedNote, programPageLabel, quotedFromLabel,
    lastCheckedLabel, applyLabel, claimLabel, productPageLabel, filterEmptyLine, seeAllLabel,
    loadMoreLabel, loadingMoreLabel, moreErrorLine, limitErrorLine, showingLine(100), endLine(100),
    staticShell,
  ]
  for (const offer of offers) {
    lines.push(offer.name, offer.tagline, offer.commission_text, offer.commission_source_text)
    if (offer.last_checked) lines.push(`${lastCheckedLabel} ${formatChecked(offer.last_checked)}`)
  }
  return lines.filter(Boolean).join('\n')
}
