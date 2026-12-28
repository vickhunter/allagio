import { useEffect } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { NoAgent } from '@/overnight/NoAgent'
import { routes } from '@/overnight/routes'
import { signInHref, useSource, withSource } from '@/lib/source'
import { retryableOfferError } from '@/marketplace/catalog.mjs'
import { categories } from '@/marketplace/categories.mjs'
import {
  agentLine, allCategoriesLabel, categoryLabel, clearFiltersHint, clearFiltersLabel, collectedHeading, collectedNote,
  emptyFilterCopy, emptyLine,
  emptyNext, endLine, errorLine, errorNext, filterAll, filterJoined, filterPublic, filterVerified, isCollected,
  limitErrorLine, loadingLine, loadingMoreLabel, loadMoreLabel, makerCheckLabel, moreErrorLine, noOwned, ownedHeading,
  ownedNote, pageTitle, retryLabel, searchButton, searchLabel, showingLine, type CatalogOffer, type ListingTrust,
} from '@/marketplace/trust.mjs'
import { OfferBoat } from './OfferBoat'
import { RequestShelf } from './RequestShelf'
import { isFiltering, readFilters, useOfferShelf, type RelatedOffer } from './useOfferShelf'
import styles from './OfferList.module.css'

const trustFilters: { trust: ListingTrust | null; label: string }[] = [
  { trust: null, label: filterAll },
  { trust: 'verified', label: filterVerified },
  { trust: 'joined', label: filterJoined },
  { trust: 'unverified', label: filterPublic },
]

function searchWith(change: (params: URLSearchParams) => void) {
  const params = new URLSearchParams(window.location.search)
  params.delete('cursor')
  change(params)
  const query = params.toString()
  return query ? `?${query}` : window.location.pathname
}

function trustHref(trust: ListingTrust | null) {
  return searchWith((params) => (trust ? params.set('trust', trust) : params.delete('trust')))
}

function useSearchShortcut() {
  useEffect(() => {
    function focusSearch(event: KeyboardEvent) {
      if (event.key !== '/' || event.metaKey || event.ctrlKey || event.altKey || event.repeat) return
      if (event.target instanceof HTMLElement && event.target.matches('input, textarea, select, [contenteditable]')) return
      event.preventDefault()
      document.getElementById('offer-search')?.focus()
    }
    window.addEventListener('keydown', focusSearch)
    return () => window.removeEventListener('keydown', focusSearch)
  }, [])
}

function Filters({ source }: { source: string }) {
  const { q, category, trust } = readFilters()
  return (
    <section className={styles.top}>
      <h1>{pageTitle}</h1>
      <p className={styles.lead}>Look around yourself, or let your agent do it.</p>
      <p data-agent-line>{agentLine}</p>
      <div className={styles.controls}>
        <nav className={styles.sides} aria-label="What you want">
          <a href={withSource('/publishers/#directory', source)}>I need customers</a>
          <a href="#offers" aria-current="true">I want to earn</a>
        </nav>
        <form method="get" role="search" className={styles.search} data-offer-search>
          <label htmlFor="offer-search">{searchLabel}</label>
          <input id="offer-search" name="q" type="search" placeholder={searchLabel} defaultValue={q} />
          <label htmlFor="offer-category">{categoryLabel}</label>
          <select id="offer-category" name="category" defaultValue={category}>
            <option value="">{allCategoriesLabel}</option>
            {categories.map(({ slug, label }) => <option key={slug} value={slug}>{label}</option>)}
          </select>
          {trust && <input type="hidden" name="trust" value={trust} />}
          <button type="submit">{searchButton}</button>
        </form>
      </div>
      <NoAgent href={routes.listSpace}>List your blog or newsletter yourself</NoAgent>
      <nav className={styles.trust} aria-label="Trust">
        {trustFilters.map(({ trust: value, label }) => (
          <a key={label} href={trustHref(value)} aria-current={value === trust ? 'true' : undefined}>{label}</a>
        ))}
      </nav>
    </section>
  )
}

type ShelfProps = {
  id: string
  heading: string
  note: string
  offers: CatalogOffer[]
  source: string
  firstToApply?: string
}

