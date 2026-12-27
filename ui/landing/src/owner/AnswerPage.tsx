import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { fetchRequest, requestPrice, wantedPlaces, type MarketRequest } from '@/marketplace/requests'
import { ButtonLink } from '@/overnight/ButtonLink'
import { answerOf, answerProblem, currenciesFor, emptyAnswer, offerLine, offerRows, placeOf, somewhereElse, stays, type AnswerText } from './answers'
import { ApiError, ownerApi, useOwnerData } from './api'
import { RecordCard } from './DealRecord'
import { Cards, Facts, Field, TextField, type FieldProblem } from './FormParts'
import { Moment, Panel } from './Moment'
import { Notice, OwnerPage } from './OwnerPage'
import { needsAddress, noun, writingKinds, type OwnerSpace } from './spaces'
import styles from './FormParts.module.css'

const title = 'Make an offer'
const otherRequests = '/marketplace/#requests-h'
const dayInMs = 24 * 60 * 60 * 1000

async function loadAnswer(id: string) {
  const [request, { spaces }] = await Promise.all([fetchRequest(id), ownerApi<{ spaces: OwnerSpace[] }>('/spaces')])
  return { request, spaces: spaces.filter(({ status }) => status === 'listed'), tomorrow: new Date(Date.now() + dayInMs).toISOString().slice(0, 10) }
}

function Gone({ wanted }: { wanted?: [string, string][] }) {
  const rows = wanted?.flatMap(([name, text]) => (text ? { name, text } : []))
  return (
    <OwnerPage title={title} ground="missing">
      <Moment headline="This request is gone." text={rows ? 'It closed before you sent your offer. The sponsor didn’t get it.' : 'It closed, or its time ran out.'} aside={rows && <RecordCard caption="What you wanted to offer" rows={rows} />}>
        <Panel headline="Somebody else may want it." text="Look at who else is asking for a mention like yours.">
          <ButtonLink href={otherRequests} track="owner_requests" primary>See other requests</ButtonLink>
        </Panel>
      </Moment>
    </OwnerPage>
  )
}

function Asked({ request, text, spaces }: { request: MarketRequest; text: AnswerText; spaces: OwnerSpace[] }) {
  const { asks } = request
  return (
    <aside className={styles.preview} aria-label="What the sponsor asks for">
      <p className={styles.caption}>What the sponsor asks for</p>
      <h2>{asks.title}</h2>
      <p>{asks.looking_for}</p>
      <Facts facts={[['Where', wantedPlaces(request)], ['In return', asks.gives ?? ''], ['Price', requestPrice(request)]]} />
      <h3>Your offer, in short</h3>
      <p>{offerLine(text, spaces)}</p>
    </aside>
  )
}

type AnswerFormProps = { request: MarketRequest; spaces: OwnerSpace[]; tomorrow: string; onGone: (wanted: [string, string][]) => void }

