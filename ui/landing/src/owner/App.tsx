import { AnswerPage } from './AnswerPage'
import { AskPage } from './AskPage'
import { DayPage } from './DayPage'
import { DealPage } from './DealPage'
import { ListingPage } from './ListingPage'
import { MatchesPage } from './MatchesPage'
import { PermissionsPage } from './PermissionsPage'
import { RequestsPage } from './RequestsPage'
import { ShowDealPage } from './ShowDealPage'
import { SpacesPage } from './SpacesPage'

export function App() {
  const [, , page, id, part] = location.pathname.split('/')
  const query = new URLSearchParams(location.search)
  const ask = query.get('ask')
  const ownerId = query.get('owner') ?? undefined
  if (page === 'permissions') return <PermissionsPage />
  if (page === 'listing') return <ListingPage />
  if (page === 'matches') return <MatchesPage />
  if (page === 'requests') return <RequestsPage />
  if (page === 'answer') return <AnswerPage id={decodeURIComponent(id ?? '')} />
  if (page === 'spaces') return <SpacesPage id={id && decodeURIComponent(id)} ownerId={ownerId} />
  if (id && part === 'page') return <ShowDealPage id={decodeURIComponent(id)} ownerId={ownerId} />
  if (id) return <DealPage id={decodeURIComponent(id)} ownerId={ownerId} disputing={query.get('dispute') ?? undefined} lookAt={query.get('look') ?? undefined} />
  if (ask) return <AskPage id={ask} ownerId={ownerId} />
  return <DayPage />
}
