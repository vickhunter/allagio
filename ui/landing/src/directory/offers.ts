import { placeName, price } from '@/owner/wording'
import type { DirectoryOffer } from './types'

const words = ['No', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine', 'Ten']

export function openOffersTitle(count: number) {
  return `${words[count] ?? count} open ${count === 1 ? 'offer' : 'offers'}`
}

export function offerLabel({ link, place }: DirectoryOffer) {
  if (link) return 'Referral program'
  if (!place) return 'Offer'
  const name = placeName(place)
  return place === 'app.slot' ? name[0].toUpperCase() + name.slice(1) : `In ${name}`
}

export const offerPrice = ({ pay }: DirectoryOffer) => (pay ? pay.map(price).filter(Boolean).join(' plus ') || 'Price to agree' : 'A trade, no money')
