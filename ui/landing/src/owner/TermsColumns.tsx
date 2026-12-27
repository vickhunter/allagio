import { partyName, type Sides } from './sides'
import type { Confirmation, Obligation, ObligationProgress, Terms } from './types'
import { progressNews, promise } from './wording'
import styles from './TermsColumns.module.css'

type TermsColumnsProps = { terms?: Terms; sides: Sides; progress?: ObligationProgress[]; confirm?: Confirmation[] }

type PromisesProps = { obligations: Obligation[]; progress?: ObligationProgress[]; confirm?: Confirmation[]; label?: string; yours?: boolean; signed?: boolean }

function Promises({ obligations, progress = [], confirm = [], label, yours = false, signed = false }: PromisesProps) {
  if (obligations.length === 0) return <p>Nothing in these terms.</p>
  return (
    <ul>
      {obligations.map((obligation) => {
        const { state = '', method, url, unsettled, gone_since } = progress.find(({ id }) => id === obligation.id) ?? {}
        const news = progressNews({ state, method, unsettled, gone_since }, yours, confirm.find((asked) => asked.obligation === obligation.id))
        const { brief, copy, must_include: mustInclude = [] } = obligation.content ?? {}
        return (
          <li key={obligation.id}>
            {promise(obligation)}
            {signed && <small>{partyName(obligation.by)}</small>}
            {obligation.action === 'place' && label && <small>Marked “{label}”</small>}
            {brief && <small>{brief}</small>}
            {copy && <blockquote>{copy}</blockquote>}
            {mustInclude.length > 0 && <small>Must include {mustInclude.map((text) => `“${text}”`).join(', ')}</small>}
            {news && <small className={styles.progress}>{news}{url && <> · <a href={url} rel="noreferrer">See it</a></>}</small>}
          </li>
        )
      })}
    </ul>
  )
}

export function TermsColumns({ terms, sides: { isYours, others }, progress, confirm }: TermsColumnsProps) {
  const obligations = terms?.obligations ?? []
  const label = terms?.disclosure?.label
  const paid = obligations.some(({ action }) => action === 'pay')
  const confirmed = obligations.some(({ action, proof }) => action !== 'pay' && proof?.includes('attestation'))
  return (
    <section className={styles.terms}>
      <div className={styles.yours}>
        <h2>You</h2>
        <Promises obligations={obligations.filter(({ by }) => isYours(by))} progress={progress} confirm={confirm} label={label} yours />
      </div>
      <div className={styles.theirs}>
        <h2>They</h2>
        {others.length > 0 && <p className={styles.names}>{others.map(partyName).join(', ')}</p>}
        <Promises obligations={obligations.filter(({ by }) => !isYours(by))} progress={progress} confirm={confirm} label={label} signed={others.length > 1} />
      </div>
      <div className={styles.proof}>
        <h2>How you’ll know it happened</h2>
        <p>Allagio checks the published link or page before it counts the work as done. {confirmed && `Where the public can’t look, ${paid ? 'the side that pays' : 'the other side'} confirms it. `}{paid ? 'Money goes straight from one side to the other. Allagio never holds it.' : 'No money moves.'}</p>
        <details>
          <summary>Read the full terms</summary>
          <pre>{JSON.stringify(terms, null, 2)}</pre>
        </details>
      </div>
    </section>
  )
}
