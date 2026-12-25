import type { AskFacts } from './types'
import { askFacts } from './wording'
import styles from './AskDetails.module.css'

export function AskDetails({ facts }: { facts: AskFacts }) {
  return (
    <section className={styles.details}>
      <dl>
        {askFacts(facts).map(([name, value]) => (
          <div key={name}>
            <dt>{name}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
      <details>
        <summary>Read everything</summary>
        <pre>{JSON.stringify(facts, null, 2)}</pre>
      </details>
    </section>
  )
}
