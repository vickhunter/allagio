declare module '@/components/join-prompt.mjs' {
  import type { ReactElement } from 'react'
  export const joinPrompt: string
  export const joinLead: string
  export const joinHeading: string
  export function JoinPrompt(props?: { line?: boolean; showMarks?: boolean; copyLabel?: string; copiedLabel?: string; copiedStatus?: string }): ReactElement
  export const clientMarks: readonly { name: string; d: string }[]
}

