declare module '@/start/plan.mjs' {
  export type Plan = {
    goal: 'customers' | 'earn' | 'trade'
    address: string
    mostPerDeal: number
    mostPerMonth: number
    leastPerMention: number
    mentionsPerMonth: number
    finalYes: 'me' | 'agent'
  }
  export const startingPlan: Plan
  export function euros(amount: number): string
  export function agentLine(plan: Plan): string
}
