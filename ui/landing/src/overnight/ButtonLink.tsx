import type { ReactNode } from 'react'
import { useSource, withSource } from '@/lib/source'
import { routes } from './routes'
import styles from './ButtonLink.module.css'

type ButtonLinkProps = {
  href: string
  track: string
  tone?: 'sun' | 'ink' | 'white' | 'line'
  small?: boolean
  primary?: boolean
  event?: 'cta_click' | 'zip_download'
  children: ReactNode
}

const signsIn = (href: string) => href.startsWith(routes.connect) || href.startsWith('/auth/login')

export function ButtonLink({ href, track, tone = 'sun', small = false, primary = false, event = 'cta_click', children }: ButtonLinkProps) {
  const source = useSource()
  const className = [styles.button, styles[tone], small && styles.small].filter(Boolean).join(' ')
  return (
    <a className={className} href={withSource(href, source)} data-track={event} data-track-to={track} data-track-kind={signsIn(href) ? 'signin_click' : undefined} data-primary-action={primary || undefined}>
      {children}
    </a>
  )
}
