import type { ReactNode } from 'react'
import styles from './Moment.module.css'

export function Moment({ headline, text, aside, children }: { headline: string; text: string; aside?: ReactNode; children?: ReactNode }) {
  return (
    <>
      <section className={styles.top}>
        <div>
          <h1>{headline}</h1>
          <p>{text}</p>
        </div>
        {aside}
      </section>
      {children && <section className={styles.low}>{children}</section>}
    </>
  )
}

export function Panel({ headline, text, children }: { headline: string; text: string; children: ReactNode }) {
  return (
    <div className={styles.panel}>
      <div>
        <h2>{headline}</h2>
        <p>{text}</p>
      </div>
      {children}
    </div>
  )
}
