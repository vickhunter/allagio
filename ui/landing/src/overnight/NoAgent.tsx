import type { ReactNode } from 'react'
import { signInHref, useSource } from '@/lib/source'
import styles from './NoAgent.module.css'

export function NoAgent({ href, children }: { href: string; children: ReactNode }) {
  const source = useSource()
  return <p className={styles.line}>No agent? <a href={signInHref(href, source)} data-track="cta_click" data-track-to="no_agent" data-track-kind="signin_click">{children}</a></p>
}
