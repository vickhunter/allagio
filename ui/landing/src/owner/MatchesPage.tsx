import { useEffect, useRef, useState } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { ownerApi, useOwnerData } from './api'
import { MatchRow } from './MatchRow'
import { lookedAt, matchesHeadline, type MatchGroup } from './matches'
import { memberName, type Member } from './members'
import { Notice, OwnerPage } from './OwnerPage'
import { counted } from './wording'
import styles from './MatchesPage.module.css'

const title = 'Matches'

async function loadMatches() {
  const [{ groups }, { members = [] }] = await Promise.all([
    ownerApi<{ groups: MatchGroup[] }>('/matches'),
    ownerApi<{ members?: Member[] }>('/session'),
  ])
  return { groups, members }
}

function nothingFits({ kind, hidden }: MatchGroup) {
  if (hidden > 0) return 'Nothing else fits yet.'
  return kind === 'request' ? 'No listed place fits this request yet.' : 'No open request fits this place yet.'
}

export function MatchesPage() {
  const { data, error, reload } = useOwnerData(loadMatches)
  const [busy, setBusy] = useState(false)
  const [news, setNews] = useState('')
  const status = useRef<HTMLParagraphElement>(null)

  useEffect(() => { if (news) status.current?.focus() }, [news])

  async function change({ id, owner_id: owner }: MatchGroup, action: 'hide' | 'show', done: string, body?: { match: string }) {
    setBusy(true)
    setNews('')
    try {
      await ownerApi(`/matches/${encodeURIComponent(id)}/${action}?${new URLSearchParams({ owner })}`, 'POST', body)
      await reload()
      setNews(done)
    } catch (failure) {
      setNews((failure as Error).message)
    }
    setBusy(false)
  }

  if (error) return <OwnerPage title={title} ground="night"><Notice>Your matches could not be loaded. {error}</Notice></OwnerPage>
  if (!data) return <OwnerPage title={title} ground="night"><Notice>One moment.</Notice></OwnerPage>

  const { groups, members } = data
  return (
    <OwnerPage title={title} ground="night">
      <section className={styles.top}>
        <h1>{matchesHeadline(groups)}</h1>
        {groups.length > 0 ? (
          <p>{lookedAt(groups)} The closer the boat, the better the fit. <a href="/owner/permissions">Change my limits</a></p>
        ) : (
          <>
            <p>Allagio compares what you’re looking for with the places others list, and your own places with what others look for. Start with one of the two.</p>
            <div className={styles.start}>
              <ButtonLink href="/owner/requests" track="matches_request" primary>Say what you’re looking for</ButtonLink>
              <ButtonLink href="/owner/spaces" track="matches_space" tone="line">List your blog or newsletter</ButtonLink>
            </div>
          </>
        )}
        <p ref={status} role="status" tabIndex={-1} className={styles.news}>{news}</p>
      </section>
      {groups.map((group) => {
        const agent = memberName(members, group.owner_id)
        return (
          <section key={`${group.owner_id}/${group.id}`} className={styles.group}>
            <h2>For “{group.title}”{agent && `, by ${agent}`}</h2>
            {group.matches.length === 0 && <p>{nothingFits(group)}</p>}
            {group.matches.map((match) => (
              <MatchRow key={match.id} group={group} match={match} busy={busy} onHide={() => change(group, 'hide', `“${match.title}” is hidden. They aren’t told.`, { match: match.id })} />
            ))}
            {group.hidden > 0 && (
              <p className={styles.hidden}>
                {counted(group.hidden)} hidden.
                <button type="button" disabled={busy} onClick={() => change(group, 'show', 'Everything you hid here is back.')}>Show {group.hidden === 1 ? 'it' : 'them'} again</button>
              </p>
            )}
          </section>
        )
      })}
      <section className={styles.end}>
        <p>{groups.length > 0 ? 'None of these? New places and requests show up here as others list them.' : 'You can also look around on your own.'}</p>
        <ButtonLink href="/marketplace/" track="matches_browse" tone="line" small>Browse everything</ButtonLink>
      </section>
    </OwnerPage>
  )
}
