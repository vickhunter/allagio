import { useEffect, useState } from 'react'
import { flushSync } from 'react-dom'
import { Page } from '@/site/Page'
import { signInHref, useSource } from '@/lib/source'
import { appendOffers, continueOffers, fetchOffer, fetchOfferPage, retryableOfferError, type OfferPageError } from '@/marketplace/catalog.mjs'
import { categories, categoryLabelOf } from '@/marketplace/categories.mjs'
import {
  agentLine, agentTakeCall, allCategoriesLabel, applyLabel, backToOffers, categoryLabel, claimLabel,
  clearFiltersHint, clearFiltersLabel, commissionLabel, commissionLine, cookieLabel, dayWindow,
  emptyFilterCopy, emptyLine, emptyNext, endLine, errorLine, errorNext, filterAll, filterJoined,
  filterPublic, filterVerified, formatChecked, howAgentHeading, howAgentNote, joinedLabel, joinedNote,
  lastCheckedLabel, limitErrorLine, loadingLine, loadingMoreLabel, loadMoreLabel, makerCheckLabel,
  makerHeading, makerListingTag, makerVerifyReturn, moreErrorLine, offerHref, offerIdFromPath, offerMissing, offersHomeHref,
  pageTitle, placementHistoryLine, productPageLabel, programPageLabel, quoteHeading, quotedFromLabel, refundLabel, retryLabel,
  searchButton, searchLabel, showingLine, termsHeading, trustFromSearch, unverifiedTag, verifiedLabel,
  type CatalogOffer, type ListingTrust,
} from '@/marketplace/trust.mjs'

type View = 'loading' | 'error' | 'empty' | 'ready'
type RelatedOffer = { offer: CatalogOffer; reason: string }

const filters: { trust: ListingTrust | null; label: string }[] = [
  { trust: null, label: filterAll },
  { trust: 'verified', label: filterVerified },
  { trust: 'joined', label: filterJoined },
  { trust: 'unverified', label: filterPublic },
]

function readFilters() {
  const params = new URLSearchParams(window.location.search)
  return {
    q: (params.get('q') || '').trim(),
    category: (params.get('category') || '').trim(),
    trust: trustFromSearch(window.location.search),
    related: params.get('related') === '1',
  }
}

function filterHref(trust: ListingTrust | null) {
  const params = new URLSearchParams(window.location.search)
  if (trust) params.set('trust', trust)
  else params.delete('trust')
  params.delete('cursor')
  const query = params.toString()
  return query ? `?${query}` : window.location.pathname
}

function TrustBadge({ trust, makerListing }: { trust: ListingTrust; makerListing: boolean }) {
  switch (trust) {
    case 'verified':
      return (
        <span className="inline-flex items-center gap-1.5 rounded-md bg-moss px-2 py-1 text-[13px] font-semibold text-white">
          <span aria-hidden="true">✓</span>
          {verifiedLabel}
        </span>
      )
    case 'joined':
      return (
        <span className="inline-flex items-center gap-1.5 rounded-md border-2 border-line-strong bg-s0 px-2 py-1 text-[13px] font-semibold text-t1">
          <span aria-hidden="true">↗</span>
          {joinedLabel}
        </span>
      )
    case 'unverified':
      return (
        <span className="inline-flex max-w-prose rounded-md border border-line bg-s0 px-2 py-1 text-[13px] font-medium leading-snug text-t2">
          {makerListing ? makerListingTag : unverifiedTag}
        </span>
      )
    default: {
      const never: never = trust
      return never
    }
  }
}

function Checked({ value }: { value: string }) {
  const label = formatChecked(value)
  if (!label) return null
  const dateTime = value.length === 10 ? `${value}T00:00:00Z` : value
  return <p className="text-sm text-t2">{lastCheckedLabel} <time dateTime={dateTime}>{label}</time></p>
}

function PlacementHistory({ history }: { history: CatalogOffer['placement_history'] }) {
  const label = placementHistoryLine(history)
  return label ? <p className="text-sm font-medium text-t2">{label}</p> : null
}

