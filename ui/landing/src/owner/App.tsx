import { AskPage } from './AskPage'
import { DayPage } from './DayPage'
import { DealPage } from './DealPage'
import { PermissionsPage } from './PermissionsPage'

export function App() {
  const [, , page, id] = location.pathname.split('/')
  const ask = new URLSearchParams(location.search).get('ask')
  if (page === 'permissions') return <PermissionsPage />
  if (id) return <DealPage id={decodeURIComponent(id)} />
  if (ask) return <AskPage id={ask} />
  return <DayPage />
}
