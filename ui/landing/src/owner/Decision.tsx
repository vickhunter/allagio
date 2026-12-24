import { useState, type FormEvent } from 'react'
import { approveDeal, ownerApi } from './api'
import styles from './Decision.module.css'

type DecisionProps = {
  step: string
  reason: string
  termsHash: string
  approvalId?: string
  approveUrl?: string
  onAnswered: (answer: string) => void
}

export function Decision({ step, reason, termsHash, approvalId, approveUrl, onAnswered }: DecisionProps) {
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

  const tell = (path: string, body: object) => () => ownerApi(`/approvals/${approvalId}/${path}`, 'POST', body)

  const approve = () => answer(
    approvalId ? tell('approve', { terms_hash: termsHash }) : () => approveDeal(approveUrl ?? '', termsHash),
    step === 'accept' ? 'You said yes. Your agent carries on from here.' : 'Done. Your agent carries on from here.',
  )

  function askForChange(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const note = String(new FormData(event.currentTarget).get('note')).trim()
    if (note) void answer(tell('change', { note }), 'Your agent will ask for that change.')
  }

  return (
    <section className={styles.decision}>
      <div>
        <p className={styles.reason}>{reason}</p>
        <p>Nothing happens until you answer.{!approvalId && ' To change something or say no, tell your agent.'}</p>
      </div>
      <div className={styles.answers}>
        <button type="button" className={styles.yes} disabled={busy} onClick={approve}>{step === 'accept' ? 'Yes, make the deal' : 'Yes, go ahead'}</button>
        {approvalId && (
          <>
            <button type="button" className={styles.change} disabled={busy} aria-expanded={changing} onClick={() => setChanging(!changing)}>Ask for a change</button>
            <button type="button" className={styles.no} disabled={busy} onClick={() => answer(tell('decline', {}), 'You said no. They only hear that the answer is no.')}>No, thanks</button>
          </>
        )}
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
