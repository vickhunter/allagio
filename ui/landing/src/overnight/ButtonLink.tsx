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
  children: ReactNode
}

export function ButtonLink({ href, track, tone = 'sun', small = false, primary = false, children }: ButtonLinkProps) {
  const source = useSource()
  const className = [styles.button, styles[tone], small && styles.small].filter(Boolean).join(' ')
  return (
    <a className={className} href={withSource(href, source)} data-track="cta_click" data-track-to={track} data-track-kind={href.startsWith(routes.connect) ? 'signin_click' : undefined} data-primary-action={primary || undefined}>
      {children}
    </a>
  )
}
