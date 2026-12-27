import { hullPath } from '@/overnight/Boat'
import styles from './OfferSketch.module.css'

export function OfferSketch() {
  return (
    <figure className={styles.offer}>
      <div className={styles.cargo}>
        <small>Wants an article mention</small>
        <p className={styles.name}>Tidy Ledger, invoices for freelancers</p>
        <p>Looking for readers who work for themselves</p>
        <p className={styles.price}><b>offers €250</b><span>January</span></p>
      </div>
      <svg viewBox="0 0 400 92" aria-hidden="true"><path d={hullPath} /></svg>
      <figcaption>An example offer</figcaption>
    </figure>
  )
}
