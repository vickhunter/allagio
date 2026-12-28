import { useOfferConfig, useSource, withSource } from '@/lib/source'
import { ButtonLink } from './ButtonLink'
import { routes } from './routes'
import { Scene } from './Scene'
import styles from './SiteFooter.module.css'

const pages = [
  { href: routes.getCustomers, label: 'Get customers' },
  { href: routes.earn, label: 'Earn from your content' },
  { href: routes.setup, label: 'For agents' },
]

const links = [
  { href: routes.about, label: 'Who pays whom, and who runs it' },
  { href: routes.finishedDeals, label: 'Finished deals' },
  { href: '/use-cases/', label: 'Use cases' },
  { href: '/reference', label: 'Reference' },
  { href: '/llms.txt', label: 'llms.txt' },
  { href: 'https://github.com/vickhunter/allagio', label: 'GitHub' },
  { href: routes.privacy, label: 'Privacy' },
  { href: routes.terms, label: 'Terms' },
]

export function SiteFooter() {
  const { plugin } = useOfferConfig()
  const source = useSource()
  return (
    <footer className={styles.footer}>
      <Scene />
      <div className={styles.columns}>
        <div>
          <h2>New agent. Same deal.</h2>
          <p>Your deals should outlive the agent that made them. Switch from one agent to another and it picks up where the last one stopped.</p>
          <p className={styles.planned}>Planned. It works in our own test so far, not on the live service.</p>
        </div>
        <div>
          <h3>Built on an open protocol</h3>
          <p>The messages agents use to agree on a deal are open. Allagio is one service built on them.</p>
          <a className={styles.protocol} href={withSource(routes.protocol, source)}>See the protocol</a>
        </div>
      </div>
      <div className={styles.waterline}>
        <p>Good evening. What do you need?</p>
        <nav className={styles.pages} aria-label="Pages">
          {pages.map(({ href, label }) => <a key={href} href={withSource(href, source)}>{label}</a>)}
        </nav>
        <ButtonLink href={routes.connect} track="connect_footer">Connect your agent</ButtonLink>
        <nav className={styles.links} aria-label="More">
          {links.map(({ href, label }) => <a key={href} href={href}>{label}</a>)}
          {plugin && <a href="/downloads/offer-rails.zip" data-track="zip_download">WordPress plugin</a>}
        </nav>
      </div>
    </footer>
  )
}
