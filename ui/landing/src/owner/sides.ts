import type { Approval, Deal } from './types'

export type Sides = { isYours: (by: string) => boolean; others: string[] }

export function sidesOf({ role, parties = [], counterparty }: Pick<Deal, 'role' | 'parties' | 'counterparty'>): Sides {
  const yourSeats = parties.filter(({ you }) => you).map(({ id }) => id)
  const others = parties.filter(({ you }) => !you).map(({ id }) => id)
  return { isYours: (by) => by === role || yourSeats.includes(by), others: others.length > 0 || !counterparty ? others : [counterparty] }
}

export function sidesOfUnsent({ counterparty }: Pick<Approval, 'counterparty'>): Sides {
  const others = counterparty?.split(', ') ?? []
  return { isYours: (by) => by !== 'acceptor' && !others.includes(by), others }
}

export const partyName = (id: string) => id.replace(/^orp:/, '')
