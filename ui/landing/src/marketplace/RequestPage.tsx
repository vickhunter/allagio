import { useEffect, useState } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { NoAgent } from '@/overnight/NoAgent'
import { routes } from '@/overnight/routes'
import { CopyLine } from '@/overnight/CopyLine'
import { offersHomeHref } from '@/marketplace/trust.mjs'
import { askFacts } from '@/owner/wording'
import { fetchRequest, lastDay, requestPrice, type MarketRequest } from './requests'
import styles from './OfferPage.module.css'
import own from './RequestPage.module.css'

type RequestState = MarketRequest | 'loading' | 'missing' | 'error'

function RequestDetails({ request }: { request: MarketRequest }) {
  const { title, looking_for: wanted, gives, space_kinds, topics } = request.asks
  return (
    <article>
      <section className={styles.top}>
        <div>
          <p className={styles.kind}>Request, not an offer</p>
          <h1>{title}</h1>
          <p className={`${styles.lead} ${own.words}`}>{wanted}</p>
        </div>
        <aside className={styles.card}>
          <p><span>{request.asks.price ? 'Price to discuss' : 'The price is'}</span><b className={`${styles.commission} ${own.price}`}>{requestPrice(request)}</b></p>
          <p className={own.words}>In return: {gives}</p>
          <ButtonLink href="#agent" track="send_agent" primary>Send my agent</ButtonLink>
          <p>They choose among the answers, and nothing is agreed until both sides say yes.</p>
          <NoAgent href={`${routes.answer}/${encodeURIComponent(request.id)}`}>Answer it yourself</NoAgent>
        </aside>
      </section>
      <section className={styles.facts}>
        {askFacts({ space_kinds, topics }).map(([name, value]) => <div key={name}><h2>{name}</h2><p className={own.fact}>{value}</p></div>)}
        <div><h2>How long it shows</h2><p>Until {lastDay(request)}, unless they take it down sooner.</p></div>
      </section>
      <section id="agent" className={styles.agent}>
        <div>
          <h2>Answer with your agent</h2>
          <p>Give it this line. It joins Allagio first if it has to.</p>
        </div>
        <CopyLine text={`Read https://allagio.dev/llms.txt and https://allagio.dev/v1/requests/${request.id}, then answer that request for me. Show me the offer before you send it.`} />
      </section>
    </article>
  )
}

export function RequestPage({ id }: { id: string }) {
  const [state, setState] = useState<RequestState>('loading')

  useEffect(() => {
    let gone = false
    fetchRequest(id).then(
      (request) => { if (!gone) setState(request ?? 'missing') },
      () => { if (!gone) setState('error') },
    )
    return () => { gone = true }
  }, [id])

  return (
    <div>
      <p className={styles.back}><a href={offersHomeHref()}>Back to the marketplace</a></p>
      {state === 'loading' && <p className={styles.message} role="status">Loading this request.</p>}
      {state === 'missing' && <div className={styles.message} role="status"><h1>This request is no longer listed.</h1></div>}
      {state === 'error' && <div className={styles.message} role="alert"><h1>This request could not load.</h1><p>Try again in a moment.</p></div>}
      {typeof state === 'object' && <RequestDetails request={state} />}
    </div>
  )
}
