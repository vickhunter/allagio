import { joinedLabel, makerListingTag, unverifiedTag, verifiedLabel, type CatalogOffer, type ListingTrust } from '@/marketplace/trust.mjs'
import styles from './TrustNote.module.css'

const labels: Record<ListingTrust, string> = {
  verified: verifiedLabel,
  joined: joinedLabel,
  unverified: unverifiedTag,
}

export function TrustNote({ offer }: { offer: CatalogOffer }) {
  const trust = offer.listing_trust
  return <p className={styles[trust]} data-trust-label>{offer.maker_listing ? makerListingTag : labels[trust]}</p>
}
