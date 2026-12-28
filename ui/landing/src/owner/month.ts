import type { Rules } from './permissions'
import type { Money } from './types'
import { money } from './wording.ts'

export type MonthMoney = { spent: Money[]; earned: Money[] }

export const monthName = (now: Date) => now.toLocaleDateString('en', { month: 'long', timeZone: 'UTC' })

export const total = (sums: Money[]) => new Intl.ListFormat('en-GB').format(sums.map(money))

export function meterOf(spent: Money[], { max_per_month: limit }: Rules) {
  if (!limit) return undefined
  const { amount_minor: used } = spent.find(({ currency }) => currency === limit.currency) ?? { amount_minor: 0 }
  return {
    used: { amount_minor: used, currency: limit.currency },
    limit,
    percent: limit.amount_minor > 0 ? Math.min(100, (used / limit.amount_minor) * 100) : 100,
    others: spent.filter(({ currency }) => currency !== limit.currency),
  }
}
