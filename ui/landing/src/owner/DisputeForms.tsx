import { useState, type FormEvent, type ReactNode } from 'react'
import { ApiError, ownerApi } from './api'
import { disputableParts, wayOutNames, wayOutText } from './disputes'
import type { DealDetail, Dispute, WayOut } from './types'
import styles from './Dispute.module.css'

const mostWords = 2000
const privacy = 'Leave out personal data, yours and other people’s.'

export function useDispute(deal: DealDetail, onDone: () => void) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function send(path: string, body: Record<string, unknown>) {
    setBusy(true)
    setError('')
    try {
      await ownerApi(`/deals/${encodeURIComponent(deal.id)}/${path}${deal.owner_id ? `?owner=${encodeURIComponent(deal.owner_id)}` : ''}`, 'POST', body)
      onDone()
    } catch (failure) {
      setError(failure instanceof ApiError ? failure.message : 'That did not work. Please try again.')
    }
    setBusy(false)
  }

  return { busy, error, send }
}

export function Problem({ children }: { children: string }) {
  return children ? <p className={styles.problem} role="alert">{children}</p> : null
}

type CardProps = { name: string; value: string; title: string; text: string; note?: string; checked: boolean; onChoose: () => void }

function ChoiceCard({ name, value, title, text, note, checked, onChoose }: CardProps) {
  return (
    <label>
      <input type="radio" name={name} value={value} checked={checked} onChange={onChoose} required />
      <b>{title}</b>
      {text}
      {note && <em>{note}</em>}
    </label>
  )
}

type WaysProps = { deal: DealDetail; obligation: string; ways: WayOut[]; asked?: WayOut; chosen?: WayOut; legend: string; onChoose: (wayOut: WayOut) => void }

function Ways({ deal, obligation, ways, asked, chosen, legend, onChoose }: WaysProps) {
  return (
    <fieldset className={styles.cards}>
      <legend>{legend}</legend>
      <div>
        {(['pay', 'redo', 'void', 'none'] as const).filter((wayOut) => ways.includes(wayOut)).map((wayOut) => (
          <ChoiceCard key={wayOut} name="way_out" value={wayOut} title={wayOutNames[wayOut]} text={wayOutText(deal, obligation, wayOut)} note={wayOut === asked ? 'They ask for this' : undefined} checked={wayOut === chosen} onChoose={() => onChoose(wayOut)} />
        ))}
      </div>
    </fieldset>
  )
}

function Words({ label, placeholder, required = false }: { label: string; placeholder?: string; required?: boolean }) {
  return (
    <label className={styles.field}>
      <span>{label}</span>
      <textarea name="statement" maxLength={mostWords} placeholder={placeholder} required={required} />
    </label>
  )
}

function LinkField() {
  return (
    <label className={styles.field}>
      <span>A link that shows it (optional)</span>
      <input name="link" type="url" pattern="https://.*" placeholder="https://" />
    </label>
  )
}

function said(form: HTMLFormElement) {
  const data = new FormData(form)
  const words = String(data.get('statement') ?? '').trim()
  const url = String(data.get('link') ?? '').trim()
  return { words, evidence: url ? [{ url }] : undefined }
}

type SendProps = { label: string; busy: boolean; error: string; children: ReactNode }

function Send({ label, busy, error, children }: SendProps) {
  return (
    <>
      <div className={styles.send}>
        <button type="submit" className={styles.sun} disabled={busy}>{label}</button>
        <p>{children}</p>
      </div>
      <Problem>{error}</Problem>
    </>
  )
}

export function AnswerForm({ deal, dispute, legend = 'What would settle it?', onDone }: { deal: DealDetail; dispute: Dispute; legend?: string; onDone: () => void }) {
  const [wayOut, setWayOut] = useState<WayOut>()
  const { busy, error, send } = useDispute(deal, onDone)
  const asked = dispute.agreed_by.includes('them') ? dispute.way_out : undefined

  function answer(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const { words, evidence } = said(event.currentTarget)
    void send('dispute', { action: 'respond', dispute: dispute.id, remedy: wayOut, statement: words || undefined, evidence })
  }

  return (
    <form onSubmit={answer}>
      <Ways deal={deal} obligation={dispute.obligation} ways={dispute.ways_out} asked={asked} chosen={wayOut} legend={legend} onChoose={setWayOut} />
      <Words label="What do you want to tell them? (optional)" placeholder="They see what you write. Leave out personal data." />
      <LinkField />
      <Send label="Send your answer" busy={busy} error={error}>A way out counts only when you both agree.</Send>
    </form>
  )
}

export function OpenForm({ deal, obligation, onDone }: { deal: DealDetail; obligation: string; onDone: () => void }) {
  const parts = disputableParts(deal)
  const [chosen, setChosen] = useState(() => parts.find((part) => part.obligation === obligation) ?? (parts.length === 1 ? parts[0] : undefined))
  const [wayOut, setWayOut] = useState<WayOut | undefined>(chosen?.wayOut)
  const { busy, error, send } = useDispute(deal, onDone)
  const isPayment = deal.terms?.obligations?.find(({ id }) => id === chosen?.obligation)?.action === 'pay'

  if (parts.length === 0) return <p className={styles.lead}>There is nothing in this deal to dispute right now.</p>

  function open(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const { words, evidence } = said(event.currentTarget)
    void send('dispute', { action: 'open', obligation: chosen?.obligation, claim: chosen?.claim, remedy: wayOut, statement: words, evidence })
  }

  return (
    <form onSubmit={open}>
      <fieldset className={`${styles.cards} ${styles.wide}`}>
        <legend>Which part is it about?</legend>
        <div>
          {parts.map((part) => (
            <ChoiceCard key={part.obligation + part.claim} name="part" value={`${part.obligation} ${part.claim}`} title={part.name} text={part.detail} checked={part.obligation === chosen?.obligation && part.claim === chosen.claim} onChoose={() => { setChosen(part); setWayOut(part.wayOut) }} />
          ))}
        </div>
      </fieldset>
      <Words label="What’s wrong?" required />
      <LinkField />
      {chosen && <Ways deal={deal} obligation={chosen.obligation} ways={isPayment ? ['pay', 'void', 'none'] : ['pay', 'redo', 'void', 'none']} chosen={wayOut} legend="What would put it right?" onChoose={setWayOut} />}
      <Send label="Open the dispute" busy={busy} error={error}>They see all of this. {privacy}</Send>
    </form>
  )
}

export function ReviewForm({ deal, dispute, again, onDone }: { deal: DealDetail; dispute: Dispute; again: boolean; onDone: () => void }) {
  const { busy, error, send } = useDispute(deal, onDone)

  function ask(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const { words, evidence } = said(event.currentTarget)
    void send(`disputes/${encodeURIComponent(dispute.id)}/review`, { reason: words, evidence })
  }

  return (
    <form onSubmit={ask}>
      <h2 className={styles.title}>What did the check miss?</h2>
      <Words label="Tell the person who looks" required />
      <label className={styles.field}>
        <span>{again ? 'A new link that shows it' : 'A link that shows it (optional)'}</span>
        <input name="link" type="url" pattern="https://.*" placeholder="https://" required={again} />
      </label>
      <Send label="Ask for another look" busy={busy} error={error}>A person at Allagio answers within 7 days and tells you why. {privacy}</Send>
      <p className={styles.note}>Each check is looked at once, and again only with new evidence.</p>
    </form>
  )
}