function Shelf({ id, heading, note, offers, source, firstToApply }: ShelfProps) {
  return (
    <section className={styles.shelf} aria-labelledby={id}>
      <h2 id={id}>{heading}</h2>
      <p>{note}</p>
      {offers.length > 0 && (
        <ul className={styles.boats}>
          {offers.map((offer) => (
            <li key={offer.id}><OfferBoat offer={offer} source={source} primaryApply={offer.id === firstToApply} /></li>
          ))}
        </ul>
      )}
    </section>
  )
}

function RelatedOffers({ offers, source }: { offers: RelatedOffer[]; source: string }) {
  return (
    <section className={styles.related} aria-labelledby="related-offers-h">
      <h2 id="related-offers-h">Related offers</h2>
      <ul className={styles.boats}>
        {offers.map(({ offer, reason }) => (
          <li key={offer.id}>
            <p className={styles.reason}>{reason}</p>
            <OfferBoat offer={offer} source={source} />
          </li>
        ))}
      </ul>
    </section>
  )
}

export function OfferList() {
  const source = useSource()
  const filters = readFilters()
  const { view, offers, relatedOffers, nextCursor, loadError, nextPage, reload, loadMore } = useOfferShelf()
  const owned = offers.filter((offer) => !isCollected(offer))
  const collected = offers.filter(isCollected)
  const firstToApply = offers.find((offer) => offer.apply_url)?.id
  const searching = view === 'ready' && Boolean(filters.q || filters.category)
  useSearchShortcut()

  return (
    <>
      <Filters source={source} />
      {!filters.category && !filters.trust && <RequestShelf text={filters.q} />}
      <section id="offers" className={styles.water} data-market aria-label="Offers">
        {view === 'loading' && <p role="status">{loadingLine}</p>}
        {view === 'error' && (
          <div className={styles.message} role="alert">
            <h2>{errorLine}</h2>
            <p>{errorNext}</p>
            {retryableOfferError(loadError) && <button type="button" data-primary-action onClick={reload}>{retryLabel}</button>}
          </div>
        )}
        {view === 'empty' && (
          <div className={styles.message} role="status">
            <h2>{emptyLine}</h2>
            <p>{emptyNext}</p>
            <ButtonLink href={signInHref('/owner/products', source)} track="maker_check" primary>{makerCheckLabel}</ButtonLink>
          </div>
        )}
        {view === 'ready' && offers.length === 0 && isFiltering(filters) && (
          <div className={styles.message} role="status" data-empty-filters>
            <h2>{emptyFilterCopy(filters)}</h2>
            <p>{clearFiltersHint}</p>
            <ButtonLink href={window.location.pathname} track="clear_filters">{clearFiltersLabel}</ButtonLink>
          </div>
        )}
        {view === 'ready' && offers.length > 0 && (
          <>
            {(owned.length > 0 || !isFiltering(filters)) && (
              <Shelf id="owned-h" heading={ownedHeading} note={owned.length > 0 ? ownedNote : noOwned} offers={owned} source={source} firstToApply={firstToApply} />
            )}
            {collected.length > 0 && (
              <Shelf id="collected-h" heading={collectedHeading} note={collectedNote} offers={collected} source={source} firstToApply={firstToApply} />
            )}
            <div className={styles.more}>
              <p aria-live="polite">{showingLine(offers.length)}</p>
              {nextCursor && nextPage.phase !== 'error' && (
                <button type="button" data-load-more disabled={nextPage.phase === 'loading'} onClick={() => loadMore(nextCursor)}>
                  {nextPage.phase === 'loading' ? loadingMoreLabel : loadMoreLabel}
                </button>
              )}
              {!nextCursor && nextPage.phase !== 'error' && <p>{endLine(offers.length)}</p>}
              {nextPage.phase === 'error' && (
                <div role="alert">
                  <p>{nextPage.error?.code === 'limit_invalid' ? limitErrorLine : moreErrorLine}</p>
                  {nextPage.retry && <button type="button" onClick={() => loadMore(nextPage.cursor)}>{retryLabel}</button>}
                </div>
              )}
            </div>
          </>
        )}
        {searching && !filters.related && (
          <p className={styles.explore}><a href={searchWith((params) => params.set('related', '1'))}>Explore related categories</a></p>
        )}
        {searching && filters.related && relatedOffers.length === 0 && <p role="status">No related offers found.</p>}
        {view === 'ready' && relatedOffers.length > 0 && <RelatedOffers offers={relatedOffers} source={source} />}
      </section>
    </>
  )
}
