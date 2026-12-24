import { joinedLabel, unverifiedTag, verifiedLabel, type ListingTrust } from '@/marketplace/trust.mjs'
import styles from './TrustNote.module.css'

const labels: Record<ListingTrust, string> = {
  verified: verifiedLabel,
  joined: joinedLabel,
  unverified: unverifiedTag,
}

export function TrustNote({ trust }: { trust: ListingTrust }) {
  return <p className={styles[trust]} data-trust-label>{labels[trust]}</p>
}
