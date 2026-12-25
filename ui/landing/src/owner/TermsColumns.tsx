import { partyName, type Sides } from './sides'
import type { Obligation, ObligationProgress, Terms } from './types'
import { promise } from './wording'
import styles from './TermsColumns.module.css'

const progressNames: Record<string, string> = {
  claimed: 'Reported, not checked yet',
  verified: 'Checked and found',
  failed: 'Checked and not found',
  revoked: 'Called off',
  waived: 'No longer needed',
}

type TermsColumnsProps = { terms?: Terms; sides: Sides; progress?: ObligationProgress[] }

function Promises({ obligations, progress = [], label, signed = false }: { obligations: Obligation[]; progress?: ObligationProgress[]; label?: string; signed?: boolean }) {
  if (obligations.length === 0) return <p>Nothing in these terms.</p>
  return (
    <ul>
      {obligations.map((obligation) => {
        const { state = '', url } = progress.find(({ id }) => id === obligation.id) ?? {}
        const { brief, copy, must_include: mustInclude = [] } = obligation.content ?? {}
        return (
          <li key={obligation.id}>
            {promise(obligation)}
            {signed && <small>{partyName(obligation.by)}</small>}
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

export function TermsColumns({ terms, sides: { isYours, others }, progress }: TermsColumnsProps) {
  const obligations = terms?.obligations ?? []
  const label = terms?.disclosure?.label
  const paid = obligations.some(({ action }) => action === 'pay')
  return (
    <section className={styles.terms}>
      <div className={styles.yours}>
        <h2>You</h2>
        <Promises obligations={obligations.filter(({ by }) => isYours(by))} progress={progress} label={label} />
      </div>
      <div className={styles.theirs}>
        <h2>They</h2>
        {others.length > 0 && <p className={styles.names}>{others.map(partyName).join(', ')}</p>}
        <Promises obligations={obligations.filter(({ by }) => !isYours(by))} progress={progress} label={label} signed={others.length > 1} />
      </div>
      <div className={styles.proof}>
        <h2>How you’ll know it happened</h2>
        <p>Allagio checks the published link or page before it counts the work as done. {paid ? 'Money goes straight from one side to the other. Allagio never holds it.' : 'No money moves.'}</p>
        <details>
          <summary>Read the full terms</summary>
          <pre>{JSON.stringify(terms, null, 2)}</pre>
        </details>
      </div>
    </section>
  )
}
