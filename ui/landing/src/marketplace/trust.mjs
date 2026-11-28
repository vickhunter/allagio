// Catalog adapter for the public offer shelf (GET /v1/offers).
//
// D-156 (not in this branch) is assumed to add these fields on each object
// in `{offers:[]}`:
//   listing_trust: "verified" | "joined" | "unverified"
//   last_checked: RFC3339 or YYYY-MM-DD
//   source_url, commission_text, commission_source, apply_url
//     — present for unverified rows. commission_text is quoted verbatim.
//     commission_source is an https URL or a short plain citation.
// A row that omits listing_trust is a maker listing already on the feed, so
// the tier is verified. Any other listing_trust value is dropped.
// The `trust` query is applied here. The page does not call a second endpoint.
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
export const joinedLabel = 'Joined'
export const unverifiedTag = 'Listed by Allagio from public program info. Not a partner of Allagio.'
export const joinedNote = "In this version, place this only on Victor's own properties."
export const programPageLabel = 'Program page'
export const quotedFromLabel = 'Quoted from the program page'
export const lastCheckedLabel = 'Last checked'
export const applyLabel = 'Apply on their page'
export const claimLabel = 'Is this yours? Claim it'
export const productPageLabel = 'Product page'
export const filterEmptyLine = 'Nothing in this list.'
export const seeAllLabel = 'See every offer'

export const staticShell = `<div id="static-landing">
    <a class="skip" href="#main" style="position:absolute;left:-999px">Skip to content</a>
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
  let trust = raw.listing_trust
  if (trust == null || trust === '') trust = 'verified'
  if (!TRUSTS.includes(trust)) return null
  const source = citation(raw.commission_source)
  return {
    id,
    name,
    tagline: cleanText(raw.product_tagline),
    listing_trust: trust,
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
    return checkedTime(b) - checkedTime(a)
  })
}

export function trustFromSearch(search) {
  const value = new URLSearchParams(search || '').get('trust')
  return TRUSTS.includes(value) ? value : null
}

// An empty verified tier is omitted. A verified filter with no rows falls
// through to joined and unverified. Other empty filters stay empty.
export function visibleOffers(offers, trust) {
  const sorted = sortOffers(offers)
  if (!trust) return sorted
  const picked = sorted.filter((offer) => offer.listing_trust === trust)
  if (trust === 'verified' && picked.length === 0) {
    return sorted.filter((offer) => offer.listing_trust !== 'verified')
  }
  return picked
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
    staticShell,
  ]
  for (const offer of offers) {
    lines.push(offer.name, offer.tagline, offer.commission_text, offer.commission_source_text)
    if (offer.last_checked) lines.push(`${lastCheckedLabel} ${formatChecked(offer.last_checked)}`)
  }
  return lines.filter(Boolean).join('\n')
}
