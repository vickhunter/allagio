import { useEffect, useState } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { CopyLine } from '@/overnight/CopyLine'
import { signInHref, useSource } from '@/lib/source'
import { fetchOffer } from '@/marketplace/catalog.mjs'
import { categoryLabelOf } from '@/marketplace/categories.mjs'
import {
  agentTakeCall, applyLabel, backToOffers, claimLabel, commissionLabel, commissionLine, cookieLabel, dayWindow,
  errorLine, errorNext, howAgentHeading, howAgentNote, loadingLine, makerHeading, makerVerifyReturn, offerMissing,
  offersHomeHref, placementHistoryLine, productPageLabel, quotedFromLabel, quoteHeading, refundLabel, retryLabel,
  termsHeading, type CatalogOffer,
} from '@/marketplace/trust.mjs'
import { TrustNote } from './TrustNote'
import styles from './OfferPage.module.css'

type OfferState = { view: 'loading' | 'error' | 'missing' } | { view: 'ready'; offer: CatalogOffer }

function useOffer(id: string) {
  const [state, setState] = useState<OfferState>({ view: 'loading' })
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    let gone = false
    fetchOffer(fetch, id).then(
      (offer) => { if (!gone) setState(offer ? { view: 'ready', offer } : { view: 'missing' }) },
      () => { if (!gone) setState({ view: 'error' }) },
    )
    return () => { gone = true }
  }, [id, attempt])

  function retry() {
    setState({ view: 'loading' })
    setAttempt((value) => value + 1)
  }

  return { state, retry }
}

function OfferDetails({ offer }: { offer: CatalogOffer }) {
  const source = useSource()
  const commission = commissionLine(offer)
  const history = placementHistoryLine(offer.placement_history)
  const windows = [
    { days: dayWindow(offer.cookie_duration_days), label: cookieLabel },
    { days: dayWindow(offer.refund_window_days), label: refundLabel },
  ].filter(({ days }) => days)

  return (
    <article>
      <section className={styles.top}>
        <div>
          <p className={styles.kind}>{categoryLabelOf(offer.category) || 'Referral program'}</p>
          <h1>{offer.name}</h1>
          {offer.tagline && <p className={styles.lead}>{offer.tagline}</p>}
          {windows.length > 0 && (
            <dl className={styles.windows}>
              {windows.map(({ days, label }) => <div key={label}><dt>{label}</dt><dd>{days}</dd></div>)}
            </dl>
          )}
        </div>
        <aside className={styles.card}>
          {commission && <p><span>{commissionLabel}</span><b className={styles.commission}>{commission}</b></p>}
          <ButtonLink href="#agent" track="send_agent" primary>Send my agent</ButtonLink>
          <TrustNote offer={offer} />
          {history && <p>{history}</p>}
          <div className={styles.links}>
            {offer.apply_url && <a href={offer.apply_url}>{applyLabel}</a>}
            {offer.website_url && <a href={offer.website_url}>{productPageLabel}</a>}
            {offer.listing_trust === 'unverified' && !offer.maker_listing && <a href={signInHref(makerVerifyReturn(offer.id), source)} data-claim="1">{claimLabel}</a>}
          </div>
        </aside>
      </section>
      {(offer.maker || offer.terms || offer.quote) && (
        <section className={styles.facts}>
          {offer.maker && <div><h2>{makerHeading}</h2><p>{offer.maker}</p></div>}
          {offer.terms && <div><h2>{termsHeading}</h2><p>{offer.terms}</p></div>}
          {offer.quote && (
            <div>
              <h2>{quoteHeading}</h2>
              <blockquote>“{offer.quote}”</blockquote>
              {offer.quote_href && <a href={offer.quote_href}>{quotedFromLabel}</a>}
              {offer.quote_text && <p>{offer.quote_text}</p>}
            </div>
          )}
        </section>
      )}
      <section id="agent" className={styles.agent}>
        <div>
          <h2>{howAgentHeading}</h2>
          <p>{howAgentNote}</p>
        </div>
        <div>
          <CopyLine text={`Read https://allagio.dev/llms.txt and tell me if the offer from ${offer.name} fits my site. Ask me before you join it.`} />
          <pre data-agent-call>{agentTakeCall(offer.id)}</pre>
        </div>
      </section>
    </article>
  )
}

export function OfferPage({ id }: { id: string }) {
  const { state, retry } = useOffer(id)
  return (
    <div data-offer-page={state.view === 'loading' ? undefined : true}>
      <p className={styles.back}><a href={offersHomeHref()}>{backToOffers}</a></p>
      {state.view === 'loading' && <p className={styles.message} role="status">{loadingLine}</p>}
      {state.view === 'missing' && <div className={styles.message} role="status"><h1>{offerMissing}</h1></div>}
      {state.view === 'error' && (
        <div className={styles.message} role="alert">
          <h1>{errorLine}</h1>
          <p>{errorNext}</p>
          <button type="button" onClick={retry}>{retryLabel}</button>
        </div>
      )}
      {state.view === 'ready' && <OfferDetails offer={state.offer} />}
    </div>
  )
}
