import { useState, type FormEvent } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { CopyLine } from '@/overnight/CopyLine'
import { ownerApi } from './api'
import { History } from './History'
import { OwnerPage, type Ground } from './OwnerPage'
import { toMoney, typedAmount } from './permissions'
import { sidesOf } from './sides'
import { TermsColumns } from './TermsColumns'
import { TradeSides } from './TradeSides'
import { actionWords, tradeNews, type Trade, type TradeAction } from './trades'
import type { DealDetail, DealEvent } from './types'
import styles from './TradePage.module.css'

const grounds: Record<Trade['state'], Ground> = { waiting: 'morning', running: 'noon', ended: 'noon', missing: 'missing', paused: 'missing', disputed: 'missing' }
const actionOrder: TradeAction[] = ['resume', 'pause', 'extend', 'end']
const defaultCurrency = 'EUR'

type TradePartProps = { trade: Trade; onChanged: (trade: Trade) => void }

function useSend(tradeId: string, onChanged: TradePartProps['onChanged']) {
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState('')

  async function send(path: string, method: string, body?: () => object) {
    setBusy(true)
    setProblem('')
    try {
      onChanged(await ownerApi<Trade>(`/trades/${encodeURIComponent(tradeId)}/${path}`, method, body?.()))
    } catch (failure) {
      setProblem((failure as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return { busy, problem, send }
}

function Choices({ trade, onChanged }: TradePartProps) {
  const { busy, problem, send } = useSend(trade.id, onChanged)
  const actions = actionOrder.filter((action) => trade.actions.includes(action))

  function act(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void send(String(new FormData(event.currentTarget).get('action')), 'POST')
  }

  return (
    <form className={styles.choices} onSubmit={act} key={actions.join()}>
      <h2>What should happen now?</h2>
      <div className={styles.options}>
        {actions.map((action) => {
          const { name, detail } = actionWords(action, trade)
          return (
            <label key={action}>
              <input type="radio" name="action" value={action} defaultChecked={action === actions[0]} />
              <b>{name}</b>
              <span>{detail}</span>
            </label>
          )
        })}
      </div>
      <div className={styles.send}>
        <p>Their agent sees it on the record at once.</p>
        <button type="submit" disabled={busy}>Do it</button>
      </div>
      {problem && <p className={styles.problem} role="alert">{problem}</p>}
    </form>
  )
}

function EndTrade({ trade, onChanged }: TradePartProps) {
  const { busy, problem, send } = useSend(trade.id, onChanged)
  return (
    <details className={styles.end}>
      <summary>End the trade early</summary>
      <p>{actionWords('end', trade).detail}</p>
      <button type="button" disabled={busy} onClick={() => send('end', 'POST')}>End it now</button>
      {problem && <p className={styles.problem} role="alert">{problem}</p>}
    </details>
  )
}

function Worth({ trade, onChanged }: TradePartProps) {
  const { value } = trade.you
  const { busy, problem, send } = useSend(trade.id, onChanged)
  const currency = value?.currency ?? defaultCurrency

  function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const typed = String(new FormData(event.currentTarget).get('worth'))
    void send('value', 'PUT', () => toMoney(typed, currency) ?? { amount_minor: 0, currency })
  }

  return (
    <form className={styles.worth} onSubmit={save}>
      <h2>What was it worth?</h2>
      <p>A trade can count for tax, even with no money. Write down the value of what you give. Only you see it.</p>
      <label htmlFor="worth">Value in {currency}</label>
      <div>
        <input id="worth" name="worth" inputMode="decimal" required defaultValue={typedAmount(value)} />
        <button type="submit" disabled={busy}>Save</button>
      </div>
      <p role="status">{!busy && value && !problem && 'Saved.'}</p>
      {problem && <p className={styles.problem} role="alert">{problem}</p>}
    </form>
  )
}

export function TradePage({ trade, deal, events, onChanged }: TradePartProps & { deal: DealDetail; events: DealEvent[] }) {
  const { headline, detail } = tradeNews(trade)
  const troubled = grounds[trade.state] === 'missing'
  return (
    <OwnerPage title={trade.title} ownerId={trade.owner_id} ground={grounds[trade.state]}>
      <section className={styles.top}>
        <h1>{headline}</h1>
        <p>{detail}</p>
      </section>
      <TradeSides trade={trade} />
      {troubled && trade.actions.length > 0 && <Choices trade={trade} onChanged={onChanged} />}
      {trade.state === 'disputed' && trade.actions.length === 0 && (
        <section className={styles.choices}>
          <h2>What should your agent say?</h2>
          <CopyLine text={`On Allagio, tell me what is wrong with deal ${trade.id} before you answer.`} />
        </section>
      )}
      <TermsColumns terms={deal.terms} sides={sidesOf(deal)} progress={deal.obligations} />
      <section className={styles.records}>
        <History title="What happened" deal={deal} events={events} />
        <div className={styles.aside}>
          <Worth trade={trade} onChanged={onChanged} />
          {trade.state === 'ended' && (
            <div>
              <h2>Trade again?</h2>
              <p>Nothing starts until you both agree to a new deal.</p>
              <CopyLine text={`On Allagio, offer the same trade as deal ${trade.id} again.`} />
            </div>
          )}
          {!troubled && trade.actions.includes('end') && <EndTrade trade={trade} onChanged={onChanged} />}
          <ButtonLink href="/owner/deals" track="owner_back" tone="ink">Back to your deals</ButtonLink>
        </div>
      </section>
    </OwnerPage>
  )
}
