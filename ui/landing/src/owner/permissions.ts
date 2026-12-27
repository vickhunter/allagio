import type { PermissionChoice, Permissions } from '../overnight/permissions'
import type { Money } from './types'

export type StepMode = 'auto' | 'ask' | 'off'
export type Rules = {
  steps?: Record<string, StepMode>
  max_per_deal?: Money | null
  max_per_month?: Money | null
  ask_above?: Money | null
  min_price?: Money | null
}
export type AgentRules = { id: string; owner_id?: string; name: string; kind: string; expires_at: string; own?: Rules | null; effective: Rules }
export type OwnerPermissions = { general: Rules; paused: boolean; agents: AgentRules[] }

export const accessEnded = ({ expires_at: ends }: AgentRules) => Date.parse(ends) <= Date.now()

const stepsBehind: Record<keyof Permissions, string[]> = {
  search: ['match'],
  negotiate: ['propose', 'counter'],
  accept: ['accept'],
  report: ['publish'],
}

const choices: Record<StepMode, PermissionChoice> = { auto: 'agent', ask: 'ask', off: 'off' }
const modes: Record<PermissionChoice, StepMode> = { agent: 'auto', ask: 'ask', off: 'off' }
const strictness: StepMode[] = ['auto', 'ask', 'off']

const strictest = (found: StepMode[]) => strictness[Math.max(...found.map((mode) => strictness.indexOf(mode)))]

export function toPermissions({ steps = {} }: Rules): Permissions {
  const choose = (step: keyof Permissions) => choices[strictest(stepsBehind[step].map((name) => steps[name] ?? 'ask'))]
  return { search: choose('search'), negotiate: choose('negotiate'), accept: choose('accept'), report: choose('report') }
}

export function changedSteps(before: Permissions, after: Permissions) {
  const changed = (Object.keys(stepsBehind) as (keyof Permissions)[]).filter((step) => before[step] !== after[step])
  return Object.fromEntries(changed.flatMap((step) => stepsBehind[step].map((name) => [name, modes[after[step]]])))
}

const decimals = (currency: string) => new Intl.NumberFormat('en', { style: 'currency', currency }).resolvedOptions().maximumFractionDigits ?? 2

export const typedAmount = (money?: Money | null) => (money ? String(money.amount_minor / 10 ** decimals(money.currency)) : '')

export function toMoney(typed: string, currency: string): Money | null {
  const amount = typed.trim()
  if (!amount) return null
  if (!/^\d+(\.\d+)?$/.test(amount)) throw new Error('Type the amount as a number, like 1200 or 12.50.')
  return { amount_minor: Math.round(Number(amount) * 10 ** decimals(currency)), currency }
}