function OfferCard({ offer, source, primaryApply }: { offer: CatalogOffer; source: string; primaryApply: boolean }) {
  const claimHref = signInHref(makerVerifyReturn(offer.id), source)
  return (
    <div tabIndex={-1} data-offer-card data-offer-id={offer.id} data-trust={offer.listing_trust} className="flex grow flex-col gap-3 rounded-2xl border border-line bg-s1 p-5 text-t1">
      <div className="flex flex-col items-start gap-2">
        <h2 className="font-display text-lg font-semibold tracking-tight">
          <a data-offer-link href={offerHref(offer.id)} className="underline underline-offset-4">{offer.name}</a>
        </h2>
        <TrustBadge trust={offer.listing_trust} makerListing={offer.maker_listing} />
        <PlacementHistory history={offer.placement_history} />
      </div>
      {offer.tagline ? <p className="text-sm leading-relaxed text-t2">{offer.tagline}</p> : null}
      {offer.listing_trust === 'joined' ? <p className="text-sm leading-relaxed text-t1">{joinedNote}</p> : null}
      {offer.listing_trust === 'unverified' && offer.source_url ? (
        <p><a className="inline-flex min-h-11 items-center text-sm font-semibold underline underline-offset-4" href={offer.source_url}>{programPageLabel}</a></p>
      ) : null}
      {offer.listing_trust === 'unverified' && offer.commission_text ? (
        <blockquote className="rounded-md border border-line p-3">
          <p className="text-sm leading-relaxed text-t1">“{offer.commission_text}”</p>
          {offer.commission_source_href ? (
            <a className="mt-1 inline-flex min-h-11 items-center text-sm text-t2 underline underline-offset-4" href={offer.commission_source_href}>{quotedFromLabel}</a>
          ) : null}
          {offer.commission_source_text ? <p className="mt-1 text-sm text-t2">{offer.commission_source_text}</p> : null}
        </blockquote>
      ) : null}
      <Checked value={offer.last_checked} />
      {offer.listing_trust === 'verified' && offer.website_url ? (
        <a className="inline-flex min-h-11 items-center text-sm font-semibold underline underline-offset-4" href={offer.website_url}>{productPageLabel}</a>
      ) : null}
      {offer.listing_trust === 'unverified' ? (
        <div className="mt-auto flex flex-col items-start gap-1">
          {offer.apply_url ? (
            <a className="inline-flex min-h-11 items-center text-sm font-semibold underline underline-offset-4" href={offer.apply_url} {...(primaryApply ? { 'data-primary-action': true } : {})}>{applyLabel}</a>
          ) : null}
          {!offer.maker_listing ? (
            <a className="inline-flex min-h-11 items-center text-sm font-semibold underline underline-offset-4" href={claimHref} data-claim="1">{claimLabel}</a>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}

function Fact({ label, value }: { label: string; value: string }) {
  if (!value) return null
  return <p className="text-sm leading-relaxed text-t1"><span className="font-semibold">{label}. </span>{value}</p>
}

function OfferPage({ id }: { id: string }) {
  const source = useSource()
  const [view, setView] = useState<View>('loading')
  const [offer, setOffer] = useState<CatalogOffer | null>(null)
  const [tick, setTick] = useState(0)

  useEffect(() => {
    let gone = false
    setView('loading')
    fetchOffer(fetch, id)
      .then((row) => {
        if (gone) return
        setOffer(row)
        setView(row ? 'ready' : 'empty')
      })
      .catch(() => {
        if (!gone) setView('error')
      })
    return () => { gone = true }
  }, [id, tick])

  const commission = offer ? commissionLine(offer) : ''
  const cookie = offer ? dayWindow(offer.cookie_duration_days) : ''
  const refund = offer ? dayWindow(offer.refund_window_days) : ''
  const categoryName = offer ? categoryLabelOf(offer.category) : ''
  const showTerms = Boolean(offer && (commission || cookie || refund || offer.terms))
  const claimHref = offer ? signInHref(makerVerifyReturn(offer.id), source) : ''

  return (
    <Page page="marketplace">
      <div className="mx-auto max-w-6xl px-5 pb-16 pt-6" data-offer-page style={{ minWidth: 0 }}>
        <p><a className="inline-flex min-h-11 items-center text-sm font-semibold underline underline-offset-4" href={offersHomeHref()}>{backToOffers}</a></p>
        {view === 'loading' ? <p className="mt-4 text-t2" role="status">{loadingLine}</p> : null}
        {view === 'error' ? (
          <div className="mt-4 max-w-xl rounded-2xl border border-line bg-s1 p-5" role="alert">
            <p>{errorLine}</p>
            <p className="mt-2 text-sm leading-relaxed text-t2">{errorNext}</p>
            <button type="button" className="mt-3 inline-flex min-h-11 items-center rounded-xl bg-moss px-4 font-semibold text-white" onClick={() => setTick((value) => value + 1)}>{retryLabel}</button>
          </div>
        ) : null}
        {view === 'empty' ? (
          <div className="mt-4 max-w-xl rounded-2xl border border-line bg-s1 p-5" role="status">
            <p>{offerMissing}</p>
            <p className="mt-3"><a className="keycap" href={offersHomeHref()}><span>{backToOffers}</span></a></p>
          </div>
        ) : null}
        {view === 'ready' && offer ? (
          <article className="mt-4 max-w-3xl">
            <h1 className="h-display text-3xl sm:text-4xl">{offer.name}</h1>
            <div className="mt-3 flex flex-col items-start gap-2">
              <TrustBadge trust={offer.listing_trust} makerListing={offer.maker_listing} />
              <PlacementHistory history={offer.placement_history} />
            </div>
            {offer.maker ? <p className="mt-4 text-base leading-relaxed text-t1"><span className="font-semibold">{makerHeading}. </span>{offer.maker}</p> : null}
            {offer.tagline ? <p className="mt-2 max-w-3xl text-base leading-relaxed text-t2">{offer.tagline}</p> : null}
            {categoryName ? <p className="mt-2 text-sm text-t2">{categoryName}</p> : null}
            {showTerms ? (
              <section className="mt-6" aria-labelledby="terms-h">
                <h2 id="terms-h" className="font-display text-xl font-semibold">{termsHeading}</h2>
                <div className="mt-2 flex flex-col gap-2">
                  <Fact label={commissionLabel} value={commission} />
                  <Fact label={cookieLabel} value={cookie} />
                  <Fact label={refundLabel} value={refund} />
                  {offer.terms ? <p className="text-sm leading-relaxed text-t1">{offer.terms}</p> : null}
                </div>
              </section>
            ) : null}
            {offer.quote ? (
              <section className="mt-6" aria-labelledby="quote-h">
                <h2 id="quote-h" className="font-display text-xl font-semibold">{quoteHeading}</h2>
                <blockquote className="mt-2 rounded-md border border-line p-3">
                  <p className="text-sm leading-relaxed text-t1">“{offer.quote}”</p>
                  {offer.quote_href ? <a className="mt-1 inline-flex min-h-11 items-center text-sm text-t2 underline underline-offset-4" href={offer.quote_href}>{quotedFromLabel}</a> : null}
                  {offer.quote_text ? <p className="mt-1 text-sm text-t2">{offer.quote_text}</p> : null}
                </blockquote>
              </section>
            ) : null}
            <section className="mt-6" aria-labelledby="agent-h">
              <h2 id="agent-h" className="font-display text-xl font-semibold">{howAgentHeading}</h2>
              <pre data-agent-call className="mt-2 overflow-x-auto rounded-xl border border-line bg-s1 p-4 font-mono text-[13px] leading-relaxed text-t1" style={{ maxWidth: '100%' }}>{agentTakeCall(offer.id)}</pre>
              <p className="mt-2 text-sm leading-relaxed text-t2">{howAgentNote}</p>
            </section>
            {offer.listing_trust === 'unverified' && offer.apply_url ? (
              <p className="mt-4"><a className="inline-flex min-h-11 items-center text-sm font-semibold underline underline-offset-4" href={offer.apply_url}>{applyLabel}</a></p>
            ) : null}
            {offer.listing_trust === 'verified' && offer.website_url ? (
              <p className="mt-4"><a className="inline-flex min-h-11 items-center text-sm font-semibold underline underline-offset-4" href={offer.website_url}>{productPageLabel}</a></p>
            ) : null}
            {offer.listing_trust === 'unverified' && !offer.maker_listing ? (
              <p className="mt-2"><a className="inline-flex min-h-11 items-center text-sm font-semibold underline underline-offset-4" href={claimHref} data-claim="1">{claimLabel}</a></p>
            ) : null}
          </article>
        ) : null}
      </div>
    </Page>
  )
}

type More = { phase: 'idle' | 'loading' | 'error'; error: OfferPageError | null; retry: boolean; cursor: string | null }

const idleMore: More = { phase: 'idle', error: null, retry: false, cursor: null }

function OfferList() {
  const source = useSource()
  const [view, setView] = useState<View>('loading')
  const [offers, setOffers] = useState<CatalogOffer[]>([])
  const [relatedOffers, setRelatedOffers] = useState<RelatedOffer[]>([])
  const [nextCursor, setNextCursor] = useState<string | null>(null)
  const [loadError, setLoadError] = useState<OfferPageError | null>(null)
  const [more, setMore] = useState<More>(idleMore)
  const [tick, setTick] = useState(0)
  const { q, category, trust: requested, related } = readFilters()
  const relatedParams = new URLSearchParams(window.location.search)
  relatedParams.set('related', '1')
  relatedParams.delete('cursor')

  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      if (event.key !== '/' || event.metaKey || event.ctrlKey || event.altKey || event.repeat) return
      const target = event.target
      if (target instanceof HTMLElement) {
        const tag = target.tagName
        if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable) return
      }
      event.preventDefault()
      document.getElementById('offer-search')?.focus()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  useEffect(() => {
    let gone = false
    setView('loading')
    setMore(idleMore)
    setNextCursor(null)
    fetchOfferPage()
      .then((page) => {
        if (gone) return
        const active = readFilters()
        const filtering = Boolean(active.q || active.category || active.trust)
        setOffers(page.offers)
        setRelatedOffers(page.relatedOffers ?? [])
        setNextCursor(page.nextCursor)
        setLoadError(null)
        setView(page.offers.length || filtering ? 'ready' : 'empty')
      })
      .catch((error: OfferPageError) => {
        if (!gone) {
          setLoadError(error)
          setView('error')
        }
      })
    return () => { gone = true }
  }, [tick])

  function takePage(cursor: string | null) {
    const y = window.scrollY
    setMore({ phase: 'loading', error: null, retry: false, cursor })
    continueOffers(fetch, window.location.search, cursor)
      .then((result) => {
        let focusId: string | null = null
        flushSync(() => {
          if (result.kind === 'page') {
            if (result.restarted) {
              setOffers(result.page.offers)
              setRelatedOffers(result.page.relatedOffers ?? [])
              focusId = result.page.offers[0]?.id ?? null
            } else {
              setOffers((current) => {
                const next = appendOffers(current, result.page.offers)
                focusId = next.added[0]?.id ?? null
                return next.offers
              })
            }
            setNextCursor(result.page.nextCursor)
            setMore(idleMore)
            return
          }
          if (result.restarted) setNextCursor(null)
          setMore({
            phase: 'error',
            error: result.error,
            retry: retryableOfferError(result.error),
            cursor: result.restarted ? null : cursor,
          })
        })
        window.scrollTo(0, y)
        if (!focusId) return
        const node = document.querySelector(`[data-offer-id="${CSS.escape(focusId)}"]`)
        if (node instanceof HTMLElement) node.focus({ preventScroll: true })
      })
  }

  const active = requested
  let primaryAssigned = false
  const filtering = Boolean(q || category || requested)

  return (
    <Page page="marketplace">
      <div className="mx-auto max-w-6xl px-5 pb-16 pt-6" data-market style={{ minWidth: 0 }}>
        <h1 id="offers-h" className="h-display text-3xl sm:text-4xl">{pageTitle}</h1>
        <p data-agent-line className="mt-2 max-w-3xl text-base leading-relaxed text-t2">{agentLine}</p>
        <form method="get" role="search" className="mt-4 grid gap-2 lg:grid-cols-3" data-offer-search>
          <label className="flex flex-col gap-1 text-sm font-semibold text-t1">
            {searchLabel}
            <input id="offer-search" name="q" type="search" defaultValue={q} className="min-h-11 rounded-xl border border-line bg-s0 px-3 font-normal text-t1" />
          </label>
          <label className="flex flex-col gap-1 text-sm font-semibold text-t1">
            {categoryLabel}
            <select id="offer-category" name="category" defaultValue={category} className="min-h-11 rounded-xl border border-line bg-s0 px-3 font-normal text-t1">
              <option value="">{allCategoriesLabel}</option>
              {categories.map((item) => <option key={item.slug} value={item.slug}>{item.label}</option>)}
            </select>
          </label>
          <div className="flex items-end">
            {requested ? <input type="hidden" name="trust" value={requested} /> : null}
            <button type="submit" className="keycap"><span>{searchButton}</span></button>
          </div>
        </form>
        <nav aria-label="Trust" className="mt-4 flex flex-nowrap gap-2 overflow-x-auto">
          {filters.map((filter) => {
            const current = active === filter.trust
            return (
              <a key={filter.label} href={filterHref(filter.trust)} aria-current={current ? 'true' : undefined}
                className={`inline-flex min-h-11 shrink-0 items-center rounded-full px-3 text-sm ${current ? 'bg-s2 font-semibold text-t1' : 'text-t1 hover:bg-s2'}`}>{filter.label}</a>
            )
          })}
        </nav>
        {view === 'loading' ? <p className="mt-4 text-t2" role="status">{loadingLine}</p> : null}
        {view === 'error' ? (
          <div className="mt-4 max-w-xl rounded-2xl border border-line bg-s1 p-5" role="alert">
            <p>{errorLine}</p>
            <p className="mt-2 text-sm leading-relaxed text-t2">{errorNext}</p>
            {retryableOfferError(loadError) ? <button type="button" className="mt-3 inline-flex min-h-11 items-center rounded-xl bg-moss px-4 font-semibold text-white" data-primary-action onClick={() => setTick((value) => value + 1)}>{retryLabel}</button> : null}
          </div>
        ) : null}
        {view === 'empty' ? (
          <div className="mt-4 max-w-xl rounded-2xl border border-line bg-s1 p-5" role="status">
            <p>{emptyLine}</p>
            <p className="mt-2 text-sm leading-relaxed text-t2">{emptyNext}</p>
            <a className="mt-3 inline-flex min-h-11 items-center rounded-xl bg-moss px-4 font-semibold text-white" data-primary-action href={signInHref('/owner/products', source)}>{makerCheckLabel}</a>
          </div>
        ) : null}
        {view === 'ready' && offers.length === 0 && filtering ? (
          <div className="mt-4 max-w-xl rounded-2xl border border-line bg-s1 p-5" role="status" data-empty-filters>
            <p>{emptyFilterCopy({ q, category, trust: requested })}</p>
            <p className="mt-2 text-sm leading-relaxed text-t2">{clearFiltersHint}</p>
            <p className="mt-3"><a className="keycap" href={window.location.pathname}><span>{clearFiltersLabel}</span></a></p>
          </div>
        ) : null}
        {view === 'ready' && offers.length > 0 ? (
          <ul className="mt-4 grid gap-3 lg:grid-cols-3">
            {offers.map((offer) => {
              const primaryApply = offer.listing_trust === 'unverified' && Boolean(offer.apply_url) && !primaryAssigned
              if (primaryApply) primaryAssigned = true
              return <li key={offer.id} className="flex flex-col"><OfferCard offer={offer} source={source} primaryApply={primaryApply} /></li>
            })}
          </ul>
        ) : null}
        {view === 'ready' && offers.length > 0 ? (
          <div className="mt-6 flex flex-col items-start gap-3">
            <p aria-live="polite" className="text-sm text-t2">{showingLine(offers.length)}</p>
            {nextCursor && more.phase !== 'error' ? (
              <button type="button" className="keycap" data-load-more disabled={more.phase === 'loading'} onClick={() => takePage(nextCursor)}>
                <span>{more.phase === 'loading' ? loadingMoreLabel : loadMoreLabel}</span>
              </button>
            ) : null}
            {!nextCursor && more.phase !== 'error' ? <p className="text-sm text-t2">{endLine(offers.length)}</p> : null}
            {more.phase === 'error' ? (
              <div role="alert" className="flex flex-wrap items-center gap-3">
                <p className="text-sm text-t1">{more.error && more.error.code === 'limit_invalid' ? limitErrorLine : moreErrorLine}</p>
                {more.retry ? <button type="button" className="inline-flex min-h-11 items-center font-semibold underline underline-offset-4" onClick={() => takePage(more.cursor)}>{retryLabel}</button> : null}
              </div>
            ) : null}
          </div>
        ) : null}
        {view === 'ready' && Boolean(q || category) && !related ? (
          <p className="mt-6"><a className="keycap" href={`?${relatedParams}`}><span>Explore related categories</span></a></p>
        ) : null}
        {view === 'ready' && Boolean(q || category) && related && relatedOffers.length === 0 ? (
          <p className="mt-6 text-t2" role="status">No related offers found.</p>
        ) : null}
        {view === 'ready' && relatedOffers.length > 0 ? (
          <section className="mt-8 border-t border-line pt-6" aria-labelledby="related-offers-h">
            <h2 id="related-offers-h" className="h-display text-2xl">Related offers</h2>
            <ul className="mt-4 grid gap-3 lg:grid-cols-3">
              {relatedOffers.map(({ offer, reason }) => (
                <li key={offer.id} className="flex flex-col gap-2">
                  <p className="text-sm font-semibold text-t2">{reason}</p>
                  <OfferCard offer={offer} source={source} primaryApply={false} />
                </li>
              ))}
            </ul>
          </section>
        ) : null}
      </div>
    </Page>
  )
}

export function App() {
  const id = offerIdFromPath(window.location.pathname)
  if (id) return <OfferPage id={id} />
  return <OfferList />
}
