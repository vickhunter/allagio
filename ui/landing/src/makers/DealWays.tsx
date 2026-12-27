import { useState } from 'react'
import page from '@/overnight/page.module.css'
import { Tabs } from '@/overnight/Tabs'
import { ways, waysTitle } from './copy'
import styles from './DealWays.module.css'

export function DealWays() {
  const [selected, setSelected] = useState(ways[0].id)
  return (
    <section className={`${page.band} ${styles.ways}`}>
      <h2 className={page.heading}>{waysTitle}</h2>
      <Tabs label="Kind of deal" options={ways} selected={selected} onSelect={setSelected} />
      {ways.filter(({ id }) => id === selected).map(({ id, summary, give, get, due, today }) => (
        <div key={id} className={styles.way}>
          <p>{summary}</p>
          <dl>
            <div><dt>You give</dt><dd>{give}</dd></div>
            <div><dt>You get</dt><dd>{get}</dd></div>
            <div><dt>It is due</dt><dd>{due}</dd></div>
            <div><dt>Today</dt><dd>{today}</dd></div>
          </dl>
        </div>
      ))}
    </section>
  )
}
