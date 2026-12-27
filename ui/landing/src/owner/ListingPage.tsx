import { useState } from 'react'
import { offerLabel, offerPrice, openOffersTitle } from '@/directory/offers'
import entry from '@/directory/Directory.module.css'
import { EntryLine } from '@/directory/EntryLine'
import type { DirectoryCard, DirectoryKind } from '@/directory/types'
import { routes } from '@/overnight/routes'
import { ownerApi, useOwnerData } from './api'
import { EntryForm } from './EntryForm'
import { emptyText, forKind, type EntryText, type ListingEntry } from './listing'
import { Notice, OwnerPage } from './OwnerPage'
import styles from './ListingPage.module.css'

type Listing = { entries: ListingEntry[] }

const sides: { kind: DirectoryKind; name: string; list: string }[] = [
  { kind: 'maker', name: 'As a maker', list: `${routes.getCustomers}#directory` },
  { kind: 'publisher', name: 'As a publisher', list: `${routes.earn}#directory` },
]

const loadListing = () => ownerApi<Listing>('/listing')

function Preview({ item }: { item: DirectoryCard }) {
  return (
    <div className={styles.preview}>
      <div className={entry.row}><EntryLine item={item} /></div>
      <h3>Your page also shows</h3>
      <ul>
        <li>{item.url}</li>
        {item.welcomes && <li>Good to ask: {item.welcomes.join('; ')}</li>}
        {item.refuses && <li>You will say no to: {item.refuses.join('; ')}</li>}
        <li>{openOffersTitle(item.open_offers)}</li>
        {item.offers?.map((offer, index) => <li key={index}>{offerLabel(offer)}: {offer.title}, {offerPrice(offer)}</li>)}
      </ul>
    </div>
  )
}

function Side({ kind, list, saved, reload }: { kind: DirectoryKind; list: string; saved?: ListingEntry; reload: () => Promise<void> }) {
  const [text, setText] = useState<EntryText>(saved?.text ?? emptyText)
  const [previewed, setPreviewed] = useState(text)
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState('')

  async function send(method: 'PUT' | 'DELETE', body?: EntryText & { listed: boolean }) {
    setBusy(true)
    setProblem('')
    try {
      await ownerApi(`/listing/${kind}`, method, body)
      await reload()
      setPreviewed(text)
    } catch (failure) {
      setProblem((failure as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const listed = saved?.listed ?? false
  const changed = text !== previewed

  return (
    <div className={styles.side} aria-busy={busy}>
      <EntryForm kind={kind} text={text} onChange={(changes) => setText({ ...text, ...changes })} onSubmit={() => send('PUT', { ...forKind(kind, text), listed: false })}>
        <button type="submit" disabled={busy || (listed && !changed)}>{listed ? 'Save the changes' : 'See what it will show'}</button>
      </EntryForm>
      <section className={styles.result} aria-label="What everyone sees">
        <h2>{listed ? 'Everyone sees this' : 'What everyone would see'}</h2>
        {saved ? <Preview item={saved.shown} /> : <p>Fill in your entry to see it here. Nobody else can see it yet.</p>}
        {saved && !listed && (
          <>
            <p>{changed ? 'You changed the text. Look at it again before you show it.' : 'Nobody else can see it yet.'}</p>
            <button type="button" className={styles.show} disabled={busy || changed} onClick={() => send('PUT', { ...saved.text, listed: true })}>Show this to everyone</button>
          </>
        )}
        {listed && (
          <>
            <p><a href={list}>See the public list</a></p>
            <button type="button" disabled={busy} onClick={() => send('DELETE')}>Leave the list</button>
            <p>Your entry and your page disappear at once. Your deals, offers and links go on as before.</p>
          </>
        )}
        <p role="alert" className={styles.problem}>{problem}</p>
      </section>
    </div>
  )
}

export function ListingPage() {
  const { data, error, reload } = useOwnerData(loadListing)
  const [kind, setKind] = useState<DirectoryKind>(() => (new URLSearchParams(location.search).get('as') === 'publisher' ? 'publisher' : 'maker'))

  if (error) return <OwnerPage title="Public list" ground="day"><Notice>Your entry could not be loaded. {error}</Notice></OwnerPage>
  if (data === undefined) return <OwnerPage title="Public list" ground="day"><Notice>One moment.</Notice></OwnerPage>

  return (
    <OwnerPage title="Public list" ground="day">
      <div className={styles.listing}>
        <h1>Your place on the public list</h1>
        <p className={styles.lead}>Being listed is your choice, and you can make deals without it. Allagio adds only your open offers, with their prices, and whether you proved your domain. It never shows your contact details, the limits you set for your agent, your deals or your earnings. Your agent can change the text or leave the list for you, but only you can turn it on.</p>
        <div className={styles.kinds} role="radiogroup" aria-label="Which list">
          {sides.map((side) => (
            <label key={side.kind}><input type="radio" name="kind" checked={side.kind === kind} onChange={() => setKind(side.kind)} />{side.name}</label>
          ))}
        </div>
        {sides.filter((side) => side.kind === kind).map(({ list }) => (
          <Side key={kind} kind={kind} list={list} saved={data.entries.find((saved) => saved.kind === kind)} reload={reload} />
        ))}
      </div>
    </OwnerPage>
  )
}
