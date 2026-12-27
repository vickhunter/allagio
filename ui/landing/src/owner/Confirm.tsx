import { useState } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { CopyLine } from '@/overnight/CopyLine'
import { ownerApi } from './api'
import { isYours, recordOf, reportedWork, whatIsDue } from './confirmed'
import { Moment } from './Moment'
import { Payments } from './Payments'
import { DealRecord } from './DealRecord'
import type { Confirmation, DealDetail, DealEvent, ObligationProgress } from './types'
import { cannotLook, day, isOverdue, money, promise, promiseDetails } from './wording'
import styles from './Confirm.module.css'

type MomentProps = { deal: DealDetail; events: DealEvent[]; onAnswered: () => void }
type AskedProps = MomentProps & { asked: Confirmation }

export function AskConfirm({ deal, asked, onAnswered }: AskedProps) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const { work, progress } = reportedWork(deal, asked.obligation)
  const due = whatIsDue(deal, asked.obligation)
  const reported = progress?.reported_at ? ` on ${day(progress.reported_at)}` : ''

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

  const promised = work && (
    <div className={styles.promised}>
      <h2>What they promised</h2>
      <ul>{[promise(work), ...promiseDetails(work, deal.terms?.disclosure?.label)].map((line) => <li key={line}>{line}</li>)}</ul>
      {progress?.url && <ButtonLink href={progress.url} track="owner_reported" tone="line">Open the post</ButtonLink>}
    </div>
  )

  return (
    <Moment headline="Did they do it?" text={`${deal.title}. They reported it${reported}. ${cannotLook(work)}, so only you can say.`} aside={promised}>
      <div className={styles.choices}>
        <div className={styles.there}>
          <h2>It’s there</h2>
          <p>{!due ? 'It counts as done.' : due.allDone ? `You owe ${due.sum}${due.by}, straight to them.` : `It counts as done. You owe ${due.sum} once the rest is done too.`}</p>
          <button type="button" className={styles.button} disabled={busy} onClick={() => answer(true)}>Yes, it’s done</button>
        </div>
        <div className={styles.missing}>
          <h2>It isn’t, or it’s not what you agreed</h2>
          <p>{due ? 'You owe nothing for it.' : 'It doesn’t count as done.'} They can dispute your answer.</p>
          <button type="button" className={styles.button} disabled={busy} onClick={() => answer(false)}>No, it isn’t</button>
        </div>
      </div>
      {error && <p className={styles.error} role="alert">{error}</p>}
      <p className={styles.deadline}><b>{isOverdue(asked) ? 'The 7 days are over, but you can still answer.' : `Please answer by ${day(asked.by)}.`}</b> Silence is never a yes. You can’t change your answer afterwards.</p>
    </Moment>
  )
}

export function Confirmed({ deal, events, onAnswered, confirmed }: MomentProps & { confirmed: ObligationProgress }) {
  const { work } = reportedWork(deal, confirmed.id)
  const mine = isYours(deal, work)
  const open = deal.payouts?.filter(({ state }) => state !== 'paid') ?? []
  const paid = open.length === 0 && Boolean(deal.payouts?.length)
  const [only] = open.length === 1 ? open : []
  const start = mine ? 'They confirmed it.' : 'You confirmed it.'
  const headline = paid ? 'Done, and paid.' : only?.state === 'payable' ? `${start} ${money(only.amount)} is due.` : start
  const text = mine
    ? `They looked for themselves and said yes${confirmed.answered_at ? ` on ${day(confirmed.answered_at)}` : ''}.`
    : 'They know. It’s on the record as your word, not as something Allagio checked.'
  const lines = recordOf(deal, events, confirmed.id, { on: confirmed.answered_at, text: start.slice(0, -1), tone: 'now' })
  return (
    <Moment headline={headline} text={`${deal.title}. ${text}`} aside={<DealRecord lines={lines} />}>
      {open.length > 0 && <Payments deal={deal} onAnswered={onAnswered} />}
    </Moment>
  )
}

