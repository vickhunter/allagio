import { useEffect, useState } from 'react'
import { track } from '@/lib/track'
import styles from './CopyLine.module.css'

type CopyState = 'idle' | 'copied' | 'failed'

const actionNames: Record<CopyState, string> = { idle: 'Copy', copied: 'Copied', failed: 'Select it' }

export function CopyLine({ text }: { text: string }) {
  const [state, setState] = useState<CopyState>('idle')

  useEffect(() => {
    if (state === 'idle') return
    const timer = setTimeout(() => setState('idle'), 1600)
    return () => clearTimeout(timer)
  }, [state])

  async function copy() {
    try {
      await navigator.clipboard.writeText(text)
      setState('copied')
      track('copy_agent_line')
    } catch {
      setState('failed')
    }
  }

  return (
    <button type="button" className={styles.line} onClick={copy}>
      <span className={styles.text}>{text}</span>
      <span className={styles.action} aria-live="polite">{actionNames[state]}</span>
    </button>
  )
}
