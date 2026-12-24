import { useEffect, useState } from 'react'
import { flushSync } from 'react-dom'
import { appendOffers, continueOffers, fetchOfferPage, retryableOfferError, type OfferPageError } from '@/marketplace/catalog.mjs'
import { trustFromSearch, type CatalogOffer } from '@/marketplace/trust.mjs'

export type RelatedOffer = { offer: CatalogOffer; reason: string }

type ShelfView = 'loading' | 'error' | 'empty' | 'ready'
type NextPage = { phase: 'idle' | 'loading' | 'error'; error: OfferPageError | null; retry: boolean; cursor: string | null }

const idlePage: NextPage = { phase: 'idle', error: null, retry: false, cursor: null }

export function readFilters() {
  const params = new URLSearchParams(window.location.search)
  return {
    q: (params.get('q') || '').trim(),
    category: (params.get('category') || '').trim(),
    trust: trustFromSearch(window.location.search),
    related: params.get('related') === '1',
  }
}

export function isFiltering({ q, category, trust }: ReturnType<typeof readFilters>) {
  return Boolean(q || category || trust)
}

function focusOffer(id: string) {
  const card = document.querySelector(`[data-offer-id="${CSS.escape(id)}"]`)
  if (card instanceof HTMLElement) card.focus({ preventScroll: true })
}

export function useOfferShelf() {
  const [view, setView] = useState<ShelfView>('loading')
  const [offers, setOffers] = useState<CatalogOffer[]>([])
  const [relatedOffers, setRelatedOffers] = useState<RelatedOffer[]>([])
  const [nextCursor, setNextCursor] = useState<string | null>(null)
  const [loadError, setLoadError] = useState<OfferPageError | null>(null)
  const [nextPage, setNextPage] = useState<NextPage>(idlePage)
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    let gone = false
    fetchOfferPage().then(
      (page) => {
        if (gone) return
        setOffers(page.offers)
        setRelatedOffers(page.relatedOffers ?? [])
        setNextCursor(page.nextCursor)
        setLoadError(null)
        setView(page.offers.length || isFiltering(readFilters()) ? 'ready' : 'empty')
      },
      (error: OfferPageError) => {
        if (gone) return
        setLoadError(error)
        setView('error')
      },
    )
    return () => { gone = true }
  }, [attempt])

  function reload() {
    setView('loading')
    setNextPage(idlePage)
    setNextCursor(null)
    setAttempt((value) => value + 1)
  }

  async function loadMore(cursor: string | null) {
    const scrollTop = window.scrollY
    setNextPage({ phase: 'loading', error: null, retry: false, cursor })
    const result = await continueOffers(fetch, window.location.search, cursor)

    if (result.kind !== 'page') {
      if (result.restarted) setNextCursor(null)
      setNextPage({
        phase: 'error',
        error: result.error,
        retry: retryableOfferError(result.error),
        cursor: result.restarted ? null : cursor,
      })
      return
    }

    const { page, restarted } = result
    const appended = restarted ? { offers: page.offers, added: page.offers } : appendOffers(offers, page.offers)
    flushSync(() => {
      setOffers(appended.offers)
      if (restarted) setRelatedOffers(page.relatedOffers ?? [])
      setNextCursor(page.nextCursor)
      setNextPage(idlePage)
    })
    window.scrollTo(0, scrollTop)
    if (appended.added[0]) focusOffer(appended.added[0].id)
  }

  return { view, offers, relatedOffers, nextCursor, loadError, nextPage, reload, loadMore }
}
