import { useEffect, useState } from 'react'
import { track } from '@/lib/track'

type CopyState = 'idle' | 'copied' | 'failed'

const actionNames: Record<CopyState, string> = { idle: 'Copy', copied: 'Copied', failed: 'Select it' }

export function useCopy(text: string) {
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

  return { copy, action: actionNames[state] }
}
