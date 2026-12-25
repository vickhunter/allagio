import { opened, openedNews, partnerName, placementNews, type Trade, type TradeSide } from './trades'
import styles from './TradeSides.module.css'

function Side({ side, title, yours, label, waiting }: { side: TradeSide; title: string; yours: boolean; label: string; waiting: boolean }) {
  const gives = side.gives === 'slot' ? 'A spot in an app' : 'A mention'
  return (
    <div className={side.missing ? `${styles.side} ${styles.missing}` : styles.side}>
      <h2>{title}</h2>
      <p className={styles.gives}>{gives}{side.gives === 'slot' && `, marked “${label}”`}</p>
      <ul>
        {side.placements.map((placement) => (
          <li key={placement.obligation}>
            <b>{placementNews(placement)}</b>
            <span>{placement.title}</span>
            {placement.text && <span className={styles.text}>{placement.text}</span>}
            <a href={placement.proof_url ?? placement.url} rel="noreferrer">{placement.proof_url ? 'See the page' : 'Where it leads'}</a>
          </li>
        ))}
      </ul>
      {!waiting && <p className={styles.opened}><b>{opened(side).toLocaleString('en')}</b> {openedNews(side, yours)}</p>}
    </div>
  )
}

export function TradeSides({ trade }: { trade: Trade }) {
  const waiting = trade.state === 'waiting'
  return (
    <section className={styles.sides}>
      <Side side={trade.you} title="Your side" yours label={trade.label} waiting={waiting} />
      <Side side={trade.partner} title={partnerName(trade.partner)} yours={false} label={trade.label} waiting={waiting} />
    </section>
  )
}
