import styles from './DealRecord.module.css'

export type RecordLine = { on?: string; text: string; tone?: 'now' | 'bad' }

const shortDay = (value: string) => new Date(value).toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short' }).replace(',', '')

export function DealRecord({ lines }: { lines: RecordLine[] }) {
  return (
    <figure className={styles.record}>
      <figcaption>The record both of you have</figcaption>
      <dl>
        {lines.map(({ on, text, tone }) => on && (
          <div key={text} className={tone && styles[tone]}>
            <dt><time dateTime={on}>{shortDay(on)}</time></dt>
            <dd>{text}</dd>
          </div>
        ))}
      </dl>
    </figure>
  )
}
