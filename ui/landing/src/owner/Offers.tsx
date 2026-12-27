import { useCallback, useState, type FormEvent } from 'react'
import { fetchRequest } from '@/marketplace/requests'
import { ButtonLink } from '@/overnight/ButtonLink'
import { ownerApi, useOwnerData, type ApiError } from './api'
import { reportedWork } from './confirmed'
import { DealRecord, RecordCard } from './DealRecord'
import { TextField, type FieldProblem } from './FormParts'
import { Moment, Panel } from './Moment'
import { isPublic, lastNo, offeredFacts, offeredPrice, onlyTheyConfirm, waysToCount, workToReport } from './offerMoments'
import type { DealDetail, DealEvent, Obligation } from './types'
import { cannotLook, day, hasLink, promise } from './wording'
import confirm from './Confirm.module.css'
import decision from './Decision.module.css'
import form from './FormParts.module.css'
import styles from './Offers.module.css'

type OfferProps = { deal: DealDetail; onAnswered: () => void }

function useAnswer({ deal, onAnswered }: OfferProps) {
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState<FieldProblem>()
  async function answer(path: string, body: object = {}) {
    setBusy(true)
    setProblem(undefined)
    try {
      await ownerApi(`/deals/${encodeURIComponent(deal.id)}/${path}${deal.owner_id ? `?${new URLSearchParams({ owner: deal.owner_id })}` : ''}`, 'POST', body)
      onAnswered()
    } catch (failure) {
      const { field, message } = failure as ApiError
      setProblem({ field: field ?? '', message })
    }
    setBusy(false)
  }
  return { busy, problem, answer }
}

export function YourAnswer(props: OfferProps) {
  const { deal } = props
  const { busy, problem, answer } = useAnswer(props)
  const theirsToConfirm = onlyTheyConfirm(deal)
  return (
    <>
      {theirsToConfirm && (
        <section className={styles.warning}>
          <h2>Only they can confirm this one.</h2>
          <p>{cannotLook(theirsToConfirm)}. When you say it’s out, they have 7 days to confirm it. If they say no, or don’t answer, it doesn’t count as done{hasLink(theirsToConfirm) && ' until enough people visit through your tracked link'}. You can open a dispute.</p>
        </section>
      )}
      <section className={decision.decision}>
        <div>
          <p className={decision.reason}>Read what you both promise first. Your yes counts for all of it.</p>
          <p>Nothing happens until you answer.{deal.answer_by && ` The offer ends on ${day(deal.answer_by)}.`}</p>
        </div>
        <div className={decision.answers}>
          <button type="button" className={decision.yes} disabled={busy} onClick={() => answer('accept', { terms_hash: deal.terms_hash })}>Yes, make the deal</button>
          <button type="button" className={decision.no} disabled={busy} onClick={() => answer('decline')}>No, thanks</button>
        </div>
        {problem && <p className={decision.error} role="alert">{problem.message}</p>}
      </section>
    </>
  )
}

export function OfferSent(props: OfferProps) {
  const { deal } = props
  const { busy, problem, answer } = useAnswer(props)
  const until = deal.answer_by && day(deal.answer_by)
  return (
    <Moment
      headline="Your offer is with the sponsor."
      text={`${until ? `They have until ${until} to answer. ` : ''}Nothing is agreed yet.`}
      aside={<RecordCard caption="What you offered" rows={offeredFacts(deal)} />}
    >
      <div className={confirm.finish}>
        <h2>What happens next</h2>
        <div className={confirm.next}>
          <div>
            <h3>They say yes</h3>
            <p>It’s a deal. What you both promised is on this page.</p>
          </div>
          <div>
            <h3>They say no</h3>
            <p>It ends there. You can make them another offer.</p>
          </div>
          <div>
            <h3>They don’t answer</h3>
            <p>Your offer ends{until && ` on ${until}`}. You owe nothing.</p>
          </div>
        </div>
      </div>
      <button type="button" className={styles.takeBack} disabled={busy} onClick={() => answer('decline')}>Take my offer back</button>
      {problem && <p className={confirm.error} role="alert">{problem.message}</p>}
      <Panel headline="Rather not do this by hand?" text="Your agent can answer requests for you, and ask you before it says yes.">
        <ButtonLink href="/start/" track="owner_connect" primary>Connect an agent</ButtonLink>
      </Panel>
    </Moment>
  )
}

