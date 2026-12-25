import { AskPage } from './AskPage'
import { DayPage } from './DayPage'
import { DealPage } from './DealPage'
import { PermissionsPage } from './PermissionsPage'

export function App() {
  const [, , page, id] = location.pathname.split('/')
  const query = new URLSearchParams(location.search)
  const ask = query.get('ask')
  const ownerId = query.get('owner') ?? undefined
  if (page === 'permissions') return <PermissionsPage />
  if (id) return <DealPage id={decodeURIComponent(id)} ownerId={ownerId} />
  if (ask) return <AskPage id={ask} ownerId={ownerId} />
  return <DayPage />
}
