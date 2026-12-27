import { DirectorySection } from '@/directory/Directory'
import { ButtonLink } from '@/overnight/ButtonLink'
import { LineBand } from '@/overnight/LineBand'
import page from '@/overnight/page.module.css'
import { PublicPage } from '@/overnight/PublicPage'
import { Questions } from '@/overnight/Questions'
import { routes } from '@/overnight/routes'
import { StepLine } from '@/overnight/StepLine'
import { checks, hero, invitation, payment, questions, shopify } from './copy'
import { DealWays } from './DealWays'
import { OfferSketch } from './OfferSketch'
import styles from './App.module.css'

export function App() {
  return (
    <PublicPage ground="sun">
      <section className={styles.hero}>
        <div className={styles.pitch}>
          <h1 className={page.title}>{hero.title}</h1>
          <p className={page.lead}>{hero.lead}</p>
          <div className={page.actions}>
            <ButtonLink href={routes.connect} track="connect_makers" tone="ink" primary>Connect your agent</ButtonLink>
            <ButtonLink href={routes.marketplace} track="marketplace_makers" tone="line">Browse the marketplace</ButtonLink>
          </div>
        </div>
        <OfferSketch />
      </section>
      <DealWays />
      <StepLine {...payment} />
      <section className={`${page.band} ${styles.checks}`}>
        <div>
          <h2 className={page.heading}>{checks.title}</h2>
          {checks.paragraphs.map((text) => <p key={text}>{text}</p>)}
        </div>
        <div className={styles.report}>
          <p className={styles.product}><b>Tidy Ledger</b><span>Example check</span></p>
          <ul>
            {checks.results.map(({ name, detail, passed }) => (
              <li key={name} className={passed ? styles.passed : styles.failed}><b>{name}</b><span>{detail}</span></li>
            ))}
          </ul>
        </div>
      </section>
      <section className={styles.shopify}>
        <h2>{shopify.title}</h2>
        <p>{shopify.detail}</p>
        <p className={styles.untried}>{shopify.today}</p>
      </section>
      <DirectorySection kind="maker" />
      <Questions {...questions} />
      <LineBand {...invitation} />
    </PublicPage>
  )
}