export function Denied({ deal, events, denied }: MomentProps & { denied: ObligationProgress }) {
  const { work } = reportedWork(deal, denied.id)
  const due = whatIsDue(deal, denied.id)
  const mine = isYours(deal, work)
  const lines = recordOf(deal, events, denied.id, { on: denied.answered_at, text: mine ? 'They said it didn’t happen' : 'You said it didn’t happen', tone: 'bad' })
  const text = mine
    ? `${due ? `So ${due.sum} isn’t due for now` : 'So it doesn’t count as done for now'}. Allagio couldn’t look for itself, and this doesn’t count against your reputation.`
    : `${due ? 'You owe nothing for it now' : 'It doesn’t count as done'}. They know, and can dispute your answer.`
  return (
    <Moment headline={mine ? 'They say it didn’t happen.' : 'You said it didn’t happen.'} text={`${deal.title}. ${text}`} aside={<DealRecord lines={lines} />}>
      {mine ? <Dispute deal={deal} obligation={denied.id} /> : (
        <div className={styles.finish}>
          <h2>Finished with this one?</h2>
          <p>To call the deal off, paste this into your agent. If you do nothing, it stays open.</p>
          <CopyLine text={`On Allagio, call off deal ${deal.id}.`} />
        </div>
      )}
    </Moment>
  )
}

export function NoAnswer({ deal, events, asked }: AskedProps) {
  const due = whatIsDue(deal, asked.obligation)
  const lines = recordOf(deal, events, asked.obligation, { on: asked.by, text: 'No answer from them', tone: 'bad' })
  return (
    <Moment
      headline="They never answered."
      text={`${deal.title}. They had 7 days to confirm it. Silence isn’t a yes, so ${due ? `${due.sum} isn’t due yet` : 'it doesn’t count as done yet'}. They can still answer, and you can open a dispute.`}
      aside={<DealRecord lines={lines} />}
    >
      <Dispute deal={deal} obligation={asked.obligation} />
    </Moment>
  )
}

export function WaitingForConfirm({ deal, events, asked }: AskedProps) {
  const { work } = reportedWork(deal, asked.obligation)
  const due = whatIsDue(deal, asked.obligation)
  const allReported = deal.terms?.obligations?.filter((obligation) => obligation.action !== 'pay' && isYours(deal, obligation))
    .every(({ id }) => ['claimed', 'verified', 'waived'].includes(reportedWork(deal, id).progress?.state ?? ''))
  const lines = recordOf(deal, events, asked.obligation, { on: asked.by, text: 'Last day for their answer', tone: 'now' })
  return (
    <Moment
      headline={allReported ? 'Your part is done. Now they confirm it.' : 'You reported it. Now they confirm it.'}
      text={`${deal.title}. ${cannotLook(work)}, so we asked them. They have until ${day(asked.by)}.`}
      aside={<DealRecord lines={lines} />}
    >
      <div className={styles.finish}>
        <h2>What happens next</h2>
        <div className={styles.next}>
          <div>
            <h3>They say yes</h3>
            <p>{!due ? 'It counts as done.' : due.allDone ? `${due.sum} is due${due.by}, straight to you.` : `It counts as done. ${due.sum} is due once the rest is done too.`}</p>
          </div>
          <div>
            <h3>They say no</h3>
            <p>{due ? 'Nothing is due for now.' : 'It doesn’t count as done for now.'} You can dispute it.</p>
          </div>
          <div>
            <h3>They say nothing</h3>
            <p>That isn’t a yes. After {day(asked.by)} you can open a dispute.</p>
          </div>
        </div>
        {work?.proof?.includes('link') && <p className={styles.note}>Visits through your tracked link prove it too. Then nobody has to answer.</p>}
      </div>
    </Moment>
  )
}

function Dispute({ deal, obligation }: { deal: DealDetail; obligation: string }) {
  const { work } = reportedWork(deal, obligation)
  return (
    <div className={styles.finish}>
      <h2>Did you do it? Open a dispute.</h2>
      <p>Paste this into your agent, and add what shows it, such as a link or a screenshot.</p>
      <CopyLine text={`On Allagio, open a dispute on deal ${deal.id}. I did what we agreed: `} />
      {work?.proof?.includes('link') && <p className={styles.note}>Visits through your tracked link still prove it, even without their yes.</p>}
    </div>
  )
}
