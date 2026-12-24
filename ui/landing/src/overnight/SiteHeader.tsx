import { ButtonLink } from './ButtonLink'
import { Logo } from './Logo'
import { routes } from './routes'
import styles from './SiteHeader.module.css'

const destinations = [
  { href: routes.marketplace, label: 'Marketplace' },
  { href: routes.liveDeals, label: 'Live deals' },
  { href: routes.protocol, label: 'Protocol' },
  { href: routes.dashboard, label: 'Dashboard' },
]

export function SiteHeader() {
  return (
    <header className={styles.header}>
      <Logo />
      <nav className={styles.nav} aria-label="Main">
        {destinations.map(({ href, label }) => (
          <a key={href} href={href} data-track="nav_click" data-track-to={label}>
            {label}
          </a>
        ))}
      </nav>
      <ButtonLink href={routes.connect} track="connect_header" tone="white" small>
        Connect your agent
      </ButtonLink>
    </header>
  )
}
