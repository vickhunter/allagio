import { useEffect, useState, type ReactNode } from 'react'
import { Logo } from '@/overnight/Logo'
import { SkipLink } from '@/overnight/SkipLink'
import { ownerApi } from './api'
import styles from './OwnerPage.module.css'

export type Ground = 'day' | 'night' | 'morning' | 'noon' | 'missing'

const destinations = [
  { href: '/owner/deals', label: 'Your deals' },
  { href: '/marketplace/', label: 'Marketplace' },
  { href: '/owner/permissions', label: 'Permissions' },
  { href: '/owner', label: 'Account' },
]

export function OwnerPage({ title, ground, children }: { title: string; ground: Ground; children: ReactNode }) {
  const [agent, setAgent] = useState<string>()

  useEffect(() => { document.title = `Allagio · ${title}` }, [title])

  useEffect(() => {
    ownerApi<{ grants?: { client_name: string }[] }>('/agents').then(({ grants }) => setAgent(grants?.[0]?.client_name ?? ''), () => {})
  }, [])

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
        {agent !== undefined && <a className={styles.agent} href={agent ? '/owner/permissions' : '/start/#connect'}>{agent ? `${agent} is connected` : 'Connect your agent'}</a>}
      </header>
      <main id="main">{children}</main>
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
