import { useCallback, useState, type ReactNode } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { CopyLine } from '@/overnight/CopyLine'
import { orNull, ownerApi, useOwnerData } from './api'
import { greeting } from './day'
import { DealScene } from './DealScene'
import { AskConfirm, Confirmed, Denied, NoAnswer, WaitingForConfirm } from './Confirm'
import { attested } from './confirmed'
import { Decision } from './Decision'
import { DisputeMomentView, disputeGround, OpenDispute, Said, SomethingWrong, UnreadablePage } from './DisputePage'
import { shownDispute, waitsForYou } from './disputes'
import { History } from './History'
import { offerMoment } from './offerMoments'
import { OfferRefused, OfferSent, ReportWork, SaidNo, YourAnswer } from './Offers'
import { Notice, OwnerPage, type Ground } from './OwnerPage'
import { AgreedPay, Payments } from './Payments'
import { PublicPageRow } from './PublicPageRow'
import { sidesOf } from './sides'
import { TermsColumns } from './TermsColumns'
import { TradePage } from './TradePage'
import { ratioHeadline, type Trade } from './trades'
import { TradeSides } from './TradeSides'
import type { Approval, DealDetail, DealEvent, Dispute } from './types'
import { askHeadline, isOverdue } from './wording'
import styles from './DealPage.module.css'

type LoadedDeal = { deal: DealDetail; events: DealEvent[]; approval?: Approval; trade: Trade | null }

const backToDeals = <ButtonLink href="/owner/deals" track="owner_back" tone="ink">Back to your deals</ButtonLink>

async function loadDeal(id: string, ownerId?: string): Promise<LoadedDeal | null> {
  const [found, { approvals }, trade] = await Promise.all([
    orNull(ownerApi<{ deal: DealDetail; events: DealEvent[] }>(`/deals/${encodeURIComponent(id)}${ownerId ? `?${new URLSearchParams({ owner: ownerId })}` : ''}`)),
    ownerApi<{ approvals: Approval[] }>('/approvals'),
    orNull(ownerApi<Trade>(`/trades/${encodeURIComponent(id)}`)),
  ])
  return found && { ...found, trade, approval: approvals.find((approval) => approval.kind === 'deal' && approval.deal_id === id && (!ownerId || approval.owner_id === ownerId)) }
}

type DealPageProps = { id: string; ownerId?: string; disputing?: string; lookAt?: string }

