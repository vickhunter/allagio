import type { ReactNode } from 'react'
import { SiteFooter } from './SiteFooter'
import { SiteHeader } from './SiteHeader'
import { SkipLink } from './SkipLink'
import styles from './PublicPage.module.css'

type PublicPageProps = {
  ground?: 'noon' | 'dusk' | 'day' | 'water'
  children: ReactNode
}

export function PublicPage({ ground = 'noon', children }: PublicPageProps) {
  return (
    <div className={styles[ground]}>
      <SkipLink />
      <SiteHeader />
      <main id="main">{children}</main>
      <SiteFooter />
    </div>
  )
}
