import { useState, type FormEvent } from 'react'
import { ownerApi } from './api'
import { isSettled, payBy } from './confirmed'
import type { DealDetail, Payout } from './types'
import { day, money, price } from './wording'
import styles from './Payments.module.css'

const neverHolds = 'Allagio never holds the money'

const networks: Record<string, string> = { 'eip155:8453': 'Base', 'eip155:84532': 'Base Sepolia, a test network' }

function paymentNews({ state, amount, pays, waits_for_you: waitsForYou, needs_transaction: needsTransaction, pay_to: payTo, not_arrived: notArrived, hold_until: heldUntil }: Payout, by: string) {
  const sum = money(amount)
  if (state === 'held') return { title: `${sum} waits until ${heldUntil ? day(heldUntil) : 'the last check'}`, text: `The payment is held until then. ${neverHolds} itself.` }
  if (!pays && state === 'payable') return { title: `They pay you ${sum}${by}`, text: `Straight to you. ${neverHolds}. When they say they paid, tell us here if it arrived.` }
  if (!pays) return { title: 'Has it arrived?', text: `${sum} is marked as paid. ${neverHolds}, so only you can say it came.${notArrived ? ' You said it isn’t here yet, and they know.' : ''}` }
  if (waitsForYou && needsTransaction && !payTo) return { title: `${sum} waits for their address`, text: 'They have to say where the money goes first. Ask your agent to remind theirs.' }
  if (waitsForYou && state === 'sent') return { title: notArrived ? `They say ${sum} hasn’t arrived` : `${sum} isn’t proved yet`, text: 'Check the transaction you gave. If it was the wrong one, give the right one here.' }
  if (waitsForYou) return { title: `Pay ${sum}${by}`, text: `Straight to them. ${neverHolds}. They confirm when it arrives.` }
  return notArrived
    ? { title: `They say ${sum} hasn’t arrived`, text: 'Check your payment, and ask your agent to sort it out with theirs.' }
    : { title: `${sum} is marked as paid`, text: `They confirm when it arrives. ${neverHolds}, so if you haven’t sent it yet, send it to them now.` }
}

function Payment({ deal, payout, onAnswered }: { deal: DealDetail; payout: Payout; onAnswered: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [transaction, setTransaction] = useState('')
  const { title, text } = paymentNews(payout, payBy(deal, payout.obligation))
  const canPay = payout.pays && payout.waits_for_you && (!payout.needs_transaction || payout.pay_to)
  const canReceive = !payout.pays && payout.waits_for_you

  async function answer(said: 'sent' | 'confirm' | 'not_received', ref?: string) {
    setBusy(true)
    setError('')
    try {
      await ownerApi(`/deals/${encodeURIComponent(deal.id)}/payouts/${encodeURIComponent(payout.id)}`, 'POST', { answer: said, ref })
      onAnswered()
    } catch (failure) {
      setError((failure as Error).message)
    }
    setBusy(false)
  }

  function pay(event: FormEvent) {
    event.preventDefault()
    void answer('sent', transaction || undefined)
  }

  return (
    <div className={styles.payment}>
      <div>
        <h2>{title}</h2>
        <p>{text}</p>
        {payout.pay_to?.map(({ network, address }) => <p key={network}>In USDC on {networks[network] ?? network}, to <code>{address}</code></p>)}
        {error && <p className={styles.error} role="alert">{error}</p>}
      </div>
      {canPay && (
        <form className={styles.answers} onSubmit={pay}>
          {payout.needs_transaction && (
            <label>
              Transaction
              <input value={transaction} onChange={(event) => setTransaction(event.target.value)} placeholder={payout.pay_to?.[0].ref} required />
            </label>
          )}
          <button type="submit" className={styles.button} disabled={busy}>I’ve paid</button>
        </form>
      )}
      {canReceive && (
        <div className={styles.answers}>
          <button type="button" className={styles.button} disabled={busy} onClick={() => answer('confirm', payout.ref)}>Yes, {money(payout.amount)} arrived</button>
          {!payout.not_arrived && <button type="button" className={styles.later} disabled={busy} onClick={() => answer('not_received', payout.ref)}>It isn’t here yet</button>}
        </div>
      )}
    </div>
  )
}

export const openPayouts = ({ payouts = [] }: DealDetail) => payouts.filter(({ state }) => state !== 'paid')

export function Payments({ deal, onAnswered }: { deal: DealDetail; onAnswered: () => void }) {
  const open = openPayouts(deal)
  if (open.length === 0) return null
  return (
    <section className={styles.payments} aria-label="Payments">
      {open.map((payout) => <Payment key={payout.id} deal={deal} payout={payout} onAnswered={onAnswered} />)}
    </section>
  )
}

export function AgreedPay({ deal }: { deal: DealDetail }) {
  if (!deal.pay || deal.state !== 'active' || openPayouts(deal).length > 0 || isSettled(deal)) return null
  const sum = price(deal.pay) || 'what was agreed'
  return (
    <div className={styles.agreed}>
      <h2>{deal.side === 'customers' ? `Pay ${sum}` : `They pay ${sum}`}</h2>
      <p>Straight from one side to the other. {neverHolds}.</p>
    </div>
  )
}
