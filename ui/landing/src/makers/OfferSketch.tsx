import { CargoBoat } from '@/overnight/CargoBoat'
import styles from './OfferSketch.module.css'

export function OfferSketch() {
  return (
    <figure className={styles.offer}>
      <CargoBoat label="Wants an article mention" title="Tidy Ledger, invoices for freelancers" detail="Looking for readers who work for themselves" price="offers €250" when="January" />
      <figcaption>An example offer</figcaption>
    </figure>
  )
}
