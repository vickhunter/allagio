import { useEffect, useState } from 'react'
import { Page } from '@/site/Page'
import { Badge } from '@/components/ui/badge'
import { useSource, withSource } from '@/lib/source'
import { countLine, getMember, httpsUrl, memberRoute, offersLine } from '@/directory/client.mjs'
import type { DirectoryCard } from '@/directory/types'
import { groupLabel, groupsOf, languageLabel } from './EntryLine'

function Mark({ name }: { name: string }) {
  const letter = Array.from(name.trim())[0]?.toUpperCase() || '·'
  return <span aria-hidden className="grid size-12 shrink-0 place-items-center rounded-xl border border-line bg-s2 font-display text-lg text-t1">{letter}</span>
}

function MissingProfile({ source }: { source: string }) {
  return (
    <Page page="missing">
      <section data-not-found className="mx-auto max-w-3xl px-5 pb-20 pt-16">
        <h1 className="h-display text-4xl sm:text-6xl">That page is not on Allagio.</h1>
        <p className="mt-4 text-lg leading-relaxed text-t2">The address does not match a page on this site.</p>
        <p className="mt-8 flex flex-wrap gap-3">
          <a className="inline-flex min-h-11 min-w-11 items-center rounded-xl bg-t1 px-5 font-semibold text-s0" href={withSource('/', source)}>Home</a>
          <a className="inline-flex min-h-11 min-w-11 items-center rounded-xl border border-line-strong px-5 font-semibold" href={withSource('/agents', source)}>Agents</a>
        </p>
      </section>
    </Page>
  )
}

export function DirectoryDetail() {
  const source = useSource()
  const [route] = useState(() => memberRoute(window.location.pathname))
  const [member, setMember] = useState<DirectoryCard | null>(null)
  const [missing, setMissing] = useState(false)

  useEffect(() => {
    if (!route) {
      setMissing(true)
      document.title = 'Allagio · Page not found'
      return
    }
    let gone = false
    getMember(route.kind, route.slug).then((item) => {
      if (gone) return
      setMember(item)
      document.title = `Allagio · ${item.name}`
    }).catch(() => {
      if (gone) return
      setMissing(true)
      document.title = 'Allagio · Page not found'
    })
    return () => { gone = true }
  }, [route])

  if (missing || !route) return <MissingProfile source={source} />
  if (!member) {
    return (
      <Page page="missing">
        <p role="status" className="mx-auto max-w-6xl px-5 py-16 text-t2">Loading the directory.</p>
      </Page>
    )
  }
  const site = httpsUrl(member.url)
  return (
    <Page page={member.kind === 'publisher' ? 'publishers' : 'makers'}>
      <article data-directory-detail className="mx-auto max-w-3xl px-5 py-16 md:py-20">
        <p className="eyebrow">{member.kind === 'maker' ? 'Maker' : 'Publisher'}</p>
        <div className="mt-4 flex items-start gap-4">
          <Mark name={member.name} />
          <div className="min-w-0">
            <h1 className="h-display break-words text-4xl sm:text-5xl">{member.name}</h1>
            {member.verified ? <Badge variant="neutral" className="mt-3">Domain proved</Badge> : null}
          </div>
        </div>
        <p className="mt-6 text-lg leading-relaxed text-t2">{member.summary}</p>
        <p className="mt-4 text-sm"><span className="text-t2">Languages </span>{member.languages.map(languageLabel).join(', ')}</p>
        <p className="mt-1 text-sm"><span className="text-t2">{member.kind === 'maker' ? 'Categories ' : 'Topics '}</span>{groupsOf(member).map(groupLabel).join(', ')}</p>
        <p className="mt-1 text-sm">{countLine(member)}</p>
        {member.kind === 'publisher' && <p className="mt-1 text-sm">{offersLine(member)}</p>}
        {member.welcomes && <p className="mt-1 text-sm"><span className="text-t2">Welcomes </span>{member.welcomes}</p>}
        {member.refuses && <p className="mt-1 text-sm"><span className="text-t2">Refuses </span>{member.refuses}</p>}
        {site ? <p className="mt-4 break-all text-sm"><a className="inline-flex min-h-11 items-center underline underline-offset-4" href={site}>{site}</a></p> : null}
      </article>
    </Page>
  )
}
