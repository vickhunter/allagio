import { useCopy } from './useCopy'
import styles from './CopyLine.module.css'

export function CopyLine({ text }: { text: string }) {
  const { copy, action } = useCopy(text)
  return (
    <button type="button" className={styles.line} onClick={copy}>
      <span className={styles.text}>{text}</span>
      <span className={styles.action} aria-live="polite">{action}</span>
    </button>
  )
}
