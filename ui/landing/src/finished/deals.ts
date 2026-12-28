export type DealSide = { name: string; website: string; gave: string[]; comment?: string }

export type DealProof = { at?: string; text: string; url?: string }

export type FinishedPage = {
  title: string
  kind: string
  price: string
  price_hidden: boolean
  finished_at: string
  sides: [DealSide, DealSide]
  proof: DealProof[]
}

export type PublishedDeal = FinishedPage & {
  slug: string
  last_looks?: { obligation: string; there: boolean; at?: string; text: string }[]
}

export class DealsError extends Error {
  status: number
  constructor(status: number) {
    super(`finished deals answered ${status}`)
    this.status = status
  }
}

async function read<T>(path: string): Promise<T> {
  const response = await fetch(`/v1/deals/finished${path}`)
  if (!response.ok) throw new DealsError(response.status)
  return response.json()
}

export const fetchFinishedDeals = () => read<{ deals: PublishedDeal[] }>('').then(({ deals }) => deals)

export const fetchFinishedDeal = (slug: string) => read<PublishedDeal>(`/${encodeURIComponent(slug)}`)

export const namesOf = ({ sides }: FinishedPage) => sides.map(({ name }) => name).join(' and ')

export const fullDay = (value: string) =>
  new Date(value).toLocaleDateString('en-GB', { day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' })

export function hostOf(address: string) {
  try {
    return new URL(address).host.replace(/^www\./, '')
  } catch {
    return address
  }
}