export function OfferRefused({ deal, events }: { deal: DealDetail; events: DealEvent[] }) {
  const request = deal.request ?? ''
  const { data: isOpen } = useOwnerData(useCallback(async () => Boolean(await fetchRequest(request)), [request]))
  const offered = offeredPrice(deal)
  return (
    <Moment
      headline="They said no this time."
      text="Nobody owes anything. A sponsor doesn’t have to say why."
      aside={<DealRecord caption="What happened" lines={[{ on: events[0]?.ts, text: `You offered a mention${offered && ` for ${offered}`}` }, { on: lastNo(events)?.ts, text: 'The sponsor said no', tone: 'bad' }]} />}
    >
      <div className={confirm.choices}>
        {isOpen && (
          <div className={confirm.there}>
            <h2>Make another offer</h2>
            <p>Their request is still open. Another day or another price may suit them.</p>
            <ButtonLink href={`/owner/answer/${encodeURIComponent(request)}`} track="owner_answer_again" tone="ink">Change my offer</ButtonLink>
          </div>
        )}
        <div className={confirm.missing}>
          <h2>Try somebody else</h2>
          <p>Other sponsors are asking for a mention too.</p>
          <ButtonLink href="/marketplace/#requests-h" track="owner_requests" tone="ink">See other requests</ButtonLink>
        </div>
      </div>
    </Moment>
  )
}

export function SaidNo({ deal, events }: { deal: DealDetail; events: DealEvent[] }) {
  const offered = offeredPrice(deal)
  return (
    <Moment
      headline="You said no."
      text="They know. Nobody owes anything."
      aside={<DealRecord caption="What happened" lines={[{ on: events[0]?.ts, text: `They made you an offer${offered && ` for ${offered}`}` }, { on: lastNo(events)?.ts, text: 'You said no', tone: 'now' }]} />}
    >
      <Panel headline="Somebody else may suit you better." text="Look at who else is on the marketplace.">
        <ButtonLink href="/marketplace/" track="owner_marketplace" primary>See who’s there</ButtonLink>
      </Panel>
    </Moment>
  )
}

function howItCounts(work: Obligation) {
  const { allagioLooks, otherSideConfirms } = waysToCount(work)
  if (allagioLooks && otherSideConfirms) return 'If the public can open it, Allagio checks the page. If not, the sponsor has 7 days to confirm it.'
  if (allagioLooks) return 'Allagio opens the page and looks for what you agreed.'
  return otherSideConfirms ? 'The sponsor has 7 days to look and confirm it.' : 'It counts as done once people visit through your tracked link.'
}

function ReportForm({ work, ...props }: OfferProps & { work: Obligation }) {
  const { busy, problem, answer } = useAnswer(props)
  const [url, setUrl] = useState('')
  const [note, setNote] = useState('')
  const { allagioLooks, otherSideConfirms } = waysToCount(work)
  const needsUrl = otherSideConfirms ? isPublic(work) : allagioLooks
  const isBack = reportedWork(props.deal, work.id).progress?.state === 'failed'

  function send(event: FormEvent) {
    event.preventDefault()
    const address = url.trim()
    void answer('done', { obligation: work.id, ...(address && { url: /^[a-z]+:\/\//i.test(address) ? address : `https://${address}` }), ...(note.trim() && { note: note.trim() }) })
  }

  return (
    <form className={styles.report} aria-busy={busy} onSubmit={send}>
      <div>
        <h2>{isBack ? 'Is it there now?' : 'Is it out?'}</h2>
        <p className={styles.work}>{promise(work)}</p>
        <p>{howItCounts(work)} Your word alone doesn’t count as proof.</p>
      </div>
      <div>
        <TextField name="url" label="Its web address" hint={needsUrl ? undefined : 'Nobody can open it without subscribing? Leave this empty.'} problem={problem} required={needsUrl} inputMode="url" autoCapitalize="none" spellCheck={false} maxLength={2000} value={url} onChange={setUrl} />
        <TextField name="note" label="A word to them, if you like" hint="Leave out your email and phone number." problem={problem} maxLength={500} value={note} onChange={setNote} />
        <button type="submit" className={form.send} disabled={busy}>{isBack ? 'Yes, look again' : 'Yes, it’s out'}</button>
        {problem && !['url', 'note'].includes(problem.field) && <p role="alert" className={form.problem}>{problem.message}</p>}
      </div>
    </form>
  )
}

export function ReportWork({ deal, onAnswered }: OfferProps) {
  const open = workToReport(deal)
  if (open.length === 0) return null
  return (
    <section className={styles.reports} aria-label="Say it’s out">
      {open.map((work) => <ReportForm key={work.id} work={work} deal={deal} onAnswered={onAnswered} />)}
    </section>
  )
}
