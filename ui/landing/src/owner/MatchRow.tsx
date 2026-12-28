import { useId, useState } from 'react'
import { requestHref } from '@/marketplace/requests'
import { CopyLine } from '@/overnight/CopyLine'
import { agentLine, factsLine, levelNames, reasonsLine, type Match, type MatchGroup } from './matches'
import styles from './MatchRow.module.css'

type MatchRowProps = { group: MatchGroup; match: Match; busy: boolean; onHide: () => void }

export function MatchRow({ group, match, busy, onHide }: MatchRowProps) {
  const [sending, setSending] = useState(false)
  const lineId = useId()
  const good = reasonsLine(group.kind, match.for)
  const bad = reasonsLine(group.kind, match.against)

  return (
    <article className={`${styles.match} ${styles[match.level]}`}>
      <div className={styles.canal}>
        <svg viewBox="0 0 440 96" aria-hidden="true">
          <path className={styles.water} d="M0 74H440" />
          <path className={styles.yours} d="M2 34C14 42 29 44 45 44H124C137 44 145 38 150 28C150 45 141 58 125 58H35C19 58 7 48 2 34Z" />
          <path className={styles.theirs} d="M150 34C138 42 123 44 107 44H28C15 44 7 38 2 28C2 45 11 58 27 58H117C133 58 145 48 150 34Z" />
        </svg>
        <p>{levelNames[match.level]}</p>
      </div>
      <div className={styles.text}>
        <h3>{match.title}</h3>
        <p className={styles.facts}>{factsLine(match)}</p>
        {good && <p><b>For</b> {good}</p>}
        {bad && <p><b>Against</b> {bad}</p>}
      </div>
      <div className={styles.actions}>
        <button type="button" className={styles.send} aria-expanded={sending} aria-controls={lineId} onClick={() => setSending(!sending)}>Send my agent</button>
        {match.request && <a href={requestHref(match.id)}>See the request</a>}
        <button type="button" className={styles.hide} disabled={busy} onClick={onHide}>Not for me</button>
      </div>
      <div id={lineId} className={styles.line} hidden={!sending}>
        <p>Paste this into your agent.{match.request && <> No agent? <a href={`/owner/answer/${encodeURIComponent(match.id)}`}>Answer it yourself</a></>}</p>
        <CopyLine text={agentLine(group, match)} />
      </div>
    </article>
  )
}
