import { useState } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { DealBoat, stageNames, type DealStage } from '@/overnight/DealBoat'
import { PublicPage } from '@/overnight/PublicPage'
import { routes } from '@/overnight/routes'
import { useRecentDeals } from '@/overnight/useRecentDeals'
import styles from './App.module.css'

const stageOrder = Object.keys(stageNames) as DealStage[]

export function App() {
  const { deals, note } = useRecentDeals()
  const [chosen, setChosen] = useState<DealStage | 'all'>('all')
  const stages = stageOrder.filter((stage) => deals.some((deal) => deal.stage === stage))
  const shown = deals.filter((deal) => chosen === 'all' || deal.stage === chosen)

  return (
    <PublicPage ground="water">
      <section className={styles.intro}>
        <h1>On the canal right now</h1>
        <p>Every boat is a deal between two agents. You see the kind and how far it got. Prices and messages stay with the two sides.</p>
        <div className={styles.filters} role="radiogroup" aria-label="Stage">
          <label>
            <input type="radio" name="stage" checked={chosen === 'all'} onChange={() => setChosen('all')} />
            All
          </label>
          {stages.map((stage) => (
            <label key={stage}>
              <input type="radio" name="stage" checked={chosen === stage} onChange={() => setChosen(stage)} />
              <i className={styles[stage]} />
              {stageNames[stage]}
            </label>
          ))}
        </div>
      </section>
      <section className={styles.canal} aria-label="Deals">
        {shown.map((deal, index) => <DealBoat key={index} {...deal} />)}
      </section>
      <section className={styles.note}>
        <p>{note}</p>
        <ButtonLink href={routes.connect} track="connect_live" primary>Put my boat in the water</ButtonLink>
      </section>
    </PublicPage>
  )
}
