import type { Deal, Obligation, ObligationProgress, Terms } from './types'
import { promise } from './wording'
import styles from './TermsColumns.module.css'

const progressNames: Record<string, string> = {
  claimed: 'Reported, not checked yet',
  verified: 'Checked and found',
  failed: 'Checked and not found',
  revoked: 'Called off',
  waived: 'No longer needed',
}

type TermsColumnsProps = { terms?: Terms; role: Deal['role']; progress?: ObligationProgress[] }

function Promises({ obligations, progress = [], label }: { obligations: Obligation[]; progress?: ObligationProgress[]; label?: string }) {
  if (obligations.length === 0) return <p>Nothing in these terms.</p>
  return (
    <ul>
      {obligations.map((obligation) => {
        const { state = '', url } = progress.find(({ id }) => id === obligation.id) ?? {}
        const { brief, copy, must_include: mustInclude = [] } = obligation.content ?? {}
        return (
          <li key={obligation.id}>
            {promise(obligation)}
            {obligation.action === 'place' && label && <small>Marked “{label}”</small>}
            {brief && <small>{brief}</small>}
            {copy && <blockquote>{copy}</blockquote>}
            {mustInclude.length > 0 && <small>Must include {mustInclude.map((text) => `“${text}”`).join(', ')}</small>}
            {progressNames[state] && <small className={styles.progress}>{progressNames[state]}{url && <> · <a href={url} rel="noreferrer">See it</a></>}</small>}
          </li>
        )
      })}
    </ul>
  )
}

export function TermsColumns({ terms, role, progress }: TermsColumnsProps) {
  const obligations = terms?.obligations ?? []
  const label = terms?.disclosure?.label
  return (
    <section className={styles.terms}>
      <div className={styles.yours}>
        <h2>You</h2>
        <Promises obligations={obligations.filter(({ by }) => by === role)} progress={progress} label={label} />
      </div>
      <div className={styles.theirs}>
        <h2>They</h2>
        <Promises obligations={obligations.filter(({ by }) => by !== role)} progress={progress} label={label} />
      </div>
      <div className={styles.proof}>
        <h2>How you’ll know it happened</h2>
        <p>Allagio checks the published link or page before it counts the work as done. Money goes straight from one side to the other. Allagio never holds it.</p>
        <details>
          <summary>Read the full terms</summary>
          <pre>{JSON.stringify(terms, null, 2)}</pre>
        </details>
      </div>
    </section>
  )
}
