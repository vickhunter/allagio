import { useEffect, useState } from 'react'
import { longDate } from '@/legal/copy'
import { useSource, withSource } from '@/lib/source'
import { PublicPage } from '@/overnight/PublicPage'
import { answers, counts, type PlainPage, type PlainSection } from './copy'
import styles from './PlainDocument.module.css'

type Counts = Partial<Record<(typeof counts)[number]['key'], number>>

async function readCounts(): Promise<Counts> {
  const response = await fetch('/v1/stats')
  if (!response.ok) throw new Error('no counts')
  return response.json()
}

function ListedNow() {
  const [listed, setListed] = useState<Counts>()
  useEffect(() => { readCounts().then(setListed, () => setListed({})) }, [])
  return (
    <dl className={styles.counts} aria-busy={!listed}>
      {counts.map(({ key, name }) => <div key={key}><dt>{name}</dt><dd>{listed ? listed[key] ?? 'unknown' : '…'}</dd></div>)}
    </dl>
  )
}

function Section({ title, paragraphs = [], items = [], links = [], counts: listsCounts }: PlainSection) {
  const source = useSource()
  return (
    <section>
      <h2>{title}</h2>
      {listsCounts && <ListedNow />}
      {items.length > 0 && <ul>{items.map((item) => <li key={item}>{item}</li>)}</ul>}
      {paragraphs.map((text) => <p key={text}>{text}</p>)}
      {links.length > 0 && (
        <p className={styles.links}>
          {links.map(({ href, label }) => <a key={href} href={href.startsWith('/') ? withSource(href, source) : href}>{label}</a>)}
        </p>
      )}
    </section>
  )
}

export function PlainDocument({ page }: { page: PlainPage }) {
  const source = useSource()
  return (
    <PublicPage ground="day">
      <article className={styles.document}>
        <h1>{page.title}</h1>
        <p className={styles.lead}>{page.lead}</p>
        <p className={styles.updated}>Last updated <time dateTime={page.updated}>{longDate(page.updated)}</time></p>
        {page.sections.map((section) => <Section key={section.title} {...section} />)}
        <nav aria-label="Common questions">
          <h2>Common questions</h2>
          <p className={styles.links}>
            {answers.filter(({ name }) => name !== page.name).map(({ name, title }) => <a key={name} href={withSource(`/${name}/`, source)}>{title}</a>)}
          </p>
        </nav>
      </article>
    </PublicPage>
  )
}
