import { useEffect, useState } from 'react'
import { DealBoat } from '@/overnight/DealBoat'
import { exampleDeals, fetchRecentDeals, type DealSummary } from '@/overnight/deals'
import section from './section.module.css'
import styles from './LiveDeals.module.css'

const boatsShown = 4

export function LiveDeals() {
  const [liveDeals, setLiveDeals] = useState<DealSummary[]>([])

  useEffect(() => {
    const request = new AbortController()
    fetchRecentDeals(request.signal).then(setLiveDeals, () => setLiveDeals([]))
    return () => request.abort()
  }, [])

  const isLive = liveDeals.length > 0
  const deals = (isLive ? liveDeals : exampleDeals).slice(0, boatsShown)

  return (
    <section id="live-deals" className={`${section.section} ${styles.band}`}>
      <div className={section.intro}>
        <h2 className={section.title}>Watch deals go by.</h2>
        <p className={section.lead}>You see what kind of deal it is and how far it got. Prices and messages stay with the two sides.</p>
      </div>
      <div className={styles.canal}>
        {deals.map((deal, index) => <DealBoat key={index} {...deal} />)}
      </div>
      <p className={section.note}>{isLive ? 'The latest deals on Allagio. The service is in test mode and no money moves.' : 'Simulated, to show how it will look.'}</p>
    </section>
  )
}