function AnswerForm({ request, spaces, tomorrow, onGone }: AnswerFormProps) {
  const [text, setText] = useState(() => emptyAnswer(request, spaces))
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState<FieldProblem>()
  const form = useRef<HTMLFormElement>(null)
  const { kind } = placeOf(text, spaces)
  const isNew = text.space === somewhereElse
  const inPublic = needsAddress(kind)

  const change = (changes: Partial<AnswerText>) => {
    setText((current) => ({ ...current, ...changes }))
    if (problem && problem.field in changes) setProblem(undefined)
  }

  function pickSpace(space: string) {
    const found = spaces.find(({ id }) => id === space)
    change({ space, ...(found && { label: found.label || 'Sponsored' }) })
  }

  useEffect(() => { if (problem) form.current?.querySelector<HTMLElement>('[aria-invalid]')?.focus() }, [problem])

  async function send(event: FormEvent) {
    event.preventDefault()
    const wrong = answerProblem(text)
    setProblem(wrong)
    if (wrong) return
    setBusy(true)
    try {
      const { deal } = await ownerApi<{ deal: { id: string } }>(`/marketplace/requests/${encodeURIComponent(request.id)}/answers`, 'POST', answerOf(text, spaces))
      location.assign(`/owner/deals/${encodeURIComponent(deal.id)}`)
    } catch (failure) {
      const { status, message, field } = failure as ApiError
      if (status === 404) return onGone(offerRows(text, spaces))
      setProblem({ field: (field ?? '').replace(/^place\//, ''), message })
      setBusy(false)
    }
  }

  return (
    <OwnerPage title={title} ground="noon">
      <section className={styles.top}>
        <h1>Make them an offer.</h1>
        <p>One mention, one price, one day. Nothing is agreed until the sponsor says yes.</p>
      </section>
      <section className={styles.low}>
        <form ref={form} className={styles.form} aria-busy={busy} onSubmit={send}>
          {spaces.length > 0 && (
            <Cards
              name="space"
              legend="Where will it run?"
              cards={[...spaces.map((space) => ({ value: space.id, name: space.title, text: `Your ${noun(space.kind)}` })), { value: somewhereElse, name: 'Somewhere else', text: 'A blog or newsletter you haven’t listed' }]}
              chosen={text.space}
              onChange={pickSpace}
            />
          )}
          {isNew && (
            <>
              <Cards name="kind" legend={spaces.length > 0 ? 'What is it?' : 'Where will it run?'} cards={writingKinds} chosen={text.kind} onChange={(value) => change({ kind: value })} />
              <TextField name="title" label="Its name" problem={problem} required maxLength={120} value={text.title} onChange={(value) => change({ title: value })} />
              <TextField name="url" label="Web address" hint={`The sponsor sees it once you have a deal.${inPublic ? '' : ' No web page? Leave it empty.'}`} problem={problem} required={inPublic} inputMode="url" autoCapitalize="none" spellCheck={false} maxLength={2000} value={text.url} onChange={(url) => change({ url })} />
            </>
          )}
          <TextField name="publish_on" label="The day it goes out" problem={problem} required type="date" min={tomorrow} value={text.day} onChange={(value) => change({ day: value })} />
          <Cards
            name="paid"
            legend="What do you get for it?"
            cards={[{ value: 'yes', name: 'A fixed price', text: 'The sponsor pays you directly, and Allagio records it.' }, { value: 'no', name: 'A mention in return', text: 'No money. The sponsor shows something for you.' }]}
            chosen={text.paid ? 'yes' : 'no'}
            onChange={(value) => change({ paid: value === 'yes' })}
          />
          {text.paid && (
            <div className={styles.half}>
              <TextField name="price" label="Your price" hint="For the whole mention." problem={problem} required inputMode="decimal" value={text.price} onChange={(value) => change({ price: value })} />
              <Field name="currency" label="Currency">
                {(described) => (
                  <select {...described} value={text.currency} onChange={({ target }) => change({ currency: target.value })}>
                    {currenciesFor(request).map((currency) => <option key={currency}>{currency}</option>)}
                  </select>
                )}
              </Field>
            </div>
          )}
          {!text.paid && <TextField name="return" label="What they show for you" hint="Something they publish, such as a line about you in their newsletter. A deal can’t record a free account." problem={problem} required maxLength={300} value={text.inReturn} onChange={(inReturn) => change({ inReturn })} />}
          {inPublic && (
            <Field name="keep" label="How long it stays up" problem={problem}>
              {(described) => (
                <select {...described} value={text.keep} onChange={({ target }) => change({ keep: target.value })}>
                  {stays.map(({ value, name }) => <option key={value} value={value}>{name}</option>)}
                </select>
              )}
            </Field>
          )}
          <TextField name="label" label="How you mark a paid mention" hint="Readers see this word next to it." problem={problem} minLength={2} maxLength={80} value={text.label} onChange={(label) => change({ label })} />
          <Field name="message" label="A word to the sponsor, if you like" hint="Leave out your email and phone number." problem={problem}>
            {(described) => <textarea {...described} rows={3} maxLength={500} value={text.message} onChange={({ target }) => change({ message: target.value })} />}
          </Field>
          {isNew && (
            <label className={styles.tick}>
              <input type="checkbox" checked={text.list} onChange={({ target }) => change({ list: target.checked })} />
              <span><b>List my {noun(kind)} too</b>Other sponsors can then find it. You can take it down at any time.</span>
            </label>
          )}
          <p className={styles.warning}><b>Only the sponsor can confirm this one.</b> {inPublic ? 'A request names no link that Allagio could look for.' : `Allagio can’t look inside your ${noun(kind)}.`} When you say it’s out, the sponsor has 7 days to confirm it. If they don’t, it doesn’t count as done, and you can open a dispute.</p>
          <div>
            <button type="submit" className={styles.send} disabled={busy}>Send my offer</button>
            <p className={styles.after}>If the sponsor says yes within 7 days, it’s a deal. Until then you can take your offer back.</p>
          </div>
          <p role="alert" className={styles.problem}>{problem && !['title', 'url', 'publish_on', 'price', 'return', 'keep', 'label', 'message'].includes(problem.field) ? problem.message : ''}</p>
        </form>
        <Asked request={request} text={text} spaces={spaces} />
      </section>
    </OwnerPage>
  )
}

export function AnswerPage({ id }: { id: string }) {
  const { data, error } = useOwnerData(useCallback(() => loadAnswer(id), [id]))
  const [wanted, setWanted] = useState<[string, string][]>()

  if (error) return <OwnerPage title={title} ground="noon"><Notice>This request could not be loaded. Try again in a moment.</Notice></OwnerPage>
  if (!data) return <OwnerPage title={title} ground="noon"><Notice>One moment.</Notice></OwnerPage>
  if (!data.request || wanted) return <Gone wanted={wanted} />
  return <AnswerForm request={data.request} spaces={data.spaces} tomorrow={data.tomorrow} onGone={setWanted} />
}
