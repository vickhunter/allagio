import { useState, type ReactNode } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { CopyLine } from '@/overnight/CopyLine'
import { attested, isYours, recordOf, reportedWork } from './confirmed'
import { DealRecord } from './DealRecord'
import { AnswerForm, OpenForm, Problem, ReviewForm, useDispute } from './DisputeForms'
import { claimText, dealHref, disputableParts, disputeRecord, endingNews, lastReview, linksIn, momentOf, moneyFor, openDisputeHref, partName, reviewUntil, sentence, theirProposal, wayOutNames, wayOutText, type DisputeMoment } from './disputes'
import { Moment } from './Moment'
import type { Ground } from './OwnerPage'
import type { DealDetail, DealEvent, Dispute, WayOut } from './types'
import { day, isOverdue } from './wording'
import styles from './Dispute.module.css'

type DisputeProps = { deal: DealDetail; dispute: Dispute; onDone: () => void }

const grounds: Record<DisputeMoment, Ground> = {
  asked: 'morning', theirs: 'morning', suggested: 'morning', sent: 'day', yours: 'day', talking: 'day',
  gone: 'missing', failed: 'missing', stands: 'missing', unreadable: 'day', reviewing: 'day', withdrawn: 'day', unsettled: 'day', unpaid: 'day',
  back: 'noon', found: 'noon', settled: 'noon', corrected: 'noon',
}

export const disputeGround = (deal: DealDetail, dispute: Dispute) => grounds[momentOf(deal, dispute)]

function Three({ items }: { items: [string, ReactNode][] }) {
  return <div className={styles.three}>{items.map(([title, text]) => <div key={title}><h3>{title}</h3><p>{text}</p></div>)}</div>
}

function Panel({ title, text, children }: { title: string; text: string; children?: ReactNode }) {
  return (
    <div className={styles.panel}>
      <div><h2>{title}</h2><p>{text}</p></div>
      {children}
    </div>
  )
}

function Proposal({ deal, dispute, wayOut, title }: { deal: DealDetail; dispute: Dispute; wayOut: WayOut; title: string }) {
  return (
    <figure className={styles.card}>
      <figcaption>{title}</figcaption>
      <h2>{wayOutNames[wayOut]}</h2>
      <p>{wayOutText(deal, dispute.obligation, wayOut)}</p>
    </figure>
  )
}

function TheirWords({ deal, dispute }: { deal: DealDetail; dispute: Dispute }) {
  const words = dispute.notes.findLast(({ by, text }) => by === 'them' && text)?.text
  const [link] = linksIn(dispute)
  return (
    <figure className={styles.card}>
      <figcaption>What they say</figcaption>
      {words && <blockquote>“{words}”</blockquote>}
      <dl>
        <div><dt>What’s wrong</dt><dd>{claimText(dispute.claim, partName(reportedWork(deal, dispute.obligation).work))}</dd></div>
        {dispute.way_out && dispute.agreed_by.includes('them') && <div><dt>What would put it right</dt><dd>{wayOutText(deal, dispute.obligation, dispute.way_out)}</dd></div>}
      </dl>
      {link && <ButtonLink href={link} track="owner_dispute_link" tone="line">Open their link</ButtonLink>}
    </figure>
  )
}

export function Said({ dispute }: { dispute: Dispute }) {
  const said = dispute.notes.filter(({ text, evidence }) => text || evidence?.length)
  if (said.length === 0) return null
  return (
    <section className={styles.said}>
      <h2>What was said</h2>
      <ul>
        {said.map(({ by, at, text, evidence = [] }) => (
          <li key={by + at + text}>
            <b>{{ you: 'You', them: 'They', allagio: 'Allagio' }[by]}, {day(at)}</b>
            {text && <p>{text}</p>}
            {evidence.map(({ url }) => url?.startsWith('https://') && <a key={url} href={url} rel="noreferrer nofollow">{url}</a>)}
          </li>
        ))}
      </ul>
    </section>
  )
}

