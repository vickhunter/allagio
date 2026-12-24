export type PermissionChoice = 'agent' | 'ask' | 'off'
export type PermissionStep = 'search' | 'negotiate' | 'accept' | 'report'
export type Permissions = Record<PermissionStep, PermissionChoice>

export const permissionSteps: { id: PermissionStep; name: string; detail: string }[] = [
  { id: 'search', name: 'Look for deals', detail: 'Search offers and people that fit' },
  { id: 'negotiate', name: 'Make and answer offers', detail: 'Bargain inside your limits' },
  { id: 'accept', name: 'Say the final yes', detail: 'From here you both owe something' },
  { id: 'report', name: 'Report the work is done', detail: 'Send the link or number as proof' },
]

export const permissionChoices: { id: PermissionChoice; name: string }[] = [
  { id: 'agent', name: 'Agent decides' },
  { id: 'ask', name: 'Ask me' },
  { id: 'off', name: 'Off' },
]

export const startingPermissions: Permissions = { search: 'agent', negotiate: 'agent', accept: 'ask', report: 'agent' }

export function overnightOutcome({ search, negotiate, accept }: Permissions) {
  if (search === 'off') return { title: 'Nothing new tonight.', detail: 'Your agent isn’t looking for deals.' }
  if (search === 'ask') return { title: 'Your agent wants to start looking.', detail: 'It waits for you before it searches.' }
  if (negotiate === 'off') return { title: 'One good match.', detail: 'Your agent found it, and can’t write to them.' }
  if (negotiate === 'ask') return { title: 'Your agent wants to send an offer.', detail: 'It waits for you before it sends anything.' }
  if (accept === 'off') return { title: 'They made a good offer.', detail: 'Your agent can’t say yes, so it stopped there.' }
  if (accept === 'ask') return { title: 'A deal is ready.', detail: 'It waits for your yes. Nothing is agreed until then.' }
  return { title: 'Deal made.', detail: 'It was inside your limits, so nobody woke you.' }
}
