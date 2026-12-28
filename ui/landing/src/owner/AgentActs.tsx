import { useEffect, useRef, useState } from 'react'
import { actPage, actWords, undoWarning, type Act } from './acts'
import { ownerApi } from './api'
import styles from './AgentActs.module.css'

function UndoButton({ act, onDone }: { act: Act; onDone: () => Promise<void> }) {
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState('')

  async function undo() {
    setBusy(true)
    setProblem('')
    try {
      await ownerApi(`/acts/${encodeURIComponent(act.id)}/undo`, 'POST')
      await onDone()
    } catch (failure) {
      setProblem((failure as Error).message)
      setBusy(false)
    }
  }

  return (
    <details>
      <summary aria-label={`Undo: ${actWords(act)} “${act.title}”`}>Undo</summary>
      <p>{undoWarning(act)}</p>
      <button type="button" disabled={busy} onClick={undo}>Yes, take it back</button>
      <p role="alert">{problem}</p>
    </details>
  )
}

type AgentActsProps = { acts?: Act[]; agentOf: (ownerId?: string) => string; onUndone: () => Promise<void> }

export function AgentActs({ acts, agentOf, onUndone }: AgentActsProps) {
  const [undone, setUndone] = useState('')
  const status = useRef<HTMLParagraphElement>(null)

  useEffect(() => { if (undone) status.current?.focus() }, [undone])

  async function onDone(act: Act) {
    setUndone('')
    await onUndone()
    setUndone(`Done. “${act.title}” is taken back.`)
  }

  return (
    <div className={styles.acts}>
      <h2>What your agent did on its own</h2>
      <p ref={status} role="status" tabIndex={-1}>{undone}</p>
      {!acts && <p>This could not be loaded. Please try again later.</p>}
      {acts?.length === 0 && <p>Nothing yet. Every step it takes without asking you shows up here.</p>}
      <ul>
        {acts?.map((act) => {
          const agent = agentOf(act.owner_id)
          return (
            <li key={act.id} className={act.undone_at && styles.undone}>
              <span>{agent && `${agent}: `}{actWords(act)} {actPage(act) ? <a href={actPage(act)}>{act.title || 'Untitled'}</a> : act.title || 'Untitled'}</span>
              {act.undoable ? <UndoButton act={act} onDone={() => onDone(act)} /> : <em>{act.undone_at ? 'Undone' : 'Can’t be undone'}</em>}
            </li>
          )
        })}
      </ul>
    </div>
  )
}