export function DealPage({ id, ownerId, disputing, lookAt }: DealPageProps) {
  const { data, error, reload } = useOwnerData(useCallback(() => loadDeal(id, ownerId), [id, ownerId]))
  const [answer, setAnswer] = useState('')

  if (answer) return <OwnerPage title="Answered" ground="morning"><Notice action={backToDeals}>{answer}</Notice></OwnerPage>
  if (error) return <OwnerPage title="Deal" ground="day"><Notice action={backToDeals}>This deal could not be loaded. {error}</Notice></OwnerPage>
  if (data === undefined) return <OwnerPage title="Deal" ground="day"><Notice>One moment.</Notice></OwnerPage>
  if (data === null) return <OwnerPage title="Deal" ground="day"><Notice action={backToDeals}>There is no such deal on your account.</Notice></OwnerPage>

  const { deal, events, approval, trade } = data
  if (approval?.step === 'accept' && trade) return <WaitingTrade {...data} approval={approval} trade={trade} onAnswered={setAnswer} />
  if (approval) return <WaitingDeal {...data} approval={approval} onAnswered={setAnswer} />
  if (disputing !== undefined) return <OwnerPage title="Open a dispute" ownerId={deal.owner_id} ground="morning"><OpenDispute deal={deal} events={events} obligation={disputing} /></OwnerPage>
  const dispute = deal.disputes?.find((candidate) => candidate.id === lookAt) ?? shownDispute(deal)
  if (dispute && (lookAt || trade?.state === 'disputed' || (trade && waitsForYou(dispute)))) return <DisputedDeal {...data} dispute={dispute} onAnswered={reload} />
  if (trade && trade.state !== 'waiting') return <TradePage trade={trade} deal={deal} events={events} onChanged={reload} />
  const asked = deal.confirm?.find(({ yours }) => yours)
  const waiting = deal.confirm?.filter(({ yours }) => !yours) ?? []
  const unanswered = waiting.find((confirmation) => isOverdue(confirmation) && confirmation.obligation !== dispute?.obligation)
  const unreadable = deal.obligations?.find((row) => row.state === 'verified' && row.unread_since)
  const failed = deal.obligations?.filter(({ state }) => state === 'failed') ?? []
  const missing = failed.some((row) => !attested(row) && !deal.disputes?.some(({ obligation }) => obligation === row.id))
  const denied = failed.find((row) => attested(row) && row.id !== dispute?.obligation)
  const moment = { deal, events }
  const offer = offerMoment(deal, events)
  if (offer === 'your_turn') return <ProposedDeal {...data} onAnswered={reload} />
  if (offer === 'sent') return <ConfirmPage {...data} ground="day" onAnswered={reload}><OfferSent deal={deal} onAnswered={reload} /></ConfirmPage>
  if (offer === 'refused') return <ConfirmPage {...data} ground="missing" onAnswered={reload}><OfferRefused {...moment} /></ConfirmPage>
  if (offer === 'said_no') return <ConfirmPage {...data} ground="missing" onAnswered={reload}><SaidNo {...moment} /></ConfirmPage>
  if (dispute && (!dispute.ended_at || waitsForYou(dispute)) && (!asked || asked.obligation === dispute.obligation || waitsForYou(dispute))) return <DisputedDeal {...data} dispute={dispute} onAnswered={reload} />
  if (asked) return <ConfirmPage {...data} ground="morning" onAnswered={reload}><AskConfirm deal={deal} asked={asked} onAnswered={reload} /></ConfirmPage>
  if (unanswered) return <ConfirmPage {...data} ground="missing" onAnswered={reload}><NoAnswer {...moment} asked={unanswered} /></ConfirmPage>
  if (missing) return <MissingDeal {...data} onAnswered={reload} />
  if (denied && deal.state === 'active') return <ConfirmPage {...data} ground="missing" onAnswered={reload}><Denied {...moment} denied={denied} /></ConfirmPage>
  if (dispute && !unreadable) return <DisputedDeal {...data} dispute={dispute} onAnswered={reload} />
  if (unreadable) return <ConfirmPage {...data} ground="day" onAnswered={reload}><UnreadablePage deal={deal} obligation={unreadable.id} /></ConfirmPage>
  if (waiting.length > 0) return <ConfirmPage {...data} ground="day" onAnswered={reload}><WaitingForConfirm {...moment} asked={waiting[0]} /></ConfirmPage>
  const { done, delivered } = deliveredWork(deal)
  const confirmed = done.findLast(attested)
  if (confirmed && delivered && deal.state === 'active') return <ConfirmPage {...data} ground="noon" onAnswered={reload}><Confirmed {...moment} confirmed={confirmed} /></ConfirmPage>
  if (deal.state === 'active' || deal.state === 'completed') return <AgreedDeal {...data} onAnswered={reload} />
  if (['proposed', 'pending', 'awaiting'].includes(deal.state)) return <OpenDeal {...data} />
  return <EndedDeal {...data} />
}

function WaitingDeal({ deal, events, approval, onAnswered }: LoadedDeal & { approval: Approval; onAnswered: (answer: string) => void }) {
  const [hour] = useState(() => new Date().getHours())
  const { step, terms } = approval
  return (
    <OwnerPage title={deal.title} ownerId={deal.owner_id} ground="morning">
      <DealScene time="morning" headline={`${greeting(hour)} ${askHeadline(step, deal.side, deal.pay)}`} terms={terms} sides={sidesOf(deal)} close>{deal.title}</DealScene>
      <TermsColumns terms={terms} sides={sidesOf(deal)} progress={deal.obligations} confirm={deal.confirm} />
      <Decision approval={approval} onAnswered={onAnswered} />
      <section className={styles.records}><History title="What happened" deal={deal} events={events} /></section>
    </OwnerPage>
  )
}

