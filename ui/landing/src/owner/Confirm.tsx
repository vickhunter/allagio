import { useState } from 'react'
import { CopyLine } from '@/overnight/CopyLine'
import { ownerApi } from './api'
import type { Confirmation, DealDetail } from './types'
import { promise } from './wording'
import styles from './Decision.module.css'
import own from './Confirm.module.css'

export function Confirm({ deal, asked, onAnswered }: { deal: DealDetail; asked: Confirmation; onAnswered: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const promised = deal.terms?.obligations?.find(({ id }) => id === asked.obligation)

  async function answer(ran: boolean) {
    setBusy(true)
    setError('')
    try {
      await ownerApi(`/deals/${encodeURIComponent(deal.id)}/confirm`, 'POST', { obligation: asked.obligation, ran })
      onAnswered()
    } catch (failure) {
      setError((failure as Error).message)
    }
    setBusy(false)
  }

  return (
    <section className={styles.decision}>
      <div>
        <p className={styles.reason}>They say they did this{promised && `: ${promise(promised)}`}.</p>
        <p>The public can’t open it, so Allagio can’t check. Look at your copy, then answer.{deal.pay && ' A yes means you owe what you agreed.'}</p>
      </div>
      <div className={styles.answers}>
        <button type="button" className={styles.yes} disabled={busy} onClick={() => answer(true)}>Yes, it’s done</button>
        <button type="button" className={styles.no} disabled={busy} onClick={() => answer(false)}>No, it isn’t</button>
      </div>
      {error && <p className={styles.error} role="alert">{error}</p>}
    </section>
  )
}

export function Unconfirmed({ dealId }: { dealId: string }) {
  return (
    <section className={own.unconfirmed}>
      <div>
        <p className={styles.reason}>They had 7 days to say it’s done.</p>
        <p>No answer isn’t a yes. To open a dispute, paste this into your agent.</p>
      </div>
      <CopyLine text={`On Allagio, open a dispute on deal ${dealId}: they did not confirm what I did.`} />
    </section>
  )
}
