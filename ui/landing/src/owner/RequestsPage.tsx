import { useEffect, useRef, useState } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { CopyLine } from '@/overnight/CopyLine'
import { ownerApi, useOwnerData } from './api'
import { askedDeals } from './day'
import { DealRow } from './DealRow'
import { memberName, type Member } from './members'
import { Notice, OwnerPage } from './OwnerPage'
import { offersTitle, openOffers, requestsHeadline, requestStatus, requestTerms, stopsSoon, type OwnerRequest } from './requests'
import type { Approval } from './types'
import styles from './RequestsPage.module.css'

async function loadRequests() {
  const [{ requests }, { approvals }, { members = [] }] = await Promise.all([
    ownerApi<{ requests: OwnerRequest[] }>('/requests'),
    ownerApi<{ approvals: Approval[] }>('/approvals'),
    ownerApi<{ members?: Member[] }>('/session'),
  ])
  const loadedAt = Date.now()
  return { loadedAt, requests, members, asked: askedDeals(requests.flatMap(({ answers }) => answers), approvals, [], loadedAt) }
}

type RequestCardProps = { request: OwnerRequest; agent: string; asked: (string | undefined)[]; now: number; onDone: (message: string) => Promise<void> }

function RequestCard({ request, agent, asked, now, onDone }: RequestCardProps) {
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState('')
  const { id, owner_id: owner, asks, status, waiting, answers } = request
  const stopped = status === 'expired'
  const soon = stopsSoon(request, now)

  async function send(action: 'renew' | 'close') {
    setBusy(true)
    setProblem('')
    try {
      await ownerApi(`/requests/${encodeURIComponent(id)}/${action}`, 'POST')
      await onDone(action === 'renew' ? 'Done. It shows for 30 days from today.' : 'Done. It’s gone.')
    } catch (failure) {
      setProblem((failure as Error).message)
    }
    setBusy(false)
  }

  return (
    <article className={[styles.request, openOffers(request) > 0 && styles.answered, stopped && styles.stopped].filter(Boolean).join(' ')} aria-busy={busy}>
      <div>
        <p className={styles.status}>{requestStatus(request)}{agent && `, for ${agent}`}</p>
        <h2>{asks.title}</h2>
        <p>{requestTerms(request)}{status !== 'listed' && ' Nobody sees it now.'}</p>
        <details>
          <summary>{stopped ? 'Remove it' : 'Take it down'}</summary>
          <p>{stopped ? 'It leaves this list. Nothing else changes.' : `It disappears at once.${openOffers(request) > 0 ? ' The offers you got stay open.' : ''}`}</p>
          <button type="button" className={styles.sure} disabled={busy} onClick={() => send('close')}>{stopped ? 'Yes, remove it' : 'Yes, take it down'}</button>
        </details>
      </div>
      <div className={styles.offers}>
        {waiting ? (
          <>
            <h3>Your agent waits for your yes</h3>
            <p>{status === 'listed' ? 'It wants to show this for another 30 days, from the day you say yes.' : 'It wants to list this for 30 days.'}</p>
            <ButtonLink href={`/owner/deals?${new URLSearchParams({ ask: id, owner })}`} track="owner_decide" tone="ink">Read it and decide</ButtonLink>
          </>
        ) : <h3>{offersTitle(request)}</h3>}
        {answers.map((deal) => <DealRow key={deal.id} deal={deal} asked={asked.includes(deal.id)} />)}
        {!waiting && soon && (
          <>
            <p>{soon} Do you still need it?</p>
            <button type="button" className={styles.renew} disabled={busy} onClick={() => send('renew')}>Show it for 30 days from today</button>
          </>
        )}
        {!waiting && !soon && !stopped && answers.length === 0 && <p>They show up here as they come in.</p>}
        {stopped && (
          <>
            {answers.length === 0 && <p>A clearer title or a higher price may help. Your agent can change both in a new request.</p>}
            <button type="button" className={styles.again} disabled={busy} onClick={() => send('renew')}>Show it again</button>
          </>
        )}
        <p role="alert" className={styles.problem}>{problem}</p>
      </div>
    </article>
  )
}

export function RequestsPage() {
  const { data, error, reload } = useOwnerData(loadRequests)
  const [done, setDone] = useState('')
  const status = useRef<HTMLParagraphElement>(null)
  const title = 'What you’re looking for'

  useEffect(() => { if (done) status.current?.focus() }, [done])

  async function onDone(message: string) {
    setDone('')
    await reload()
    setDone(message)
  }

  if (error) return <OwnerPage title={title} ground="day"><Notice>Your requests could not be loaded. {error}</Notice></OwnerPage>
  if (!data) return <OwnerPage title={title} ground="day"><Notice>One moment.</Notice></OwnerPage>

  const { requests, members, asked, loadedAt } = data
  return (
    <OwnerPage title={title} ground="day">
      <section className={styles.top}>
        <h1>{requestsHeadline(requests)}</h1>
        <p ref={status} role="status" tabIndex={-1} className={styles.done}>{done}</p>
        {requests.length > 0 ? (
          <p>Others answer with an offer, and you choose. They don’t see your name or your limits.</p>
        ) : (
          <>
            <p>Tell your agent what you need. It lists a request, others answer with an offer, and you choose. They don’t see your name or your limits.</p>
            <CopyLine text="On Allagio, list a request for me. I’m looking for " />
          </>
        )}
      </section>
      {requests.length > 0 && (
        <>
          <section className={styles.requests} aria-label="Your requests">
            {requests.map((request) => <RequestCard key={request.id} request={request} agent={memberName(members, request.owner_id)} asked={asked} now={loadedAt} onDone={onDone} />)}
          </section>
          <p className={styles.limit}>You can look for three things at once, all your agents together.</p>
        </>
      )}
    </OwnerPage>
  )
}
