import { DirectorySection } from '@/directory/Directory'
import { ButtonLink } from '@/overnight/ButtonLink'
import { LineBand } from '@/overnight/LineBand'
import { NoAgent } from '@/overnight/NoAgent'
import page from '@/overnight/page.module.css'
import { PublicPage } from '@/overnight/PublicPage'
import { Questions } from '@/overnight/Questions'
import { routes } from '@/overnight/routes'
import { SponsoredArticle } from '@/overnight/SponsoredArticle'
import { StepLine } from '@/overnight/StepLine'
import { control, elsewhere, hero, invitation, payment, questions, wordpress } from './copy'
import { PostMatches } from './PostMatches'
import styles from './App.module.css'

export function App() {
  return (
    <PublicPage ground="gold">
      <section className={styles.hero}>
        <div>
          <h1 className={page.title}>{hero.title}</h1>
          <p className={page.lead}>{hero.lead}</p>
          <div className={page.actions}>
            <ButtonLink href={routes.startEarning} track="connect_publishers" tone="ink" primary>Connect your agent</ButtonLink>
            <ButtonLink href={routes.marketplace} track="marketplace_publishers" tone="line">See who wants a mention</ButtonLink>
          </div>
        </div>
        <div>
          <SponsoredArticle outlined heading="h2" />
          <p className={styles.caption}>An example article. The yellow part is what the deal added.</p>
        </div>
      </section>
      <PostMatches />
      <section className={`${page.band} ${styles.control}`}>
        <h2 className={page.heading}>{control.title}</h2>
        <dl>
          {control.items.map(({ name, detail }) => <div key={name}><dt>{name}</dt><dd>{detail}</dd></div>)}
        </dl>
      </section>
      <StepLine {...payment} />
      <section id="setup" className={styles.places}>
        <div className={styles.wordpress}>
          <h2>{wordpress.title}</h2>
          <p>{wordpress.lead}</p>
          <ul>{wordpress.points.map((point) => <li key={point}>{point}</li>)}</ul>
          <ButtonLink href={routes.wordpressSetup} track="wordpress_setup">Set up WordPress</ButtonLink>
        </div>
        <div className={styles.elsewhere}>
          <h2>{elsewhere.title}</h2>
          <p>{elsewhere.lead}</p>
          <ul>{elsewhere.points.map((point) => <li key={point}>{point}</li>)}</ul>
          <ButtonLink href={routes.startEarning} track="connect_elsewhere" tone="ink">Connect your agent</ButtonLink>
          <NoAgent href={routes.listSpace}>List your blog or newsletter yourself</NoAgent>
        </div>
      </section>
      <DirectorySection kind="publisher" />
      <Questions {...questions} />
      <LineBand {...invitation} />
    </PublicPage>
  )
}