function Withdraw({ deal, dispute, onDone }: DisputeProps) {
  const { busy, error, send } = useDispute(deal, onDone)
  if (!dispute.can.includes('withdraw')) return null
  return (
    <>
      <button type="button" className={styles.link} disabled={busy} onClick={() => send('dispute', { action: 'withdraw', dispute: dispute.id })}>Withdraw the dispute</button>
      <Problem>{error}</Problem>
    </>
  )
}

type OfferProps = DisputeProps & { wayOut: WayOut; suggested?: boolean; note: string }

function Offer({ deal, dispute, onDone, wayOut, suggested = false, note }: OfferProps) {
  const [other, setOther] = useState(false)
  const { busy, error, send } = useDispute(deal, onDone)
  if (other) return <AnswerForm deal={deal} dispute={dispute} onDone={onDone} />
  return (
    <>
      <div className={styles.two}>
        <div>
          <h2>{suggested ? 'Propose it' : 'Agree'}</h2>
          <p>{suggested ? 'We send it to them. It counts only when they agree too.' : `${wayOutText(deal, dispute.obligation, wayOut)} Then the dispute is settled.`}</p>
          <button type="button" className={styles.ink} disabled={busy} onClick={() => send('dispute', { action: 'respond', dispute: dispute.id, remedy: wayOut })}>{suggested ? 'Yes, propose it' : 'Yes, I agree'}</button>
        </div>
        <div>
          <h2>{suggested ? 'Not this' : 'Something else'}</h2>
          <p>{suggested ? 'Choose another way out yourself.' : 'Choose another way out. They have to agree too.'}</p>
          <button type="button" className={styles.line} disabled={busy} onClick={() => setOther(true)}>{suggested ? 'Choose another' : 'Propose something else'}</button>
        </div>
      </div>
      <Problem>{error}</Problem>
      <p className={styles.note}>{note}</p>
    </>
  )
}

function Change({ deal, dispute, onDone, label }: DisputeProps & { label: string }) {
  const [open, setOpen] = useState(false)
  if (!dispute.can.includes('respond')) return null
  return open
    ? <div className={styles.more}><AnswerForm deal={deal} dispute={dispute} onDone={onDone} /></div>
    : <button type="button" className={styles.link} onClick={() => setOpen(true)}>{label}</button>
}

const goElsewhere: [string, string] = ['Go elsewhere', 'This is a record, not a court ruling. You’re both free to go to a mediator or a court.']

