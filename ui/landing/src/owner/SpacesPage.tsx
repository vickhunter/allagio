import { useState, type ReactNode } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { CopyLine } from '@/overnight/CopyLine'
import { ownerApi, useOwnerData } from './api'
import { memberName, type Member } from './members'
import { Moment, Panel } from './Moment'
import { Notice, OwnerPage, type Ground } from './OwnerPage'
import { SpaceForm } from './SpaceForm'
import { aboutLine, listHeadline, noun, openToLine, readersLine, spacePage, spacePath, spaceState, waitingFirst, type OwnerSpace, type SpaceState } from './spaces'
import { day } from './wording'
import confirm from './Confirm.module.css'
import styles from './SpacesPage.module.css'

const title = 'Your listings'
const formPath = '/owner/spaces/new'
const open = (space: OwnerSpace) => location.assign(spacePage(space))

const grounds: Record<SpaceState, Ground> = { waiting: 'day', withdrawn: 'day', unproved: 'gold', listed: 'noon' }

async function loadSpaces() {
  const [{ spaces }, { members = [] }] = await Promise.all([
    ownerApi<{ spaces: OwnerSpace[] }>('/spaces'),
    ownerApi<{ members?: Member[] }>('/session'),
  ])
  return { spaces, members }
}

function SeenCard({ space, children }: { space: OwnerSpace; children: ReactNode }) {
  return (
    <aside className={styles.card}>
      <p className={styles.caption}>{space.status === 'listed' ? 'What sponsors see' : space.status === 'withdrawn' ? 'What sponsors saw' : 'What sponsors would see'}</p>
      <h2>{space.title}</h2>
      <p>{aboutLine(space)}</p>
      <p className={styles.state}>{children}</p>
    </aside>
  )
}

type StateProps = { space: OwnerSpace; busy: boolean; problem: string; onChange: () => void; onWithdraw: () => void; onVerify: () => void }

function Problem({ children }: { children: string }) {
  return <p role="alert" className={styles.problem}>{children}</p>
}

function Listed({ space, busy, problem, onChange, onWithdraw }: StateProps) {
  const proved = Boolean(space.verified?.length)
  return (
    <Moment
      headline="Sponsors can find you now."
      text={`They see your ${noun(space.kind)}. They don’t see ${space.url ? 'its address or ' : ''}who you are.`}
      aside={<SeenCard space={space}>{proved ? <span className={styles.proved}>Page proved</span> : 'Sponsors confirm each mention themselves'}</SeenCard>}
    >
      <h2 className={styles.title}>What happens next</h2>
      <div className={confirm.next}>
        <div><h3>A sponsor makes an offer</h3><p>It waits for you in <a href="/owner/deals">Your deals</a>. You have 7 days to say yes or no.</p></div>
        <div><h3>You go first</h3><p>When a sponsor is asking for a mention, you can send your offer.</p></div>
        <div><h3>Something changed</h3><p>You can correct the listing or take it down. Your deals go on.</p></div>
      </div>
      <div className={styles.actions}>
        <ButtonLink href="/marketplace/#requests-h" track="owner_requests" primary>See who’s asking</ButtonLink>
        <button type="button" disabled={busy} onClick={onChange}>Change the listing</button>
        <button type="button" disabled={busy} onClick={onWithdraw}>Take it down</button>
      </div>
      <Problem>{problem}</Problem>
    </Moment>
  )
}

function Unproved({ space, busy, problem, onChange, onWithdraw, onVerify }: StateProps) {
  return (
    <Moment headline="It’s listed. Now show it’s yours." text="Sponsors can find it already, marked as not proved yet." aside={<SeenCard space={space}>Not proved yet</SeenCard>}>
      <h2 className={styles.title}>Put this line anywhere on your page</h2>
      <p className={styles.lead}>Allagio opens {space.url} and looks for it.</p>
      <div className={styles.line}><CopyLine text={space.proof_line!} /></div>
      <div className={styles.actions}>
        <button type="button" className={styles.main} disabled={busy} onClick={onVerify}>It’s there, look now</button>
        <a href="/owner/deals">Do it later</a>
        <button type="button" disabled={busy} onClick={onChange}>Change the listing</button>
        <button type="button" disabled={busy} onClick={onWithdraw}>Take it down</button>
      </div>
      <Problem>{problem}</Problem>
      <p className={styles.note}>Offers can reach you before that, but a sponsor may prefer a page that’s proved. If you already proved your domain, this step isn’t needed.</p>
    </Moment>
  )
}

function Withdrawn({ space, problem, onChange }: StateProps) {
  return (
    <Moment headline="It isn’t listed. Nobody finds it." text="Deals and offers you already have go on as before." aside={<SeenCard space={space}>Taken down{space.withdrawn_at && ` on ${day(space.withdrawn_at)}`}</SeenCard>}>
      <Panel headline="Changed your mind?" text="Look through the form once more, and sponsors find you again.">
        <button type="button" className={styles.main} onClick={onChange}>List it again</button>
      </Panel>
      <Problem>{problem}</Problem>
    </Moment>
  )
}

const askPage = (space: OwnerSpace) => `/owner/deals?${new URLSearchParams({ ask: space.id, ...(space.owner_id && { owner: space.owner_id }) })}`

function Waiting({ space }: StateProps) {
  return (
    <Moment headline="Your agent wants to list this." text="Nobody sees it until you say yes." aside={<SeenCard space={space}>Waits for your yes</SeenCard>}>
      <ButtonLink href={askPage(space)} track="owner_decide" tone="ink" primary>Read it and decide</ButtonLink>
    </Moment>
  )
}

