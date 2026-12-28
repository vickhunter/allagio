import type { Deal, DealEvent } from './types'
import { eventLine, speaker } from './wording'
import styles from './History.module.css'

const when = (value: string) => new Date(value).toLocaleString('en-GB', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })

export function History({ title, deal, events }: { title: string; deal: Deal; events: DealEvent[] }) {
  return (
    <div className={styles.history}>
      <h2>{title}</h2>
      {events.length === 0 && <p>Nothing yet.</p>}
      <ol>
        {events.map((event, index) => {
          const who = speaker(event, deal)
          return (
            <li key={index} className={styles[who.toLowerCase()]}>
              <time dateTime={event.ts}>{when(event.ts)}</time>
              <b>{who}</b>
              <span>{eventLine(event)}{event.note && <q>{event.note}</q>}</span>
            </li>
          )
        })}
      </ol>
    </div>
  )
}