export function DisputeMomentView(props: DisputeProps) {
  const { deal, dispute, onDone } = props
  const [asking, setAsking] = useState(false)
  const moment = momentOf(deal, dispute)
  const { work, progress } = reportedWork(deal, dispute.obligation)
  const mine = isYours(deal, work)
  const part = partName(work)
  const sum = moneyFor(deal, dispute.obligation)
  const review = lastReview(dispute)
  const ends = day(dispute.ends_at)
  const record = <DealRecord lines={disputeRecord(deal, dispute)} />
  const theirOffer = theirProposal(dispute)
  const yourOffer = dispute.agreed_by.includes('you') && dispute.way_out
  const pending = yourOffer && <p className={styles.lead}>You proposed: {wayOutNames[yourOffer].toLowerCase()}. It counts when they agree. Until then, nothing changes.</p>
  const changeLabel = yourOffer ? 'Propose something else' : 'Propose another way out'
  const canReview = dispute.can.includes('review')
  const askAgain = canReview && <button type="button" className={styles.link} onClick={() => setAsking(true)}>Ask a person to look again</button>

  if (asking) {
    return (
      <Moment headline="Was this check wrong?" text={`Ask a person at Allagio to look again. You can ask until ${reviewUntil(dispute)}.`} aside={record}>
        <ReviewForm deal={deal} dispute={dispute} again={Boolean(review)} onDone={() => { setAsking(false); onDone() }} />
      </Moment>
    )
  }

  switch (moment) {
    case 'asked':
      return (
        <Moment headline="They opened a dispute." text={`${deal.title}. Please answer by ${day(dispute.answer_by ?? dispute.ends_at)}. The dispute ends on ${ends}.`} aside={<TheirWords deal={deal} dispute={dispute} />}>
          <AnswerForm deal={deal} dispute={dispute} onDone={onDone} />
          <p className={styles.note}>No answer is never a yes, and never an admission. If it isn’t settled, you both see that no answer came.</p>
        </Moment>
      )
    case 'sent':
      return (
        <Moment headline="They have 7 days to answer." text={`${deal.title}. We told them, and we remind them before ${day(dispute.answer_by ?? dispute.ends_at)}.`} aside={record}>
          <h2 className={styles.title}>What happens next</h2>
          <Three items={[
            ['They agree', 'It’s settled, and you both do what you agreed.'],
            ['They propose something else', 'You choose. It counts only when you both agree.'],
            ['They say nothing', 'That’s never a yes, and never an admission. If Allagio can’t check it, it ends as not settled, and you both see that no answer came.'],
          ]} />
          {mine && work?.proof?.includes('link') && <p className={styles.note}>Visits by different people through your tracked link still prove {part}.</p>}
          <Withdraw {...props} />
        </Moment>
      )
    case 'talking':
      return (
        <Moment headline="Nothing is agreed yet." text={`${deal.title}. Either of you can propose a way out. The dispute ends on ${ends}.`} aside={dispute.opened_by === 'them' ? <TheirWords deal={deal} dispute={dispute} /> : record}>
          <AnswerForm deal={deal} dispute={dispute} onDone={onDone} />
          <Withdraw {...props} />
        </Moment>
      )
    case 'yours':
      return (
        <Moment headline={`You proposed: ${wayOutNames[dispute.way_out!].toLowerCase()}.`} text={`${deal.title}. It counts when they agree. Until then, nothing changes.`} aside={<Proposal deal={deal} dispute={dispute} wayOut={dispute.way_out!} title="Your proposal" />}>
          <Panel title="Now it’s up to them." text={`They can agree or propose something else. The dispute ends on ${ends}.`} />
          <Change {...props} label="Propose something else" />
          <Withdraw {...props} />
        </Moment>
      )
    case 'theirs':
      return (
        <Moment headline={`They propose: ${wayOutNames[theirOffer!].toLowerCase()}.`} text={`${deal.title}. It counts when you agree. Until then, nothing changes.`} aside={<Proposal deal={deal} dispute={dispute} wayOut={theirOffer!} title="Their proposal" />}>
          <Offer {...props} wayOut={theirOffer!} note={`${dispute.repair_by && mine ? `You can still put ${part} back by ${day(dispute.repair_by)}. ` : ''}The dispute ends on ${ends}. If you don’t answer, nothing is agreed.`} />
          <Withdraw {...props} />
        </Moment>
      )
    case 'suggested': {
      const same = theirOffer === dispute.suggested
      return (
        <Moment headline="Your agent suggests a way out." text={`${deal.title}. It hasn’t agreed to anything. It waits for your yes.`} aside={<Proposal deal={deal} dispute={dispute} wayOut={dispute.suggested!} title={same ? 'They propose it, and your agent would agree' : 'Your agent’s suggestion'} />}>
          {theirOffer && !same && <p className={styles.lead}>They propose something: {wayOutNames[theirOffer].toLowerCase()}. {wayOutText(deal, dispute.obligation, theirOffer)}</p>}
          {dispute.repair_by && mine && !dispute.ended_at && <p className={styles.lead}>{sentence(part)} is gone. You can still put it back by {day(dispute.repair_by)}, and nothing is held against you.{work?.content?.copy && ` The text was: “${work.content.copy}”`}</p>}
          <Offer {...props} wayOut={dispute.suggested!} suggested={!same} note={`Your agent can suggest a way out. It never decides a dispute.${dispute.ended_at ? '' : ` This one ends on ${ends}.`}`} />
          <Withdraw {...props} />
        </Moment>
      )
    }
    case 'gone': {
      const until = day(dispute.repair_by!)
      if (!mine) {
        return (
          <Moment headline={`Their ${part.replace('the ', '')} is gone.`} text={`${deal.title}. Nothing is due for it until this is clear. They have until ${until} to put it back.`} aside={record}>
            <h2 className={styles.title}>What happens next</h2>
            <Three items={[
              ['They put it back', `The deal goes on. ${progress?.keep_until ? 'It runs longer by the days it was missing.' : ''}`],
              ['They don’t', 'This part has failed. You no longer owe unpaid money for it.'],
              ['You do nothing', 'That’s fine. Allagio looks again by itself and tells you both.'],
            ]} />
            {pending}
            <Change {...props} label={changeLabel} />
          </Moment>
        )
      }
      const { copy, brief } = work?.content ?? {}
      return (
        <Moment headline={`Your ${part.replace('the ', '')} is gone.`} text={`${deal.title}. Allagio looked twice, at least a day apart. Put it back by ${until}.`} aside={record}>
          <h2 className={styles.title}>Put this back</h2>
          {copy ? <CopyLine text={copy} /> : brief && <p className={styles.lead}>{brief}</p>}
          <p className={styles.note}>{work?.destination ? `With the link to ${work.destination}` : 'With what you agreed'}{deal.terms?.disclosure?.label ? ` and the label “${deal.terms.disclosure.label}”` : ''}. Allagio looks again and tells you both.</p>
          <Three items={[
            ['You put it back', `The dispute closes and nothing is held against you. ${progress?.keep_until ? 'It runs longer by the days it was missing.' : ''}`],
            ['You don’t', 'This part has failed. Unpaid money for it is no longer due.'],
            ['Was Allagio wrong?', 'If this part fails, you have 30 days to ask a person at Allagio to look again.'],
          ]} />
          {pending}
          <Change {...props} label={changeLabel} />
        </Moment>
      )
    }
    case 'unreadable':
      return (
        <Moment
          headline="We can’t open the page right now."
          text={`${deal.title}. Allagio looked twice before, and ${part} wasn’t there. ${mine ? 'Make sure that everyone can open the page' : 'They have to make the page open again'} by ${day(dispute.repair_by!)}, or this part has failed.`}
          aside={record}
        >
          <Unreadable mine={mine} />
          {pending}
          <Change {...props} label={changeLabel} />
        </Moment>
      )
    case 'back':
      return (
        <Moment headline="It’s back. The deal goes on." text={`${deal.title}. Allagio found ${part} again on ${day(dispute.ended_at!)}.${mine ? ' Nothing is held against you.' : ''}`} aside={record}>
          {progress?.keep_until
            ? <Panel title={`It now runs until ${day(progress.keep_until)}.`} text={`That’s longer by the days it was missing. ${mine ? 'You’re paid as agreed. If it goes missing again, this part has failed.' : 'What you pay stays the same.'}`} />
            : <Panel title="What you agreed stays the same." text={mine ? 'If it goes missing again, this part has failed.' : 'Allagio keeps looking.'} />}
        </Moment>
      )
    case 'failed':
      return (
        <Moment
          headline={dispute.repair_by ? 'It wasn’t put back.' : `Checked. ${sentence(part)} isn’t there.`}
          text={`${deal.title}. This part of the deal has failed${sum ? `, and unpaid money for it is no longer due` : ''}.`}
          aside={record}
        >
          <h2 className={styles.title}>What this means</h2>
          <Three items={[
            ['The rest of the deal', 'It goes on without this part.'],
            mine
              ? ['Your reputation', 'A failed check lowers it. The two of you can’t agree to remove that.']
              : ['Already paid?', 'Allagio never holds the money, so it can’t bring it back. Ask them.'],
            canReview
              ? ['Was Allagio wrong?', <>You have until {reviewUntil(dispute)} to ask.<br />{askAgain}</>]
              : ['What’s on the record', `Allagio looked, and ${part} wasn’t there. That is all it says.`],
          ]} />
        </Moment>
      )
    case 'found':
      return (
        <Moment headline={`Checked. ${sentence(part)} is there.`} text={`${deal.title}. Allagio opened the page and found what you agreed. The dispute is over.`} aside={record}>
          {canReview && (
            <Panel title="Was the check wrong?" text={`Until ${reviewUntil(dispute)} you can ask a person at Allagio to look again. Allagio checks what is on the page, not how good it is.`}>
              <button type="button" className={styles.line} onClick={() => setAsking(true)}>Ask for another look</button>
            </Panel>
          )}
        </Moment>
      )
    case 'settled':
      return (
        <Moment headline={dispute.way_out ? 'Settled. You both agreed.' : 'Settled. It’s confirmed.'} text={`${deal.title}. ${dispute.way_out ? wayOutText(deal, dispute.obligation, dispute.way_out) : 'The work counts as done.'}`} aside={record}>
          <Panel title={dispute.way_out ? wayOutNames[dispute.way_out] : 'The deal goes on.'} text="The dispute counts against nobody." />
        </Moment>
      )
    case 'withdrawn':
      return (
        <Moment headline="The dispute was withdrawn." text={`${deal.title}. ${dispute.opened_by === 'you' ? 'You' : 'They'} took it back on ${day(dispute.ended_at!)}. The deal goes on.`} aside={record}>
          <Panel title="It counts against nobody." text="The dispute stays on the record as withdrawn. What you agreed hasn’t changed." />
        </Moment>
      )
    case 'unsettled':
    case 'unpaid': {
      const silent = Boolean(dispute.answer_by) && !dispute.answered_at
      const unpaid = moment === 'unpaid'
      const sent = deal.payouts?.some(({ obligation, state }) => obligation === dispute.obligation && state === 'sent')
      const headline = unpaid ? 'The payment isn’t confirmed.' : silent ? 'Not settled. No answer came.' : 'Not settled. Nobody is blamed.'
      const text = unpaid
        ? `You didn’t agree about the ${sum ?? 'payment'} by ${day(dispute.ended_at!)}. That never undoes the work.`
        : silent
          ? `${dispute.opened_by === 'you' ? 'They' : 'You'} didn’t answer. That’s never a yes, and never an admission. ${sentence(part)} is neither done nor cancelled.`
          : `You didn’t agree by ${day(dispute.ended_at!)}. ${sentence(part)} is shown as not settled, neither done nor cancelled.`
      return (
        <Moment headline={headline} text={`${deal.title}. ${text}`} aside={record}>
          <h2 className={styles.title}>What you can still do</h2>
          <Three items={[
            unpaid
              ? ['It arrives after all', mine ? 'When they say so, the payment is confirmed.' : sent ? 'Say so below, and the payment is confirmed.' : 'Once they say they paid, you can confirm it below.']
              : ['Finish the rest', `The rest of the deal goes on and can be completed without ${part}. We stop the reminders about it.`],
            ['Settle it later', unpaid ? 'You can still agree. Allagio never holds the money, so it can’t collect it.' : 'You can still add proof or agree. Visits through the tracked link still count.'],
            goElsewhere,
          ]} />
          {theirOffer
            ? <div className={styles.more}><p className={styles.lead}>They still propose: {wayOutNames[theirOffer].toLowerCase()}.</p><Offer {...props} wayOut={theirOffer} note="If you don’t answer, nothing changes." /></div>
            : <Change {...props} label="Propose a way out" />}
        </Moment>
      )
    }
    case 'reviewing':
      return (
        <Moment headline="A person is looking at it." text={`${deal.title}. You get the answer, with the reason, by ${day(review!.answer_by)}.`} aside={record}>
          <Panel title="If the check was wrong, we correct the record." text="That includes reputation and what is due." />
        </Moment>
      )
    case 'corrected':
      return (
        <Moment headline="The check was wrong. It’s corrected." text={`${deal.title}. A person at Allagio looked again on ${day(review!.answered_at!)}.`} aside={<Reason>{review!.answer}</Reason>}>
          <Panel title="The record is corrected." text={dispute.found ? `${sentence(part)} counts as there. What is due follows the deal again, and the failed check no longer lowers a reputation.` : `${sentence(part)} no longer counts as there, and unpaid money for it is no longer due.`} />
        </Moment>
      )
    case 'stands':
      return (
        <Moment headline="The check was right. It stands." text={`${deal.title}. A person at Allagio looked again on ${day(review!.answered_at!)}.`} aside={<Reason>{review!.answer}</Reason>}>
          <Panel title="Do you have new evidence?" text="Only that opens it again. This is a record, not a court ruling, so you’re free to go to a mediator or a court.">
            {canReview && <button type="button" className={styles.line} onClick={() => setAsking(true)}>Add new evidence</button>}
          </Panel>
        </Moment>
      )
  }
}

