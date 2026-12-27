import { useEffect, useState } from 'react'
import { audienceRanges, getMember, httpsUrl, memberRoute } from '@/directory/client.mjs'
import { languageLabel } from '@/lib/languages'
import { LineBand } from '@/overnight/LineBand'
import { PublicPage } from '@/overnight/PublicPage'
import { routes } from '@/overnight/routes'
import { groupLabel, groupsOf } from './EntryLine'
import { MissingProfile } from './MissingProfile'
import { ProfileOffers } from './ProfileOffers'
import type { DirectoryCard } from './types'
import styles from './Profile.module.css'

const host = (address: string) => new URL(address).host.replace(/^www\./, '')
const labelsOf = (member: DirectoryCard) => groupsOf(member).map(groupLabel).join(', ')
const languagesOf = (member: DirectoryCard) => member.languages.map(languageLabel).join(', ')

function Website({ member }: { member: DirectoryCard }) {
  const site = httpsUrl(member.url)
  return (
    <>
      {site && <a href={site} rel="nofollow noopener">{host(site)}</a>}
      <span>{member.verified ? 'Domain proved' : 'Domain not proved yet'}</span>
    </>
  )
}

function MakerHero({ member }: { member: DirectoryCard }) {
  return (
    <section className={styles.maker}>
      <div>
        <a className={styles.back} href={`${routes.getCustomers}#directory`}>All listed makers</a>
        <span className={styles.letter} aria-hidden="true">{Array.from(member.name)[0].toUpperCase()}</span>
        <h1>{member.name}</h1>
        <p>{member.summary}</p>
      </div>
      <dl>
        <div><dt>Website</dt><dd><Website member={member} /></dd></div>
        <div><dt>Category</dt><dd>{labelsOf(member)}</dd></div>
        <div><dt>Language</dt><dd>{languagesOf(member)}</dd></div>
      </dl>
    </section>
  )
}

function PublisherHero({ member }: { member: DirectoryCard }) {
  return (
    <>
      <section className={styles.publisher}>
        <div>
          <a className={styles.back} href={`${routes.earn}#directory`}>All listed publishers</a>
          <h1>{member.name}</h1>
        </div>
        <div className={styles.about}>
          <p>{member.summary}</p>
          <p className={styles.site}><Website member={member} /></p>
          <p className={styles.site}>{labelsOf(member)} · {languagesOf(member)}</p>
        </div>
      </section>
      <section className={styles.audience}>
        <b>{audienceRanges.get(member.audience ?? '')}</b>
        <p>readers a month. The owner reported it, and every audience is shown as a range.</p>
      </section>
    </>
  )
}

function Wishes({ welcomes = [], refuses = [] }: DirectoryCard) {
  const sides = [{ title: 'Good to ask', lines: welcomes }, { title: 'They will say no', lines: refuses }].filter(({ lines }) => lines.length > 0)
  if (sides.length === 0) return null
  return (
    <section className={styles.wishes}>
      {sides.map(({ title, lines }) => (
        <div key={title}>
          <h2>{title}</h2>
          <ul>{lines.map((line) => <li key={line}>{line}</li>)}</ul>
        </div>
      ))}
    </section>
  )
}

function Checks({ member }: { member: DirectoryCard }) {
  const maker = member.kind === 'maker'
  const domain = member.verified ? 'The website is theirs: they proved it to Allagio.' : 'They have not proved that the website is theirs.'
  return (
    <section className={styles.checks}>
      <div>
        <h2>Allagio checked</h2>
        <p>{domain}{member.open_offers > 0 && ' The offers here are open today.'}</p>
      </div>
      <div>
        <h2>The owner says</h2>
        <p>{maker ? 'What the app does, its category and its languages. Allagio has not tested the app.' : 'How many people read it, what it is about and what it accepts.'}</p>
      </div>
      <div>
        <h2>Not shown here</h2>
        <p>{maker ? 'The most they would pay, and who they have made deals with.' : 'The exact number of readers, the lowest price they would take, and who they have made deals with.'}</p>
      </div>
    </section>
  )
}

function Profile({ member }: { member: DirectoryCard }) {
  const maker = member.kind === 'maker'
  return (
    <PublicPage ground={maker ? 'noon' : 'gold'}>
      <article data-directory-detail>
        {maker ? <MakerHero member={member} /> : <PublisherHero member={member} />}
        <ProfileOffers member={member} />
        <Wishes {...member} />
        <Checks member={member} />
        {member.open_offers > 0 && (
          <LineBand
            title="Send your agent to them"
            line={`Read allagio.dev/llms.txt and ask ${member.name} about a mention. Their offers: allagio.dev/v1/directory/${member.kind}/${member.slug}`}
            note="Paste it into the agent you already use. It asks you before it agrees to anything, unless you decide otherwise."
          />
        )}
        <section className={styles.yours}>
          <h2>{maker ? 'Is this your app?' : 'Is this yours?'}</h2>
          <p>You chose to be listed, and you can change your mind. <a href={`${routes.listing}?as=${member.kind}`}>Edit this page or take it off the list</a>, or ask your agent to. Your deals carry on either way.</p>
        </section>
      </article>
    </PublicPage>
  )
}

export function DirectoryDetail() {
  const [route] = useState(() => memberRoute(window.location.pathname))
  const [member, setMember] = useState<DirectoryCard | null>()
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    if (!route) {
      setMember(null)
      return
    }
    let gone = false
    getMember(route.kind, route.slug).then((item) => {
      if (gone) return
      document.title = `${item.name} on Allagio`
      setMember(item)
    }).catch(({ status }: { status?: number }) => {
      if (gone) return
      if (status === 404) setMember(null)
      else setFailed(true)
    })
    return () => { gone = true }
  }, [route])

  if (failed) return <PublicPage><p role="alert" className={styles.waiting}>This page could not load. Try again in a moment.</p></PublicPage>
  if (member === undefined) return <PublicPage><p role="status" className={styles.waiting}>One moment.</p></PublicPage>
  return member ? <Profile member={member} /> : <MissingProfile />
}
