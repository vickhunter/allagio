import { useState } from 'react'
import { ownerApi } from './api'
import { accessEnded, type AgentRules } from './permissions'
import styles from './AgentAccess.module.css'

const day = (value: string) => new Date(value).toLocaleDateString('en-GB', { day: 'numeric', month: 'long' })

export function AgentAccess({ agent, onChange }: { agent: AgentRules; onChange: () => Promise<void> }) {
  const [asking, setAsking] = useState(false)
  const [saving, setSaving] = useState(false)
  const [problem, setProblem] = useState('')
  const { id, name, kind, expires_at: ends } = agent
  const ended = accessEnded(agent)

  async function send(action: 'disconnect' | 'reconnect') {
    setSaving(true)
    setProblem('')
    try {
      await ownerApi(`/agents/${encodeURIComponent(id)}/${action}`, 'POST')
      await onChange()
      setAsking(false)
    } catch (failure) {
      setProblem((failure as Error).message)
    } finally {
      setSaving(false)
    }
  }

  return (
    <section className={styles.access} aria-label={`Access of ${name}`}>
      {ended ? (
        <p><b>{name}’s access ended on {day(ends)}</b>It can’t do anything for you now. What it may do is still as you set it.</p>
      ) : (
        <p><b>{name} has access until {day(ends)}</b>{kind === 'joined' ? 'The date moves on each time it works for you.' : 'Then connect it again. What it may do stays as you set it.'}</p>
      )}
      {asking ? (
        <div className={styles.sure}>
          <span>{name} loses access at once, for good. This doesn’t end any deal.</span>
          <button type="button" className={styles.stop} disabled={saving} onClick={() => send('disconnect')}>Yes, disconnect it</button>
          <button type="button" className={styles.keep} disabled={saving} onClick={() => setAsking(false)}>Keep it</button>
        </div>
      ) : (
        <div className={styles.actions}>
          <button type="button" className={styles.ask} disabled={saving} onClick={() => setAsking(true)}>Disconnect</button>
          {ended && <button type="button" className={styles.back} disabled={saving} onClick={() => send('reconnect')}>Let it back in</button>}
        </div>
      )}
      <p className={styles.problem} role="alert">{problem}</p>
    </section>
  )
}
