import { openStates } from './day.ts'
import type { AskFacts, Deal } from './types'
import { money } from './wording.ts'

export type OwnerRequest = {
  id: string
  owner_id: string
  asks: AskFacts & { title: string }
  status: 'listed' | 'waiting' | 'expired'
  waiting: boolean
  expires_at?: string
  answers: Deal[]
}

const dayInMs = 24 * 60 * 60 * 1000
const renewWithinDays = 7
const showsForDays = 30
const words = ['No', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine', 'Ten']

const counted = (count: number, one: string) => `${words[count] ?? count} ${one}${count === 1 ? '' : 's'}`
const day = (value: string | number) => new Date(value).toLocaleDateString('en-GB', { day: 'numeric', month: 'long' })

export const openOffers = ({ answers }: OwnerRequest) => answers.filter(({ state }) => openStates.includes(state)).length

const isOpen = ({ status }: OwnerRequest) => status !== 'expired'

export const lastDay = (now: number) => day(now + showsForDays * dayInMs)

export function requestsHeadline(requests: OwnerRequest[]) {
  const open = requests.filter(isOpen).length
  if (open === 0) return 'You’re not looking for anything.'
  return `You’re looking for ${counted(open, 'thing').toLowerCase()}.`
}

export function requestsNews(requests: OwnerRequest[]) {
  const open = requests.filter(isOpen)
  if (open.length === 0) return 'Nothing right now'
  const offers = open.reduce((sum, request) => sum + openOffers(request), 0)
  return `${counted(open.length, 'request')}, ${counted(offers, 'offer').toLowerCase()}`
}

export function requestStatus({ status, expires_at: ends }: OwnerRequest) {
  if (status === 'waiting') return ends ? `Stopped on ${day(ends)}` : 'Not shown yet'
  return `${status === 'listed' ? 'Shown until' : 'Stopped on'} ${day(ends!)}`
}

export function requestTerms({ asks: { price, gives } }: OwnerRequest) {
  return [price && `${money(price)} to discuss.`, gives].filter(Boolean).join(' ')
}

export function offersTitle(request: OwnerRequest) {
  const open = openOffers(request)
  if (open > 0) return counted(open, 'offer')
  if (request.answers.length > 0) return 'No open offers'
  return request.status === 'expired' ? 'It got no offers' : 'No offers yet'
}

export function stopsSoon({ status, expires_at: ends }: OwnerRequest, now: number) {
  if (status !== 'listed' || !ends) return ''
  const days = Math.ceil((Date.parse(ends) - now) / dayInMs)
  if (days > renewWithinDays) return ''
  return days <= 1 ? 'It stops within a day.' : `It stops in ${counted(days, 'day').toLowerCase()}.`
}