function ProposedDeal({ deal, events, onAnswered }: LoadedDeal & { onAnswered: () => void }) {
  return (
    <OwnerPage title={deal.title} ownerId={deal.owner_id} ground="morning">
      <DealScene time="morning" headline={askHeadline('accept', deal.side, deal.pay)} terms={deal.terms} sides={sidesOf(deal)} close>{deal.title}</DealScene>
      <TermsColumns terms={deal.terms} sides={sidesOf(deal)} />
      <YourAnswer deal={deal} onAnswered={onAnswered} />
      <section className={styles.records}><History title="What was said" deal={deal} events={events} /></section>
    </OwnerPage>
  )
}

function WaitingTrade({ deal, events, approval, trade, onAnswered }: LoadedDeal & { approval: Approval; trade: Trade; onAnswered: (answer: string) => void }) {
  const paid = approval.terms?.obligations?.some(({ action }) => action === 'pay') ?? false
  return (
    <OwnerPage title={deal.title} ownerId={deal.owner_id} ground="morning">
      <section className={styles.trade}>
        <h1>{ratioHeadline(trade, paid)}</h1>
        <p>{deal.title}. Your agent agreed this with theirs. It starts only if you say yes.</p>
      </section>
      <TradeSides trade={trade} />
      <TermsColumns terms={approval.terms} sides={sidesOf(deal)} progress={deal.obligations} confirm={deal.confirm} />
      <Decision approval={approval} trade onAnswered={onAnswered} />
      <section className={styles.records}><History title="What happened" deal={deal} events={events} /></section>
    </OwnerPage>
  )
}

function OpenDeal({ deal, events }: LoadedDeal) {
  const headline = deal.waiting_on_you ? 'It’s your agent’s turn.' : deal.state === 'proposed' ? 'Still talking.' : 'Waiting for them.'
  return (
    <OwnerPage title={deal.title} ownerId={deal.owner_id} ground="night">
      <DealScene time="night" headline={headline} terms={deal.terms} sides={sidesOf(deal)}>{deal.title}. Nobody is bound to anything yet.</DealScene>
      <section className={`${styles.records} ${styles.dark}`}>
        <History title="What was said" deal={deal} events={events} />
        <div className={styles.step}>
          <h2>Step in, or sleep on</h2>
          <p>You don’t have to do anything. To step in, paste one of these into your agent.</p>
          <CopyLine text={`On Allagio, answer deal ${deal.id} with a change: `} />
          <CopyLine text={`On Allagio, say no to deal ${deal.id}.`} />
        </div>
      </section>
      <TermsColumns terms={deal.terms} sides={sidesOf(deal)} />
    </OwnerPage>
  )
}

function deliveredWork({ terms, obligations }: DealDetail) {
  const placements = terms?.obligations?.filter(({ action }) => action !== 'pay').map(({ id }) => id) ?? []
  const done = obligations?.filter(({ id, state }) => placements.includes(id) && state === 'verified') ?? []
  return { placements, done, delivered: placements.length > 0 && done.length === placements.length }
}

function ConfirmPage({ deal, events, ground, onAnswered, dispute, children }: LoadedDeal & { ground: Ground; onAnswered: () => void; dispute?: Dispute; children: ReactNode }) {
  return (
    <OwnerPage title={deal.title} ownerId={deal.owner_id} ground={ground}>
      {children}
      <ReportWork deal={deal} onAnswered={onAnswered} />
      <Payments deal={deal} onAnswered={onAnswered} />
      <PublicPageRow deal={deal} />
      <TermsColumns terms={deal.terms} sides={sidesOf(deal)} progress={deal.obligations} confirm={deal.confirm} />
      <section className={styles.records}>
        <History title="What happened" deal={deal} events={events} />
        <SomethingWrong deal={deal} shown={dispute} />
      </section>
    </OwnerPage>
  )
}

