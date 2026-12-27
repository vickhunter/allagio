import { CopyLine } from './CopyLine'
import styles from './LineBand.module.css'

const pasteNote = 'Paste it into the agent you already use. It has to be able to read web pages.'

export function LineBand({ title, line, note = pasteNote }: { title: string; line: string; note?: string }) {
  return (
    <section id="join" className={styles.band}>
      <h2>{title}</h2>
      <div>
        <CopyLine text={line} />
        <p>{note}</p>
      </div>
    </section>
  )
}
