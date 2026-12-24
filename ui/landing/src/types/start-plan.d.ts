declare module '@/start/plan.mjs' {
  export type Plan = {
    goal: 'customers' | 'earn' | 'trade'
    address: string
    mostPerDeal: number
    mostPerMonth: number
    leastPerMention: number
    mentionsPerMonth: number
    finalYes: 'me' | 'agent'
    gives: 'spot' | 'mention'
    piecesPerMention: number
  }
  export const startingPlan: Plan
  export function euros(amount: number): string
  export function agentLine(plan: Plan): string
}
