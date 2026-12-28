import type { FinishedPage } from '@/finished/deals'
import type { DealDetail } from './types'

export type OwnPart = { name: string; website: string; comment: string; hide_price: boolean }

export type PublicPageView = {
  state: 'form' | 'changed' | 'waiting' | 'live' | 'down'
  page: FinishedPage
  page_hash: string
  yours: OwnPart
  you: 0 | 1
  finished: boolean
  paid: [string, string]
  payees: (0 | 1)[]
  they_hide_price: boolean
  your_yes_at?: string
  their_yes_at?: string
  refusal?: string
  url?: string
  published_at?: string
  taken_down?: { at: string; by_you: boolean }
}

export const otherName = ({ page, you }: PublicPageView) => page.sides[1 - you].name || 'the other side'

export const atStart = (text: string) => text[0].toUpperCase() + text.slice(1)

const straightTo = ', paid straight to the other side.'
const arrived = ' confirmed that the money arrived.'
const hiddenPayment = 'A payment straight to the other side. The amount is hidden.'

export function previewOf({ page, paid, payees, you, they_hide_price: theyHide }: PublicPageView, own: OwnPart): FinishedPage {
  const hasMoney = paid.some(Boolean)
  const hidden = hasMoney && (theyHide || own.hide_price)
  const total = paid.filter(Boolean).join(' and ')
  const names = page.sides.map(({ name }, index) => (index === you ? own.name.trim() : name) || 'The other side')
  const firstPayment = page.proof.length - payees.length
  return {
    ...page,
    proof: page.proof.map((line, index) => (index < firstPayment ? line : { ...line, text: names[payees[index - firstPayment]] + arrived })),
    price: !hasMoney ? page.price : hidden ? 'Hidden by an owner' : total,
    price_hidden: hidden,
    sides: page.sides.map((side, index) => ({
      ...side,
      ...(index === you && { name: own.name.trim(), website: own.website, comment: own.comment.trim() }),
      gave: paid[index] ? [...side.gave.slice(0, -1), hidden ? hiddenPayment : `${paid[index]}${straightTo}`] : side.gave,
    })) as FinishedPage['sides'],
  }
}

type News = { headline: string; text: string; link: string }

export function publicPageNews({ public_page: page }: DealDetail): News | undefined {
  if (!page) return undefined
  if (page.state === 'live') return { headline: 'This deal is public', text: 'Anyone can read its page. You can take it down at any time.', link: 'See the page or take it down' }
  if (page.state === 'waiting') return { headline: 'You said yes to a public page', text: 'It isn’t public yet.', link: 'See what it waits for' }
  if (page.state === 'changed') return { headline: 'The public page changed', text: 'Your yes was for the old version. Read the new one and decide again.', link: 'Read the page' }
  if (page.they_said_yes) return { headline: 'They want to show this deal to others', text: 'It goes public only if you say yes to the same page.', link: 'Read the page and decide' }
  if (page.state === 'down') return { headline: 'The public page is down', text: 'It comes back only if you both say yes again.', link: 'Read the page again' }
  return { headline: 'Show this deal to others?', text: 'It’s done on both sides. It can have a public page if you both say yes.', link: 'See what the page would say' }
}
