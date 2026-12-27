import { PublicPage } from '@/overnight/PublicPage'
import { offerIdFromPath } from '@/marketplace/trust.mjs'
import { OfferList } from './OfferList'
import { OfferPage } from './OfferPage'
import { RequestPage } from './RequestPage'
import { isRequestId } from './requests'

export function App() {
  const id = offerIdFromPath(window.location.pathname)
  if (isRequestId(id)) return <PublicPage><RequestPage id={id} /></PublicPage>
  return <PublicPage>{id ? <OfferPage id={id} /> : <OfferList />}</PublicPage>
}
