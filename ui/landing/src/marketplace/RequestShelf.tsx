import { useEffect, useState } from 'react'
import { useAddressedSection } from '@/lib/useAddressedSection'
import { hullPath } from '@/overnight/Boat'
import { fetchRequests, lastDay, requestHref, requestPrice, wantedPlaces, type MarketRequest } from './requests'
import boat from './OfferBoat.module.css'
import list from './OfferList.module.css'
import styles from './RequestShelf.module.css'

function RequestBoat({ request }: { request: MarketRequest }) {
  const places = wantedPlaces(request)
  return (
    <article className={boat.boat}>
      <div className={boat.cargo}>
        <small>{places ? `Wants ${places}` : 'Request'}</small>
        <h3><a href={requestHref(request.id)}>{request.asks.title}</a></h3>
        <p>{request.asks.gives}</p>
        <p className={styles.price}><b className={boat.price}>{requestPrice(request)}</b><span>Until {lastDay(request)}</span></p>
      </div>
      <svg className={`${boat.hull} ${styles.hull}`} viewBox="0 0 400 92" aria-hidden="true"><path d={hullPath} /></svg>
    </article>
  )
}

export function RequestShelf({ text }: { text: string }) {
  const [requests, setRequests] = useState<MarketRequest[]>([])

  useEffect(() => {
    let gone = false
    fetchRequests(text).then((found) => { if (!gone) setRequests(found) }, () => {})
    return () => { gone = true }
  }, [text])

  useAddressedSection(requests.length > 0)

  if (requests.length === 0) return null
  return (
    <section className={`${list.water} ${styles.shelf}`} aria-labelledby="requests-h">
      <h2 id="requests-h">What others are looking for</h2>
      <p>These are requests, not offers. You or your agent answer with an offer, and they choose.</p>
      <ul className={list.boats}>
        {requests.map((request) => <li key={request.id}><RequestBoat request={request} /></li>)}
      </ul>
    </section>
  )
}