function Reason({ children }: { children?: string }) {
  return (
    <figure className={styles.card}>
      <figcaption>The reason</figcaption>
      <blockquote>“{children}”</blockquote>
    </figure>
  )
}

function Unreadable({ mine }: { mine: boolean }) {
  return (
    <>
      <h2 className={styles.title}>What you can do</h2>
      <Three items={[
        mine ? ['It’s your page', 'Check that it opens without signing in and doesn’t block visitors.'] : ['It’s their page', 'Nothing. They’ve been told too.'],
        ['Until then', 'Allagio keeps trying every day.'],
        ['When it opens again', 'Allagio looks for what you agreed and tells you both.'],
      ]} />
    </>
  )
}

export function UnreadablePage({ deal, obligation }: { deal: DealDetail; obligation: string }) {
  const { work, progress } = reportedWork(deal, obligation)
  return (
    <Moment
      headline="We can’t open the page right now."
      text={`${deal.title}. That isn’t evidence for either side. Allagio keeps trying, and this time doesn’t count towards the agreed period.`}
      aside={<DealRecord lines={[{ on: progress?.verified_at, text: `${sentence(partName(work))} found` }, { on: progress?.unread_since, text: 'The page didn’t open', tone: 'now' }]} />}
    >
      <Unreadable mine={isYours(deal, work)} />
    </Moment>
  )
}

