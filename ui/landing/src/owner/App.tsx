import { AskPage } from './AskPage'
import { DayPage } from './DayPage'
import { DealPage } from './DealPage'
import { ListingPage } from './ListingPage'
import { PermissionsPage } from './PermissionsPage'
import { RequestsPage } from './RequestsPage'

export function App() {
  const [, , page, id] = location.pathname.split('/')
  const query = new URLSearchParams(location.search)
  const ask = query.get('ask')
  const ownerId = query.get('owner') ?? undefined
  if (page === 'permissions') return <PermissionsPage />
  if (page === 'listing') return <ListingPage />
  if (page === 'requests') return <RequestsPage />
  if (id) return <DealPage id={decodeURIComponent(id)} ownerId={ownerId} disputing={query.get('dispute') ?? undefined} lookAt={query.get('look') ?? undefined} />
  if (ask) return <AskPage id={ask} ownerId={ownerId} />
  return <DayPage />
}
