import { useEffect, useState } from 'react'
import { flushSync } from 'react-dom'
import { Page } from '@/site/Page'
import { signInHref, useSource } from '@/lib/source'
import { appendOffers, continueOffers, fetchOfferPage, retryableOfferError, type OfferPageError } from '@/marketplace/catalog.mjs'
import {
  agentLine, applyLabel, claimLabel, emptyLine, emptyNext, endLine, errorLine, errorNext,
  filterAll, filterEmptyLine, filterJoined, filterPublic, filterVerified,
  formatChecked, joinedLabel, joinedNote, lastCheckedLabel, limitErrorLine, loadingLine, loadingMoreLabel, loadMoreLabel, makerCheckLabel,
  makerVerifyReturn, moreErrorLine, pageTitle, productPageLabel, programPageLabel, quotedFromLabel,
  retryLabel, seeAllLabel, showingLine, trustFromSearch, unverifiedTag, verifiedLabel,
  type CatalogOffer, type ListingTrust,
} from '@/marketplace/trust.mjs'

type View = 'loading' | 'error' | 'empty' | 'ready'

const filters: { trust: ListingTrust | null; label: string }[] = [
  { trust: null, label: filterAll },
  { trust: 'verified', label: filterVerified },
  { trust: 'joined', label: filterJoined },
  { trust: 'unverified', label: filterPublic },
]

function filterHref(trust: ListingTrust | null) {
  const params = new URLSearchParams(window.location.search)
  if (trust) params.set('trust', trust)
  else params.delete('trust')
  const query = params.toString()
  return query ? `?${query}` : window.location.pathname
}

function TrustBadge({ trust }: { trust: ListingTrust }) {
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
          {unverifiedTag}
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

function OfferCard({ offer, source, primaryApply }: { offer: CatalogOffer; source: string; primaryApply: boolean }) {
  const claimHref = signInHref(makerVerifyReturn(offer.id), source)
  return (
    <div tabIndex={-1} data-offer-card data-offer-id={offer.id} data-trust={offer.listing_trust} className="flex h-full flex-col gap-3 rounded-2xl border border-line bg-s1 p-5 text-t1">
      <div className="flex flex-col items-start gap-2">
        <h2 className="font-display text-lg font-semibold tracking-tight">{offer.name}</h2>
        <TrustBadge trust={offer.listing_trust} />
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
          <a className="inline-flex min-h-11 items-center text-sm font-semibold underline underline-offset-4" href={claimHref} data-claim="1">{claimLabel}</a>
        </div>
      ) : null}
    </div>
  )
}

type More = { phase: 'idle' | 'loading' | 'error'; error: OfferPageError | null; retry: boolean; cursor: string | null }

const idleMore: More = { phase: 'idle', error: null, retry: false, cursor: null }

export function App() {
  const source = useSource()
  const [view, setView] = useState<View>('loading')
  const [offers, setOffers] = useState<CatalogOffer[]>([])
  const [nextCursor, setNextCursor] = useState<string | null>(null)
  const [loadError, setLoadError] = useState<OfferPageError | null>(null)
  const [more, setMore] = useState<More>(idleMore)
  const [tick, setTick] = useState(0)
  const requested = trustFromSearch(window.location.search)

  useEffect(() => {
    let gone = false
    setView('loading')
    setMore(idleMore)
    setNextCursor(null)
    fetchOfferPage()
      .then((page) => {
        if (gone) return
        setOffers(page.offers)
        setNextCursor(page.nextCursor)
        setLoadError(null)
        setView(page.offers.length || trustFromSearch(window.location.search) ? 'ready' : 'empty')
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

  return (
    <Page page="marketplace">
      <div className="mx-auto max-w-6xl px-5 pb-16 pt-6">
        <h1 id="offers-h" className="h-display text-3xl sm:text-4xl">{pageTitle}</h1>
        <p data-agent-line className="mt-2 max-w-3xl text-base leading-relaxed text-t2">{agentLine}</p>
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
        {view === 'ready' && offers.length === 0 ? (
          <div className="mt-4 max-w-xl" role="status">
            <p>{filterEmptyLine}</p>
            <a className="mt-2 inline-flex min-h-11 items-center font-semibold underline underline-offset-4" href={filterHref(null)}>{seeAllLabel}</a>
          </div>
        ) : null}
        {view === 'ready' && offers.length > 0 ? (
          <ul className="mt-4 grid gap-3 lg:grid-cols-3">
            {offers.map((offer) => {
              const primaryApply = offer.listing_trust === 'unverified' && Boolean(offer.apply_url) && !primaryAssigned
              if (primaryApply) primaryAssigned = true
              return <li key={offer.id}><OfferCard offer={offer} source={source} primaryApply={primaryApply} /></li>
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
      </div>
    </Page>
  )
}
