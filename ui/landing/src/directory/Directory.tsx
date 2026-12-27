import { useEffect, useRef, useState } from 'react'
import { countLine, listDirectory, wantsFixtures } from '@/directory/client.mjs'
import type { DirectoryCard, DirectoryKind } from '@/directory/types'
import { useSource, withSource } from '@/lib/source'
import { categories, categoryLabelOf } from '@/marketplace/categories.mjs'
import { ButtonLink } from '@/overnight/ButtonLink'
import page from '@/overnight/page.module.css'
import { routes } from '@/overnight/routes'
import styles from './Directory.module.css'

type View = 'loading' | 'empty' | 'nomatch' | 'results' | 'error'
type Query = { q: string; group: string; lang: string }

const kinds = {
  maker: { people: 'makers', path: routes.getCustomers, connect: routes.connect, groupKey: 'category', groupName: 'Category', anyGroup: 'Every category' },
  publisher: { people: 'publishers', path: routes.earn, connect: routes.startEarning, groupKey: 'topic', groupName: 'Subject', anyGroup: 'Every subject' },
}

const categorySlugs = categories.map(({ slug }) => slug)
const commonLanguages = ['de', 'en', 'es', 'fr', 'it', 'pt']

const languageNames = new Intl.DisplayNames(['en'], { type: 'language', fallback: 'code' })

function languageLabel(code: string) {
  try {
    return languageNames.of(code) ?? code
  } catch {
    return code
  }
}

const groupLabel = (slug: string) => categoryLabelOf(slug) || slug
const groupsOf = (item: DirectoryCard) => item.categories ?? item.topics ?? []

function queryInAddress(kind: DirectoryKind): Query {
  const params = new URLSearchParams(location.search)
  return { q: params.get('q') ?? '', group: params.get(kinds[kind].groupKey) ?? '', lang: params.get('lang') ?? '' }
}

type FilterProps = {
  name: string
  any: string
  value: string
  values: string[]
  label: (value: string) => string
  onChange: (value: string) => void
}

function Filter({ name, any, value, values, label, onChange }: FilterProps) {
  const options = [...new Set(value ? [...values, value] : values)].sort((a, b) => label(a).localeCompare(label(b)))
  return (
    <label>
      <span>{name}</span>
      <select value={value} onChange={(event) => onChange(event.target.value)}>
        <option value="">{any}</option>
        {options.map((option) => <option key={option} value={option}>{label(option)}</option>)}
      </select>
    </label>
  )
}

function Row({ item }: { item: DirectoryCard }) {
  const source = useSource()
  const profile = kinds[item.kind].path + encodeURIComponent(item.slug) + (wantsFixtures() ? '?directoryFixtures=1' : '')
  return (
    <li data-member>
      <a className={styles.row} href={withSource(profile, source)}>
        <h3>{item.name}</h3>
        {item.verified && <span className={styles.proved}>Domain proved</span>}
        <span className={styles.summary}>{item.summary}</span>
        <span className={styles.tags}>{[groupsOf(item).map(groupLabel), item.languages.map(languageLabel)].map((labels) => labels.join(', ')).join(' · ')}</span>
        <span className={styles.count}>{countLine(item)}</span>
      </a>
    </li>
  )
}

export function DirectorySection({ kind }: { kind: DirectoryKind }) {
  const { people, connect, groupKey, groupName, anyGroup } = kinds[kind]
  const [query, setQuery] = useState(() => queryInAddress(kind))
  const [view, setView] = useState<View>('loading')
  const [items, setItems] = useState<DirectoryCard[]>([])
  const [seen, setSeen] = useState<DirectoryCard[]>([])
  const [cursor, setCursor] = useState<string | null>(null)
  const applied = useRef(query)
  const latest = useRef(0)

  async function load(next: Query, from = '') {
    const request = ++latest.current
    const { q, group, lang } = next
    applied.current = next
    if (!from) setView('loading')
    try {
      const found = await listDirectory(kind, { q, lang, cursor: from, limit: wantsFixtures() ? 1 : 24, [groupKey]: group })
      if (request !== latest.current) return
      const shown = from ? [...items, ...found.items] : found.items
      setItems(shown)
      setSeen((before) => [...before, ...found.items])
      setCursor(found.next_cursor)
      if (shown.length) setView('results')
      else setView(q || group || lang ? 'nomatch' : 'empty')
    } catch {
      if (request === latest.current && !from) setView('error')
    }
  }

  function apply(changes: Partial<Query>) {
    const next = { ...query, ...changes }
    setQuery(next)
    load(next)
  }

  useEffect(() => { load(applied.current) }, [kind])

  const searchable = seen.length > 0 || Boolean(applied.current.q || applied.current.group || applied.current.lang)

  return (
    <section id="directory" className={`${page.band} ${styles.directory}`} aria-labelledby="directory-h" data-directory-view={view} data-directory-kind={kind}>
      <div className={styles.intro}>
        <h2 id="directory-h">{people === 'makers' ? 'Makers' : 'Publishers'} who chose to be listed</h2>
        <p>Being listed is a choice. Everyone else stays private and can still make deals.</p>
      </div>
      {searchable && (
        <form className={styles.filters} onSubmit={(event) => { event.preventDefault(); load(query) }}>
          <label>
            <span>Search</span>
            <input type="search" placeholder="A name or a subject" value={query.q} onChange={(event) => setQuery({ ...query, q: event.target.value })} />
          </label>
          <Filter name={groupName} any={anyGroup} value={query.group} values={[...categorySlugs, ...seen.flatMap(groupsOf)]} label={groupLabel} onChange={(group) => apply({ group })} />
          <Filter name="Language" any="Every language" value={query.lang} values={[...commonLanguages, ...seen.flatMap(({ languages }) => languages)]} label={languageLabel} onChange={(lang) => apply({ lang })} />
        </form>
      )}
      {view === 'loading' && <p className={styles.state} role="status">Loading the list.</p>}
      {view === 'error' && (
        <div className={styles.state}>
          <p role="alert">The list could not load.</p>
          <button type="button" onClick={() => load(applied.current)}>Retry</button>
        </div>
      )}
      {view === 'empty' && (
        <div className={styles.state} role="status">
          <h3>No {people} are listed yet.</h3>
          <p>Adding yourself isn’t possible yet. You can make deals without being listed.</p>
        </div>
      )}
      {view === 'nomatch' && <p className={styles.state} role="status">No {people} match this search.</p>}
      {view === 'results' && (
        <>
          <ul>{items.map((item) => <Row key={item.id} item={item} />)}</ul>
          {cursor && <button type="button" onClick={() => load(applied.current, cursor)}>Load more</button>}
          {wantsFixtures() && <p className={styles.note}>TEST data</p>}
        </>
      )}
      <div id="add-yours" className={styles.add}>
        <ButtonLink href={connect} track={`list_${people}`} tone="ink">Connect your agent</ButtonLink>
      </div>
    </section>
  )
}
