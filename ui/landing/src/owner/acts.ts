export type Act = {
  id: string
  owner_id: string
  step: string
  kind: 'deal' | 'offer' | 'request' | 'space'
  subject: string
  title: string
  at: string
  undone_at?: string
  undoable: boolean
}

const listed: Record<Exclude<Act['kind'], 'deal'>, string> = {
  offer: 'Listed your offer',
  request: 'Listed your request',
  space: 'Listed your place',
}

const dealSteps: Record<string, string> = {
  propose: 'Made an offer for',
  counter: 'Asked for a change to',
  accept: 'Said yes to',
  decline: 'Said no to',
  execute: 'Reported the work for',
  revoke: 'Ended',
  dispute: 'Wrote in the dispute about',
  payout: 'Answered a payment for',
}

export const actWords = ({ kind, step }: Act) => (kind === 'deal' ? dealSteps[step] ?? 'Took a step in' : listed[kind])

export function undoWarning({ kind, step }: Act) {
  if (kind === 'deal') return `${step === 'accept' ? 'Your yes is' : 'This is'} taken back, and the talks about this deal end. They will see a no.`
  return 'It disappears at once. Offers you already got stay open.'
}

export function actPage({ kind, subject, owner_id: owner }: Act) {
  if (kind === 'deal') return `/owner/deals/${encodeURIComponent(subject)}?${new URLSearchParams({ owner })}`
  if (kind === 'space') return `/owner/spaces/${encodeURIComponent(subject)}?${new URLSearchParams({ owner })}`
  return kind === 'request' ? '/owner/requests' : undefined
}
