export type Money = { amount_minor: number; currency: string }

export type Pay = { per?: string; amount?: Money; rate_bps?: number; cap?: Money }

export type Obligation = Pay & {
  id: string
  by: string
  action: string
  space?: { id?: string; kinds?: string[] }
  content?: { link?: boolean; direct?: boolean; brief?: string; copy?: string; must_include?: string[] }
  destination?: string
  target?: string
  count?: number
  clicks?: number
  credits?: number
  after?: string
  due?: string
  keep?: string
  proof?: string[]
}

export type Terms = { title?: string; disclosure?: { label?: string }; obligations?: Obligation[] }

export type ObligationProgress = { id: string; state: string; method?: string; url?: string; verified_at?: string; reported_at?: string; answered_at?: string; answered_by_you?: boolean; unsettled?: boolean; test_fixture?: boolean }

export type Confirmation = { obligation: string; by: string; yours: boolean }

export type Deal = {
  id: string
  owner_id?: string
  state: string
  role: string
  title: string
  side?: 'customers' | 'earning'
  pay?: Pay
  counterparty?: string
  parties?: { id: string; role?: string; you: boolean }[]
  waiting_on_you: boolean
  your_turn?: boolean
  waiting_step?: string
  confirm?: Confirmation[]
  updated_at: string
}

export type Payout = {
  id: string
  obligation: string
  state: 'held' | 'payable' | 'sent' | 'paid'
  amount: Money
  pays: boolean
  waits_for_you: boolean
  ref?: string
  not_arrived?: boolean
  hold_until?: string
  needs_transaction?: boolean
  pay_to?: { network: string; address: string; ref: string }[]
}

export type DealDetail = Deal & { terms?: Terms; terms_hash?: string; obligations?: ObligationProgress[]; payouts?: Payout[]; request?: string; answer_by?: string; places?: { obligation: string; title: string; kind: string; url?: string }[] }

export type DealEvent = { type: string; from: string; by?: string; ts: string; state?: string; result?: string; method?: string; note?: string; action?: string }

export type Space = { title?: string; kind?: string; locator?: string }

export type AskFacts = {
  looking_for?: string
  gives?: string
  space_kinds?: string[]
  topics?: string[]
  price?: Money
  name?: string
  email?: string
  domain?: string
  role?: string
  product?: string
  surface_url?: string
  copy?: string
  disclosure?: string
  context?: string
  action?: string
  amount?: number
  currency?: string
  reference?: string
  provider_reference?: string
  instructions?: string
  expires_at?: string
  terms?: { commission_type?: string; commission_value_minor?: number; currency?: string }
}

export type Approval = {
  id: string
  owner_id?: string
  kind: 'deal' | 'proposal' | 'counter' | 'offer' | 'space' | 'step' | 'placement' | 'request'
  step: string
  deal_id?: string
  title: string
  terms?: Terms & Space & AskFacts
  terms_hash: string
  reasons?: string[]
  since?: string
  counterparty?: string
  warning?: string
}