function AgreedDeal({ deal, events, onAnswered }: LoadedDeal & { onAnswered: () => void }) {
  const { placements, done, delivered } = deliveredWork(deal)
  const confirmed = done.filter(attested)
  const checked = done.filter((row) => !attested(row))
  const proof = checked.find(({ url }) => url)?.url
  const isTest = deal.obligations?.some(({ test_fixture: test }) => test)
  return (
    <OwnerPage title={deal.title} ownerId={deal.owner_id} ground="noon">
      <DealScene time="noon" headline={deal.state === 'completed' ? 'Done, on both sides.' : delivered ? 'It’s out, and it’s what you agreed.' : 'It’s a deal.'} terms={deal.terms} sides={sidesOf(deal)} close>
        {deal.title}{isTest && '. A test deal: no money moves.'}
      </DealScene>
      <section className={styles.facts}>
        <p><b>{checked.length} of {placements.length}</b> {placements.length === 1 ? 'promise' : 'promises'} checked by Allagio{confirmed.length > 0 && `, ${confirmed.length} confirmed without a check`}</p>
        <AgreedPay deal={deal} />
        {proof && <ButtonLink href={proof} track="owner_proof" tone="white">See it published</ButtonLink>}
      </section>
      <ReportWork deal={deal} onAnswered={onAnswered} />
      <Payments deal={deal} onAnswered={onAnswered} />
      <PublicPageRow deal={deal} />
      <TermsColumns terms={deal.terms} sides={sidesOf(deal)} progress={deal.obligations} confirm={deal.confirm} />
      <section className={styles.records}>
        <History title="What happened" deal={deal} events={events} />
        <SomethingWrong deal={deal} />
      </section>
    </OwnerPage>
  )
}

function MissingDeal({ deal, events, onAnswered }: LoadedDeal & { onAnswered: () => void }) {
  return (
    <OwnerPage title={deal.title} ownerId={deal.owner_id} ground="missing">
      <section className={styles.missing}>
        <h1>Something you agreed is missing.</h1>
        <p>{deal.title}. Allagio checked and did not find it. The line marked “Checked and not found” below says what.</p>
        <h2>What should your agent say?</h2>
        <CopyLine text={`On Allagio, deal ${deal.id} is missing something. Ask them to put it back.`} />
        <CopyLine text={`On Allagio, call off deal ${deal.id}.`} />
      </section>
      <ReportWork deal={deal} onAnswered={onAnswered} />
      <Payments deal={deal} onAnswered={onAnswered} />
      <TermsColumns terms={deal.terms} sides={sidesOf(deal)} progress={deal.obligations} confirm={deal.confirm} />
      <PublicPageRow deal={deal} />
      <section className={styles.records}><History title="What happened" deal={deal} events={events} /></section>
    </OwnerPage>
  )
}

function DisputedDeal({ dispute, ...data }: LoadedDeal & { dispute: Dispute; onAnswered: () => void }) {
  return (
    <ConfirmPage {...data} dispute={dispute} ground={disputeGround(data.deal, dispute)}>
      <DisputeMomentView key={dispute.id + dispute.agreed_by + dispute.ended_at} deal={data.deal} dispute={dispute} onDone={data.onAnswered} />
      <Said dispute={dispute} />
    </ConfirmPage>
  )
}

const endings: Record<string, string> = { declined: 'This one ended with a no.', expired: 'This one ran out of time.', revoked: 'This deal was called off.' }

function EndedDeal({ deal, events }: LoadedDeal) {
  return (
    <OwnerPage title={deal.title} ownerId={deal.owner_id} ground="day">
      <Notice action={<p className={styles.ended}>{deal.title}</p>}>{offerMoment(deal, events) === 'taken_back' ? 'You took your offer back.' : endings[deal.state] ?? 'This deal is over.'}</Notice>
      <TermsColumns terms={deal.terms} sides={sidesOf(deal)} progress={deal.obligations} confirm={deal.confirm} />
      <PublicPageRow deal={deal} />
      <section className={styles.records}><History title="What happened" deal={deal} events={events} /></section>
    </OwnerPage>
  )
}
