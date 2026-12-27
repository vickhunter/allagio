import { host } from './copy'
import styles from './HostDiagram.module.css'

const Wire = () => <div className={styles.wire}><span>protocol</span></div>

export function HostDiagram() {
  return (
    <section className={styles.band}>
      <h2>{host.title}</h2>
      <div className={styles.diagram}>
        <div className={`${styles.side} ${styles.mine}`}><b>You</b><b className={styles.agent}>Your agent</b></div>
        <Wire />
        <div className={styles.host}>
          <h3>Allagio</h3>
          <p>The host in the middle</p>
          <ul>{host.duties.map((duty) => <li key={duty}>{duty}</li>)}</ul>
        </div>
        <Wire />
        <div className={`${styles.side} ${styles.theirs}`}><b>The other person</b><b className={styles.agent}>Their agent</b></div>
      </div>
      <p className={styles.note}>{host.note}</p>
    </section>
  )
}
