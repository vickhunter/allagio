import type { ReactNode } from 'react'
import { useAddressedSection } from '@/lib/useAddressedSection'
import { SiteFooter } from './SiteFooter'
import { SiteHeader } from './SiteHeader'
import { SkipLink } from './SkipLink'
import styles from './PublicPage.module.css'

type PublicPageProps = {
  ground?: 'noon' | 'dusk' | 'day' | 'water' | 'sun' | 'gold' | 'morning' | 'night'
  footer?: boolean
  children: ReactNode
}

export function PublicPage({ ground = 'noon', footer = true, children }: PublicPageProps) {
  useAddressedSection()
  return (
    <div className={styles[ground]}>
      <SkipLink />
      <SiteHeader />
      <main id="main">{children}</main>
      {footer && <SiteFooter />}
    </div>
  )
}
