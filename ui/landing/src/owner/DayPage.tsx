import { useState } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { AgentActs } from './AgentActs'
import type { Act } from './acts'
import { ownerApi, useOwnerData } from './api'
import { answerAsks, askedDeals, confirmAsks, dayHeadline, nightTitle, openAsks, splitDay, tradeAsks } from './day'
import { DealRow } from './DealRow'
import { disputeAsks } from './disputes'
import { matchesNews, type MatchGroup } from './matches'
import { memberName, type Member } from './members'
import { Month } from './Month'
import type { MonthMoney } from './month'
import { Notice, OwnerPage } from './OwnerPage'
import { accessEnded, type OwnerPermissions } from './permissions'
import { requestsNews, type OwnerRequest } from './requests'
import { spacesNews, type OwnerSpace } from './spaces'
import type { Trade } from './trades'
import type { Approval, Deal } from './types'
import row from './DealRow.module.css'
import styles from './DayPage.module.css'

type Side = NonNullable<Deal['side']>

const sides: { id: Side; name: string }[] = [
  { id: 'customers', name: 'Getting customers' },
  { id: 'earning', name: 'Earning' },
]

const orNothing = <T,>(request: Promise<T>) => request.catch(() => undefined)

async function loadDay() {
  const [{ deals }, { approvals }, { general, agents }, { trades }, { requests }, { spaces }, { members = [] }, matches, own, month] = await Promise.all([
    ownerApi<{ deals: Deal[] }>('/deals'),
    ownerApi<{ approvals: Approval[] }>('/approvals'),
    ownerApi<OwnerPermissions>('/permissions'),
    ownerApi<{ trades: Trade[] }>('/trades'),
    ownerApi<{ requests: OwnerRequest[] }>('/requests'),
    ownerApi<{ spaces: OwnerSpace[] }>('/spaces'),
    ownerApi<{ members?: Member[] }>('/session'),
    orNothing(ownerApi<{ groups: MatchGroup[] }>('/matches')),
    orNothing(ownerApi<{ acts: Act[] }>('/acts')),
    orNothing(ownerApi<MonthMoney>('/month')),
  ])
  const hasAgent = agents.some((agent) => !accessEnded(agent))
  return { loadedAt: new Date(), deals, approvals, trades, requests, spaces, members, groups: matches?.groups, acts: own?.acts, month, rules: general, hasAgent, unanswered: hasAgent ? [] : answerAsks(deals, approvals) }
}

export function DayPage() {
  const { data, error, reload } = useOwnerData(loadDay)
  const [side, setSide] = useState<Side>()

  if (error) return <OwnerPage title="Your deals" ground="day"><Notice>Your deals could not be loaded. {error}</Notice></OwnerPage>
  if (!data) return <OwnerPage title="Your deals" ground="day"><Notice>One moment.</Notice></OwnerPage>

  const now = data.loadedAt
  const disputes = disputeAsks(data.deals)
  const asks = [...openAsks(data.deals, data.approvals), ...data.unanswered, ...disputes, ...tradeAsks(data.trades.filter(({ id }) => !disputes.some(({ deal }) => deal === id))), ...confirmAsks(data.deals, now.getTime())]
  const [first, ...rest] = asks
  const agentOf = (ownerId?: string) => memberName(data.members, ownerId)
  const deals = data.deals.filter((deal) => !side || !deal.side || deal.side === side)
  const asked = [...askedDeals(data.deals, data.approvals, data.trades, now.getTime()), ...data.unanswered.map(({ dealId }) => dealId)]
  const { recent, underWay } = splitDay(deals, asked, now.getTime())
  const bothSides = sides.every(({ id }) => data.deals.some((deal) => deal.side === id))

  return (
    <OwnerPage title="Your deals" ground="day">
      <section className={styles.top}>
        <h1>{dayHeadline(now.toLocaleDateString('en', { weekday: 'long' }), asks.length)}</h1>
        {bothSides && (
          <div className={styles.sides} role="radiogroup" aria-label="Show">
            <label><input type="radio" name="side" checked={!side} onChange={() => setSide(undefined)} />Both</label>
            {sides.map(({ id, name }) => (
              <label key={id}><input type="radio" name="side" checked={side === id} onChange={() => setSide(id)} />{name}</label>
            ))}
          </div>
        )}
      </section>
      <section className={styles.day}>
        <div className={styles.night}>
          <h2>{nightTitle(now.getHours())}</h2>
          {recent.length === 0 && <p>No deal has moved.</p>}
          {recent.map((deal) => <DealRow key={deal.id} deal={deal} agent={agentOf(deal.owner_id)} />)}
        </div>
        <div className={styles.morning}>
          <h2>Needs you now</h2>
          {first ? (
            <>
              <p className={styles.ask}>{first.headline}</p>
              <p>{agentOf(first.ownerId) && `For ${agentOf(first.ownerId)}. `}{first.title}. {first.why}</p>
              <ButtonLink href={first.href} track="owner_decide" tone="ink" primary>Read it and decide</ButtonLink>
              {rest.map((ask) => <a key={ask.href} className={styles.more} href={ask.href}>{ask.title}{agentOf(ask.ownerId) && `, for ${agentOf(ask.ownerId)}`}</a>)}
            </>
          ) : data.hasAgent || data.deals.length > 0 ? (
            <>
              <p className={styles.ask}>{data.hasAgent ? 'Nothing. Your agent will ask when it needs you.' : 'Nothing. What needs you shows up here.'}</p>
              <p>{data.hasAgent && '“Ask me” always waits for you. '}Silence is never a yes.</p>
            </>
          ) : (
            <>
              <p className={styles.ask}>Connect your agent, and it can start looking.</p>
              <p>You paste one line into the agent you already use.</p>
              <ButtonLink href="/start/" track="owner_connect" tone="ink" primary>Connect your agent</ButtonLink>
              <a className={styles.more} href="/owner/spaces">Or list your blog or newsletter yourself</a>
            </>
          )}
        </div>
        <div className={styles.noon}>
          <h2>Under way</h2>
          <p>Nothing here needs you unless you want it to.</p>
          {underWay.map((deal) => <DealRow key={deal.id} deal={deal} agent={agentOf(deal.owner_id)} />)}
          <a className={row.row} href="/owner/matches"><b>Matches</b><small>{data.groups ? matchesNews(data.groups) : 'See what fits'}</small></a>
          <a className={row.row} href="/owner/requests"><b>What you’re looking for</b><small>{requestsNews(data.requests)}</small></a>
          <a className={row.row} href="/owner/spaces"><b>Where a mention can go</b><small>{spacesNews(data.spaces)}</small></a>
        </div>
      </section>
      <section className={styles.below}>
        <Month now={now} side={side} month={data.month} rules={data.rules} />
        <div>
          {(data.hasAgent || data.acts?.length !== 0) && <AgentActs acts={data.acts} agentOf={agentOf} onUndone={reload} />}
          <h2>All your deals</h2>
          {deals.length === 0 && <p>None yet. <a href="/marketplace/">See what is on offer</a></p>}
          {deals.map((deal) => <DealRow key={deal.id} deal={deal} agent={agentOf(deal.owner_id)} asked={asked.includes(deal.id)} dated />)}
          <p><a href="/owner/deal-performance">See what your deals brought in</a></p>
        </div>
      </section>
    </OwnerPage>
  )
}