export function OpenDispute({ deal, events, obligation }: { deal: DealDetail; events: DealEvent[]; obligation: string }) {
  const back = dealHref(deal)
  const { progress } = reportedWork(deal, obligation)
  const unanswered = deal.confirm?.find((confirmation) => confirmation.obligation === obligation && isOverdue(confirmation))
  const last = progress && attested(progress)
    ? { on: progress.answered_at, text: progress.answered_by_you ? 'You answered' : 'They answered' }
    : { on: unanswered?.by, text: 'No answer from them', tone: 'now' as const }
  return (
    <Moment
      headline="What went wrong?"
      text={`${deal.title}. They see what you write and have 7 days to answer. The dispute ends after 14 days.`}
      aside={progress && <DealRecord lines={recordOf(deal, events, obligation, last)} />}
    >
      <OpenForm deal={deal} obligation={obligation} onDone={() => location.assign(back)} />
      <p className={styles.note}>Allagio decides only what it can look up on a public page. For the rest, it helps you settle it.</p>
      <a className={styles.link} href={back}>Back to the deal</a>
    </Moment>
  )
}

export function SomethingWrong({ deal, shown }: { deal: DealDetail; shown?: Dispute }) {
  const others = deal.disputes?.filter(({ id }) => id !== shown?.id) ?? []
  const canOpen = disputableParts(deal).length > 0
  if (!canOpen && others.length === 0) return null
  return (
    <div className={styles.wrong}>
      {others.length > 0 && (
        <>
          <h2>{shown ? 'Other disputes' : 'Disputes'}</h2>
          <ul>
            {others.map((dispute) => (
              <li key={dispute.id}><a className={styles.link} href={dealHref(deal, { look: dispute.id })}>{sentence(partName(reportedWork(deal, dispute.obligation).work))}: {endingNews(deal, dispute)}</a></li>
            ))}
          </ul>
        </>
      )}
      {canOpen && (
        <>
          <h2>Is something wrong?</h2>
          <p>Tell them what, and propose how to put it right. They have 7 days to answer.</p>
          <a className={styles.link} href={openDisputeHref(deal)}>Open a dispute</a>
        </>
      )}
    </div>
  )
}
