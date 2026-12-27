import { useEffect, useState } from 'react'
import { exampleDeals, fetchRecentDeals, type DealSummary } from './deals'

type RecentDeals = { status: 'loading' | 'ready' | 'unavailable'; deals: DealSummary[] }

const notes = {
  loading: 'Simulated, to show how it will look.',
  empty: 'Simulated, to show how it will look. There are no real deals to show right now.',
  unavailable: 'Simulated, to show how it will look. The real deals could not be loaded.',
  live: 'The latest deals on Allagio. When there is a price, the two sides pay each other directly.',
}

export function useRecentDeals() {
  const [recent, setRecent] = useState<RecentDeals>({ status: 'loading', deals: [] })

  useEffect(() => {
    const request = new AbortController()
    fetchRecentDeals(request.signal).then(
      (deals) => setRecent({ status: 'ready', deals }),
      () => { if (!request.signal.aborted) setRecent({ status: 'unavailable', deals: [] }) },
    )
    return () => request.abort()
  }, [])

  if (recent.deals.length > 0) return { deals: recent.deals, note: notes.live }
  return { deals: exampleDeals, note: notes[recent.status === 'ready' ? 'empty' : recent.status] }
}
