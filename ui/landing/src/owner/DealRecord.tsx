import type { ReactNode } from 'react'
import styles from './DealRecord.module.css'

export type RecordLine = { on?: string; text: string; tone?: 'now' | 'bad' }

const shortDay = (value: string) => new Date(value).toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short' }).replace(',', '')

type Row = { name: ReactNode; text: string; tone?: RecordLine['tone'] }

export function RecordCard({ caption, rows }: { caption: string; rows: Row[] }) {
  return (
    <figure className={styles.record}>
      <figcaption>{caption}</figcaption>
      <dl>
        {rows.map(({ name, text, tone }) => (
          <div key={text} className={tone && styles[tone]}>
            <dt>{name}</dt>
            <dd>{text}</dd>
          </div>
        ))}
      </dl>
    </figure>
  )
}

export function DealRecord({ lines, caption = 'The record both of you have' }: { lines: RecordLine[]; caption?: string }) {
  const rows = lines.flatMap(({ on, text, tone }) => (on ? { name: <time dateTime={on}>{shortDay(on)}</time>, text, tone } : []))
  return <RecordCard caption={caption} rows={rows} />
}
