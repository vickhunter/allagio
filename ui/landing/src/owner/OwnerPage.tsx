import { useEffect, useState, type ReactNode } from 'react'
import { Logo } from '@/overnight/Logo'
import { SkipLink } from '@/overnight/SkipLink'
import { ownerApi } from './api'
import { connectedNews, memberName, type Member } from './members'
import styles from './OwnerPage.module.css'

export type Ground = 'day' | 'night' | 'morning' | 'noon' | 'gold' | 'missing'

const destinations = [
  { href: '/owner/deals', label: 'Your deals' },
  { href: '/owner/matches', label: 'Matches' },
  { href: '/marketplace/', label: 'Marketplace' },
  { href: '/owner/permissions', label: 'Permissions' },
  { href: '/owner', label: 'Account' },
]

export function OwnerPage({ title, ground, ownerId, children }: { title: string; ground: Ground; ownerId?: string; children: ReactNode }) {
  const [agents, setAgents] = useState<string[]>()
  const [members, setMembers] = useState<Member[]>([])
  const member = memberName(members, ownerId)

  useEffect(() => { document.title = `Allagio · ${title}` }, [title])

  useEffect(() => {
    ownerApi<{ grants?: { client_name: string }[] }>('/agents').then(({ grants }) => setAgents(grants?.map(({ client_name: name }) => name) ?? []), () => {})
  }, [])

  useEffect(() => {
    if (ownerId) ownerApi<{ members?: Member[] }>('/session').then((session) => setMembers(session.members ?? []), () => {})
  }, [ownerId])

  return (
    <div className={`${styles.page} ${styles[ground]}`}>
      <SkipLink />
      <header className={styles.header}>
        <Logo />
        <nav className={styles.nav} aria-label="Your account">
          {destinations.map(({ href, label }) => (
            <a key={href} href={href} aria-current={location.pathname === href ? 'page' : undefined}>{label}</a>
          ))}
        </nav>
        {agents && <a className={styles.agent} href={agents.length > 0 ? '/owner/permissions' : '/start/#connect'}>{connectedNews(agents)}</a>}
      </header>
      <main id="main">
        {member && <p className={styles.member}>For {member}</p>}
        {children}
      </main>
    </div>
  )
}

export function Notice({ children, action }: { children: ReactNode; action?: ReactNode }) {
  return (
    <section className={styles.notice}>
      <h1>{children}</h1>
      {action}
    </section>
  )
}
