import { CopyLine } from './CopyLine'
import styles from './LineBand.module.css'

export function LineBand({ title, line }: { title: string; line: string }) {
  return (
    <section id="join" className={styles.band}>
      <h2>{title}</h2>
      <div>
        <CopyLine text={line} />
        <p>Paste it into the agent you already use. It has to be able to read web pages.</p>
      </div>
    </section>
  )
}
