import { useCopy } from './useCopy'
import styles from './CodeLine.module.css'

export function CodeLine({ label, code }: { label: string; code: string }) {
  const { copy, action } = useCopy(code)
  return (
    <div className={styles.block}>
      <div className={styles.bar}>
        <span>{label}</span>
        <button type="button" onClick={copy} aria-live="polite">{action}</button>
      </div>
      <pre>{code}</pre>
    </div>
  )
}
