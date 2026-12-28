import { hullPath } from '@/overnight/Boat'
import { signInHref } from '@/lib/source'
import { categoryLabelOf } from '@/marketplace/categories.mjs'
import {
  applyLabel, claimLabel, commissionLine, formatChecked, joinedNote, lastCheckedLabel, makerVerifyReturn,
  offerHref, placementHistoryLine, productPageLabel, programPageLabel, quotedFromLabel, type CatalogOffer,
} from '@/marketplace/trust.mjs'
import { TrustNote } from './TrustNote'
import styles from './OfferBoat.module.css'

type OfferBoatProps = {
  offer: CatalogOffer
  source: string
  primaryApply?: boolean
}

export function OfferBoat({ offer, source, primaryApply = false }: OfferBoatProps) {
  const trust = offer.listing_trust
  const commission = commissionLine(offer)
  const history = placementHistoryLine(offer.placement_history)
  const checked = formatChecked(offer.last_checked)
  const showsQuote = trust === 'unverified' && offer.commission_text

  return (
    <article tabIndex={-1} className={styles.boat} data-offer-card data-offer-id={offer.id} data-trust={trust}>
      <div className={styles.cargo}>
        <small>{categoryLabelOf(offer.category) || 'Referral program'}</small>
        <h3><a data-offer-link href={offerHref(offer.id)}>{offer.name}</a></h3>
        {offer.tagline && <p>{offer.tagline}</p>}
        {commission && <p className={styles.price}>{commission}</p>}
        {showsQuote && (
          <blockquote>
            <p>“{offer.commission_text}”</p>
            {offer.commission_source_href && <a href={offer.commission_source_href}>{quotedFromLabel}</a>}
            {offer.commission_source_text && <p>{offer.commission_source_text}</p>}
          </blockquote>
        )}
        {trust === 'joined' && <p>{joinedNote}</p>}
        {history && <p className={styles.history}>{history}</p>}
        <TrustNote offer={offer} />
        <div className={styles.links}>
          {trust === 'verified' && offer.website_url && <a href={offer.website_url}>{productPageLabel}</a>}
          {offer.apply_url && <a href={offer.apply_url} data-primary-action={primaryApply || undefined}>{applyLabel}</a>}
          {offer.source_url && <a href={offer.source_url}>{programPageLabel}</a>}
          {trust === 'unverified' && !offer.maker_listing && <a href={signInHref(makerVerifyReturn(offer.id), source)} data-claim="1">{claimLabel}</a>}
        </div>
        {checked && <p className={styles.checked}>{lastCheckedLabel} <time dateTime={offer.last_checked}>{checked}</time></p>}
      </div>
      <svg className={styles.hull} viewBox="0 0 400 92" aria-hidden="true"><path d={hullPath} /></svg>
    </article>
  )
}
