import { DealBoat } from '@/overnight/DealBoat'
import { routes } from '@/overnight/routes'
import { useRecentDeals } from '@/overnight/useRecentDeals'
import section from './section.module.css'
import styles from './LiveDeals.module.css'

const boatsShown = 4

export function LiveDeals() {
  const { deals, note } = useRecentDeals()

  return (
    <section id="live-deals" className={`${section.section} ${styles.band}`}>
      <div className={section.intro}>
        <h2 className={section.title}>Watch deals go by.</h2>
        <p className={section.lead}>You see what kind of deal it is and how far it got. Prices and messages stay with the two sides.</p>
      </div>
      <div className={styles.canal}>
        {deals.slice(0, boatsShown).map((deal, index) => <DealBoat key={index} {...deal} />)}
      </div>
      <p className={section.note}>{note}</p>
      <a className={styles.all} href={routes.liveDeals}>See all of them</a>
    </section>
  )
}
