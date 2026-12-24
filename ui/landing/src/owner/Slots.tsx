import { useState } from 'react'
import { routes } from '@/overnight/routes'
import { ownerApi, useOwnerData } from './api'
import type { Slot } from './trades'
import styles from './Slots.module.css'

const loadSlots = () => ownerApi<{ slots: Slot[] }>('/slots')

function slotNews({ listed, empty, loaded_at: loadedAt, showing }: Slot) {
  if (empty) return 'You emptied it. Nothing shows until you fill it again.'
  if (showing) return `Shows “${showing.title}”.`
  if (!loadedAt) return 'Allagio has not seen it in your app yet.'
  return listed ? 'In your app, and free for a trade.' : 'In your app, and not offered for trades.'
}

export function Slots() {
  const { data, error, reload } = useOwnerData(loadSlots)
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState('')

  async function setEmpty(slot: Slot, empty: boolean) {
    setBusy(true)
    setProblem('')
    try {
      await ownerApi(`/slots/${encodeURIComponent(slot.id)}`, 'PUT', { empty })
      await reload()
    } catch (failure) {
      setProblem((failure as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className={styles.slots}>
      <h2>Trade a mention</h2>
      <p>A swap with no money: a spot in an app for a mention in an article. Both are marked as advertising, and your first trade always asks you.</p>
      {data?.slots.length === 0 && <p>You have no spot in an app yet. <a href={routes.startTrade}>Start a trade</a></p>}
      {data?.slots.map((slot) => (
        <div key={slot.id} className={styles.slot}>
          <div>
            <b>{slot.name || 'Your spot'}</b>
            <p>{slotNews(slot)}{slot.showing && <> <a href={`/owner/deals/${encodeURIComponent(slot.showing.deal_id)}`}>See the trade</a></>}</p>
            {slot.showing && !slot.empty && <small>Emptied for more than a day, it counts as taking their card down.</small>}
          </div>
          <button type="button" disabled={busy} onClick={() => setEmpty(slot, !slot.empty)}>{slot.empty ? 'Fill it again' : 'Empty it now'}</button>
        </div>
      ))}
      {(problem || error) && <p role="alert">{problem || `Your spots could not be loaded. ${error}`}</p>}
    </section>
  )
}
