import { useState } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { ownerApi } from './api'
import { payBy } from './confirmed'
import type { DealDetail, Payout } from './types'
import { day, money } from './wording'
import styles from './Payments.module.css'

const neverHolds = 'Allagio never holds the money'

function paymentNews({ state, amount, pays, not_arrived: notArrived, hold_until: heldUntil }: Payout, by: string) {
  const sum = money(amount)
  if (state === 'held') return { title: `${sum} waits until ${heldUntil ? day(heldUntil) : 'the last check'}`, text: `The mention has to stay up until then. ${neverHolds}.` }
  if (!pays && state === 'payable') return { title: `They pay you ${sum}${by}`, text: `Straight to you. ${neverHolds}. When they say they paid, tell us here if it arrived.` }
  if (!pays) return { title: 'Has it arrived?', text: `${sum} is marked as paid. ${neverHolds}, so only you can say it came.${notArrived ? ' You said it isn’t here yet, and they know.' : ''}` }
  if (state === 'payable') return { title: `Pay ${sum}${by}`, text: `Straight to them. ${neverHolds}. They confirm when it arrives.` }
  return notArrived
    ? { title: `They say ${sum} hasn’t arrived`, text: 'Check your payment, and ask your agent to sort it out with theirs.' }
    : { title: `${sum} is marked as paid`, text: `They confirm when it arrives. ${neverHolds}, so if you haven’t sent it yet, send it to them now.` }
}

function Payment({ deal, payout, onAnswered }: { deal: DealDetail; payout: Payout; onAnswered: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const { title, text } = paymentNews(payout, payBy(deal))
  const canPay = payout.pays && payout.state === 'payable'
  const canReceive = !payout.pays && payout.state === 'sent'

  async function answer(said: 'sent' | 'confirm' | 'not_received') {
    setBusy(true)
    setError('')
    try {
      await ownerApi(`/deals/${encodeURIComponent(deal.id)}/payouts/${encodeURIComponent(payout.id)}`, 'POST', { answer: said, ref: payout.ref })
      onAnswered()
    } catch (failure) {
      setError((failure as Error).message)
    }
    setBusy(false)
  }

  return (
    <div className={styles.payment}>
      <div>
        <h2>{title}</h2>
        <p>{text}</p>
        {error && <p className={styles.error} role="alert">{error}</p>}
      </div>
      {payout.pays && payout.in_settings && payout.state !== 'held' && <ButtonLink href="/owner/settings#deal-payouts" track="owner_payment" tone="ink">Open the payment</ButtonLink>}
      {canPay && !payout.in_settings && <button type="button" className={styles.button} disabled={busy} onClick={() => answer('sent')}>I’ve paid</button>}
      {canReceive && (
        <div className={styles.answers}>
          <button type="button" className={styles.button} disabled={busy} onClick={() => answer('confirm')}>Yes, {money(payout.amount)} arrived</button>
          {!payout.not_arrived && <button type="button" className={styles.later} disabled={busy} onClick={() => answer('not_received')}>It isn’t here yet</button>}
        </div>
      )}
    </div>
  )
}

export function Payments({ deal, onAnswered }: { deal: DealDetail; onAnswered: () => void }) {
  return (
    <div className={styles.payments}>
      {deal.payouts?.filter(({ state }) => state !== 'paid').map((payout) => <Payment key={payout.id} deal={deal} payout={payout} onAnswered={onAnswered} />)}
    </div>
  )
}
