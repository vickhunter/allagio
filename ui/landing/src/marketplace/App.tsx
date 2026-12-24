import { PublicPage } from '@/overnight/PublicPage'
import { offerIdFromPath } from '@/marketplace/trust.mjs'
import { OfferList } from './OfferList'
import { OfferPage } from './OfferPage'

export function App() {
  const id = offerIdFromPath(window.location.pathname)
  return <PublicPage>{id ? <OfferPage id={id} /> : <OfferList />}</PublicPage>
}
