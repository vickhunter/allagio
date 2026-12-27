import { useState } from 'react'
import type { AskFacts } from './types'
import { lastDay } from './requests'
import { askFacts } from './wording'
import styles from './RequestAsk.module.css'

export function RequestAsk({ title, facts }: { title: string; facts: AskFacts }) {
  const [until] = useState(() => lastDay(Date.now()))

  return (
    <>
      <section className={styles.top}>
        <div>
          <h1>Your agent wants to ask around for this.</h1>
          <p>Others answer with an offer, and you can say yes to the one you like.</p>
        </div>
        <article className={styles.request}>
          <p>What others will see</p>
          <h2>{title}</h2>
          <dl>
            {askFacts(facts).map(([name, value]) => (
              <div key={name}>
                <dt>{name}</dt>
                <dd>{value}</dd>
              </div>
            ))}
          </dl>
        </article>
      </section>
      <section className={styles.facts}>
        <div><h2>What stays hidden</h2><p>Your name, your limits and how to reach you.</p></div>
        <div><h2>How long it shows</h2><p>30 days, until {until}. You can take it down sooner.</p></div>
        <div><h2>What it costs</h2><p>Nothing. Listing it binds you to nothing, and your permissions decide who can say yes to an offer.</p></div>
      </section>
    </>
  )
}
