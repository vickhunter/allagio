import { useState, type FormEvent } from 'react'
import { ownerApi } from './api'
import type { Approval } from './types'
import { whyItAsks } from './wording'
import styles from './Decision.module.css'

const refusals: Partial<Record<Approval['kind'], string>> = {
  deal: 'You said no. They only hear that the answer is no.',
  step: 'You said no. Nothing was changed.',
  placement: 'You said no. It will not be published.',
  request: 'You said no. Nothing new is listed.',
  space: 'You said no. Nothing new is listed.',
}

type DecisionProps = {
  approval: Approval
  trade?: boolean
  onAnswered: (answer: string) => void
}

const canChange = ({ kind, step }: Approval) => kind === 'proposal' || kind === 'counter' || (kind === 'deal' && step === 'accept')

const isListing = ({ kind }: Approval) => kind === 'request' || kind === 'space'

function yesWords(approval: Approval) {
  if (isListing(approval)) return 'Yes, list it'
  return approval.step === 'accept' ? 'Yes, make the deal' : 'Yes, go ahead'
}

function doneWords({ kind, step }: Approval) {
  if (kind === 'request') return 'Done. Others can answer it now.'
  if (kind === 'space') return 'Done. Sponsors can find it now.'
  return `${step === 'accept' ? 'You said yes.' : 'Done.'} Your agent carries on from here.`
}

export function Decision({ approval, trade = false, onAnswered }: DecisionProps) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [changing, setChanging] = useState(false)

  async function answer(send: () => Promise<unknown>, said: string) {
    setBusy(true)
    setError('')
    try {
      await send()
      onAnswered(said)
    } catch (failure) {
      setError((failure as Error).message)
      setBusy(false)
    }
  }

  const agent = approval.owner_id ? `?owner_id=${encodeURIComponent(approval.owner_id)}` : ''
  const tell = (path: string, body: object) => () => ownerApi(`/approvals/${encodeURIComponent(approval.id)}/${path}${agent}`, 'POST', body)

  const approve = () => answer(
    tell('approve', { terms_hash: approval.terms_hash }),
    doneWords(approval),
  )

  function askForChange(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const note = String(new FormData(event.currentTarget).get('note')).trim()
    if (note) void answer(tell('change', { note }), 'Your agent will ask for that change.')
  }

  return (
    <section className={styles.decision}>
      <div>
        <p className={styles.reason}>{isListing(approval) ? 'It asked because you decide what gets listed.' : whyItAsks(approval.reasons)}</p>
        {isListing(approval) ? <p>You can change that in <a href="/owner/settings#step-modes">Settings</a>.</p> : <p>Nothing happens until you answer.</p>}
        {approval.warning && <p className={styles.warning}>{approval.warning}</p>}
      </div>
      <div className={styles.answers}>
        <button type="button" className={styles.yes} disabled={busy} onClick={approve}>{trade ? 'Yes, trade' : yesWords(approval)}</button>
        {canChange(approval) && <button type="button" className={styles.change} disabled={busy} aria-expanded={changing} onClick={() => setChanging(!changing)}>{trade ? 'Change the trade' : 'Ask for a change'}</button>}
        <button type="button" className={styles.no} disabled={busy} onClick={() => answer(tell('decline', {}), refusals[approval.kind] ?? 'You said no. It was not sent.')}>No, thanks</button>
      </div>
      {changing && (
        <form className={styles.note} onSubmit={askForChange}>
          <label htmlFor="change-note">What should your agent ask for?</label>
          <input id="change-note" name="note" maxLength={500} required autoFocus />
          <button type="submit" className={styles.change} disabled={busy}>Send it</button>
        </form>
      )}
      {error && <p className={styles.error} role="alert">{error}</p>}
    </section>
  )
}