const views: Record<SpaceState, (props: StateProps) => ReactNode> = { listed: Listed, unproved: Unproved, withdrawn: Withdrawn, waiting: Waiting }

function SpaceView({ space, ownerId, reload }: { space: OwnerSpace; ownerId?: string; reload: () => Promise<void> }) {
  const [editing, setEditing] = useState(false)
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState('')
  const state = spaceState(space)
  const View = views[state]

  async function act(work: () => Promise<string>) {
    setBusy(true)
    setProblem('')
    try {
      setProblem(await work())
      await reload()
    } catch (failure) {
      setProblem((failure as Error).message)
    }
    setBusy(false)
  }

  const withdraw = () => act(async () => {
    await ownerApi(spacePath(space, '/withdraw'), 'POST')
    return ''
  })
  const verify = () => act(async () => {
    const looked = await ownerApi<{ space: OwnerSpace }>(spacePath(space, '/verify'), 'POST')
    return looked.space.verified?.length ? '' : 'Allagio opened the page and didn’t find the line. Save the page, check that anyone can open it, and look again.'
  })

  function showNewText(message: string) {
    setEditing(false)
    void act(async () => message)
  }

  if (editing) return <OwnerPage title={title} ground="morning" ownerId={ownerId}><SpaceForm space={space} onSaved={open} onChanged={showNewText} /></OwnerPage>
  return (
    <OwnerPage title={title} ground={grounds[state]} ownerId={ownerId}>
      <View space={space} busy={busy} problem={problem} onChange={() => setEditing(true)} onWithdraw={withdraw} onVerify={verify} />
      <p className={styles.others}><a href="/owner/spaces">All your listings</a><a href={formPath}>List another one</a></p>
    </OwnerPage>
  )
}

const cards: Record<SpaceState, { news: string; headline: string; text?: string; action: string }> = {
  waiting: { news: 'Waiting for you', headline: 'Is it right?', text: 'Say yes, and sponsors can find it at once. Nothing is agreed until you say yes to an offer.', action: 'Read it and decide' },
  unproved: { news: 'Sponsors can find it', headline: 'Not proved yet', text: 'Put one line on the page, and sponsors read that it’s yours.', action: 'Show it’s yours' },
  listed: { news: 'Sponsors can find it', headline: 'Listed', text: 'You can correct it or take it down at any time. Your deals go on.', action: 'Change it or take it down' },
  withdrawn: { news: 'Taken down', headline: 'Nobody finds it now', action: 'List it again' },
}

const tones: Record<SpaceState, 'ink' | 'sun' | 'line'> = { waiting: 'ink', unproved: 'sun', listed: 'line', withdrawn: 'line' }

function PlaceCard({ space, agent }: { space: OwnerSpace; agent: string }) {
  const state = spaceState(space)
  const { news, headline, text, action } = cards[state]
  const readers = readersLine(space.audience)
  return (
    <article className={styles.place} data-state={state}>
      <div>
        <p className={styles.news}>{news}{agent && `, for ${agent}`}</p>
        <h2>{space.title}</h2>
        <p>{aboutLine(space)}.{readers && ` ${readers} readers a month, by your own count.`}</p>
        {state !== 'withdrawn' && space.welcomes && space.welcomes.length > 0 && <p>Open to {openToLine(space.welcomes).toLowerCase()}{space.label && `, marked “${space.label}”`}.</p>}
      </div>
      <div className={styles.next}>
        <h3>{space.verified?.length && state === 'listed' ? 'Page proved' : headline}</h3>
        {text && <p>{text}</p>}
        <ButtonLink href={state === 'waiting' ? askPage(space) : spacePage(space)} track="owner_space" tone={tones[state]}>{action}</ButtonLink>
      </div>
    </article>
  )
}

export function SpacesPage({ id, ownerId }: { id?: string; ownerId?: string }) {
  const { data, error, reload } = useOwnerData(loadSpaces)

  if (error) return <OwnerPage title={title} ground="day"><Notice>Your listings could not be loaded. {error}</Notice></OwnerPage>
  if (!data) return <OwnerPage title={title} ground="day"><Notice>One moment.</Notice></OwnerPage>

  const { spaces, members } = data
  if (id === 'new' || (!id && spaces.length === 0)) return <OwnerPage title={title} ground="morning"><SpaceForm onSaved={open} /></OwnerPage>
  if (id) {
    const space = spaces.find((candidate) => candidate.id === id && (!ownerId || candidate.owner_id === ownerId))
    if (!space) return <OwnerPage title={title} ground="missing"><Notice action={<ButtonLink href="/owner/spaces" track="owner_spaces" tone="ink">See your listings</ButtonLink>}>This listing isn’t here.</Notice></OwnerPage>
    return <SpaceView space={space} ownerId={space.owner_id} reload={reload} />
  }

  const { headline, text } = listHeadline(spaces)
  return (
    <OwnerPage title={title} ground="day">
      <section className={styles.all}>
        <h1>{headline}</h1>
        <p>{text}</p>
        {waitingFirst(spaces).map((space) => <PlaceCard key={spacePage(space)} space={space} agent={memberName(members, space.owner_id)} />)}
        <div className={styles.more}>
          <h2>Do you write somewhere else too?</h2>
          <ButtonLink href={formPath} track="owner_list_space" tone="line">List another place</ButtonLink>
        </div>
      </section>
    </OwnerPage>
  )
}
