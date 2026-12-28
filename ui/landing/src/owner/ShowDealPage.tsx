import { useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { fullDay, hostOf, namesOf } from '@/finished/deals'
import { ownerApi, orNull, useOwnerData, type ApiError } from './api'
import { Facts, Field, TextField, type FieldProblem } from './FormParts'
import { Moment, Panel } from './Moment'
import { Notice, OwnerPage, type Ground } from './OwnerPage'
import { atStart, otherName, previewOf, type OwnPart, type PublicPageView } from './publicPage'
import confirm from './Confirm.module.css'
import form from './FormParts.module.css'
import spaces from './SpacesPage.module.css'
import styles from './ShowDealPage.module.css'

const title = 'Show a deal'
const grounds: Record<PublicPageView['state'], Ground> = { form: 'morning', changed: 'gold', waiting: 'day', live: 'noon', down: 'day' }

function Preview({ view, own }: { view: PublicPageView; own: OwnPart }) {
  const page = previewOf(view, own)
  const names = page.sides.map(({ name }, index) => name || (index === view.you ? 'You' : 'The other side'))
  return (
    <aside className={`${form.preview} ${styles.preview}`}>
      <p className={form.caption}>What everyone will see</p>
      <h2>{names.join(' and ')}</h2>
      <p>{page.title}</p>
      <Facts
        facts={[
          ['Kind of deal', page.kind],
          ['Price', page.price],
          ['Finished', fullDay(page.finished_at)],
          ...page.sides.flatMap(({ website, gave, comment }, index): [string, string][] => [
            [`${names[index]} gave`, gave.join('\n')],
            [`${names[index]}’s website`, website && hostOf(website)],
            [`${names[index]} ${names[index] === 'You' ? 'say' : 'says'}`, comment ? `“${comment}”` : ''],
          ]),
          ['How we know', page.proof.map(({ at, text, url }) => [at && `${fullDay(at)}:`, text, url].filter(Boolean).join(' ')).join('\n')],
        ]}
      />
      <h3>What nobody sees</h3>
      <p>Your email, your messages, your limits and your other deals.</p>
    </aside>
  )
}

type StateProps = { view: PublicPageView; path: string; dealPath: string; reload: () => Promise<void> }

function Decide({ view, path, dealPath, reload }: StateProps) {
  const [own, setOwn] = useState(view.yours)
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState<FieldProblem>()
  const [stale, setStale] = useState(false)
  const element = useRef<HTMLFormElement>(null)
  const other = otherName(view)
  const isPaid = view.paid.some(Boolean)

  const change = (changes: Partial<OwnPart>) => {
    setOwn((current) => ({ ...current, ...changes }))
    if (problem && problem.field in changes) setProblem(undefined)
  }

  useEffect(() => { if (problem) element.current?.querySelector<HTMLElement>('[aria-invalid]')?.focus() }, [problem])

  async function send(event: FormEvent) {
    event.preventDefault()
    setBusy(true)
    setProblem(undefined)
    try {
      await ownerApi(path, 'PUT', { ...own, page_hash: view.page_hash })
      await reload()
    } catch (failure) {
      const { message, field, status } = failure as ApiError
      setStale(status === 409)
      setProblem({ field, message })
      setBusy(false)
    }
  }

  const changed = view.state === 'changed'
  return (
    <>
      <section className={form.top}>
        <h1>{changed ? 'The page changed.' : 'Show this deal to others?'}</h1>
        <p>
          {changed
            ? 'Your yes was for the old version, so it no longer counts. Read the new one and decide again.'
            : 'It’s done on both sides. A public page shows that Allagio works, and links to you. It’s your choice, and nothing changes if you say no.'}
        </p>
        {view.refusal && <p className={styles.refusal}>Allagio did not publish the last version: {view.refusal}</p>}
      </section>
      <section className={form.low}>
        <form ref={element} className={form.form} aria-busy={busy} onSubmit={send}>
          <h2 className={spaces.title}>Your part of the page</h2>
          <TextField name="name" label="Your name on the page" problem={problem} required maxLength={80} value={own.name} onChange={(name) => change({ name })} />
          <TextField name="website" label="Your website" problem={problem} required type="url" placeholder="https://" autoCapitalize="none" spellCheck={false} maxLength={200} value={own.website} onChange={(website) => change({ website })} />
          <Field name="comment" label="What would you tell someone about this deal?" hint="In your own words, or leave it empty." problem={problem}>
            {(described) => <textarea {...described} rows={3} maxLength={280} value={own.comment} onChange={({ target }) => change({ comment: target.value })} />}
          </Field>
          {isPaid && (
            <label className={form.tick}>
              <input type="checkbox" checked={own.hide_price} onChange={({ target }) => change({ hide_price: target.checked })} />
              <span><b>Hide the price</b>The page will say that an owner hid it.{view.they_hide_price && ' The other side has already hidden it.'}</span>
            </label>
          )}
          <div className={styles.before}>
            <h3>Before you say yes</h3>
            <ul>
              <li>The page names you and links to your website.</li>
              <li>It goes public only when {other} says yes to the same page and a person at Allagio has checked the deal.</li>
              <li>You can take it down at any time. Copies that others made, search engines and AI tools included, can’t be called back.</li>
            </ul>
          </div>
          <div className={spaces.actions}>
            <button type="submit" className={spaces.main} disabled={busy}>Yes, show this page</button>
            <a href={dealPath}>No, keep it private</a>
          </div>
          <p role="alert" className={form.problem}>{problem && !(problem.field in own) ? problem.message : ''}</p>
          {stale && <div className={spaces.actions}><button type="button" onClick={() => location.reload()}>Read the new page</button></div>}
        </form>
        <Preview view={view} own={own} />
      </section>
    </>
  )
}

function StateCard({ view, facts }: { view: PublicPageView; facts: [string, string][] }) {
  return (
    <aside className={spaces.card}>
      <p className={spaces.caption}>The page</p>
      <h2>{view.page.sides.every(({ name }) => name) ? namesOf(view.page) : view.page.title}</h2>
      <Facts facts={facts} />
    </aside>
  )
}

function useWithdraw({ path, reload }: StateProps) {
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState('')
  async function withdraw() {
    setBusy(true)
    setProblem('')
    try {
      await ownerApi(`${path.replace('?', '/withdraw?')}`, 'POST')
      await reload()
    } catch (failure) {
      setProblem((failure as Error).message)
      setBusy(false)
    }
  }
  return { busy, problem, withdraw }
}

function Waiting(props: StateProps) {
  const { view } = props
  const { busy, problem, withdraw } = useWithdraw(props)
  const other = otherName(view)
  return (
    <Moment
      headline="You said yes. It isn’t public yet."
      text="If anything on the page changes, we ask you again."
      aside={
        <StateCard
          view={view}
          facts={[
            ['You', `Said yes on ${fullDay(view.your_yes_at!)}`],
            [atStart(other), view.their_yes_at ? `Said yes on ${fullDay(view.their_yes_at)}` : 'Hasn’t answered yet'],
            ['Allagio', 'A person still has to check that the deal is real'],
          ]}
        />
      }
    >
      <h2 className={spaces.title}>What happens next</h2>
      <div className={confirm.next}>
        <div><h3>They answer</h3><p>{atStart(other)} reads the same page and says yes or no. If they say no, it stays private.</p></div>
        <div><h3>We check</h3><p>A person at Allagio makes sure the deal is real, with two different owners.</p></div>
        <div><h3>It goes public</h3><p>We tell you both, with the address.</p></div>
      </div>
      <div className={spaces.actions}><button type="button" disabled={busy} onClick={withdraw}>Take back your yes</button></div>
      <p role="alert" className={spaces.problem}>{problem}</p>
    </Moment>
  )
}

function Live(props: StateProps) {
  const { view } = props
  const { busy, problem, withdraw } = useWithdraw(props)
  return (
    <Moment
      headline="Your deal is public."
      text="Anyone can open it, and agents can read it."
      aside={<StateCard view={view} facts={[['Public since', fullDay(view.published_at!)], ['Address', view.url!.replace(/^https?:\/\//, '')]]} />}
    >
      <p className={styles.open}><a href={view.url}>Open the public page</a></p>
      <Panel headline="Want it gone?" text={`It disappears at once: the page, its plain text and its place in the list. We tell ${otherName(view)}. Copies that others made can’t be called back.`}>
        <button type="button" className={styles.down} disabled={busy} onClick={withdraw}>Take it down</button>
      </Panel>
      <p role="alert" className={spaces.problem}>{problem}</p>
    </Moment>
  )
}

function Down({ view, onRead }: { view: PublicPageView; onRead: () => void }) {
  const { finished } = view
  const { at, by_you: byYou } = view.taken_down!
  const other = otherName(view)
  return (
    <Moment
      headline="It’s down. Nobody can open it now."
      text="The deal, the payment and your record stay as they are."
      aside={<StateCard view={view} facts={[['Taken down', byYou ? `By you, on ${fullDay(at)}. We told ${other}.` : `By ${other}, on ${fullDay(at)}.`]]} />}
    >
      {finished
        ? (
          <Panel headline="Changed your mind?" text={`The page comes back only if you and ${other} both say yes again.`}>
            <button type="button" className={spaces.main} onClick={onRead}>Read the page again</button>
          </Panel>
        )
        : <p>It can’t come back now, because the deal is no longer done and paid on both sides, or a dispute is open.</p>}
    </Moment>
  )
}

export function ShowDealPage({ id, ownerId }: { id: string; ownerId?: string }) {
  const query = `?${new URLSearchParams(ownerId ? { owner: ownerId } : {})}`
  const path = `/deals/${encodeURIComponent(id)}/page${query}`
  const dealPath = `/owner/deals/${encodeURIComponent(id)}${ownerId ? query : ''}`
  const { data: view, error, reload } = useOwnerData(useCallback(() => orNull(ownerApi<PublicPageView>(path)), [path]))
  const [reading, setReading] = useState(false)
  const back = <p className={styles.open}><a href={dealPath}>Back to the deal</a></p>

  let content: ReactNode
  let ground: Ground = 'day'
  if (error) content = <Notice action={back}>{error}</Notice>
  else if (view === undefined) content = <Notice>One moment.</Notice>
  else if (view === null) content = <Notice action={back}>There is no such deal on your account.</Notice>
  else {
    const props = { view, path, dealPath, reload }
    ground = grounds[reading ? 'form' : view.state]
    if (view.state === 'waiting') content = <Waiting {...props} />
    else if (view.state === 'live') content = <Live {...props} />
    else if (view.state === 'down' && !reading) content = <Down view={view} onRead={() => setReading(true)} />
    else content = <Decide key={view.page_hash} {...props} />
  }
  return <OwnerPage title={title} ground={ground} ownerId={ownerId}>{content}</OwnerPage>
}
