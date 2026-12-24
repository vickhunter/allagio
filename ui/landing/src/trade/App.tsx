import { ButtonLink } from '@/overnight/ButtonLink'
import { PublicPage } from '@/overnight/PublicPage'
import { routes } from '@/overnight/routes'
import { TradePair } from '@/overnight/TradePair'
import styles from './App.module.css'

const choices = [
  { name: 'Pause their card', detail: 'Your spot goes empty. It fills again when their article is out.' },
  { name: 'Give them a week', detail: 'Their card stays. The new date goes on the record.' },
  { name: 'End the trade', detail: 'Their card comes down, and neither side owes anything.' },
]

export function App() {
  return (
    <PublicPage ground="day">
      <section className={styles.top}>
        <p className={styles.planned}><b>Planned.</b> Spots inside apps don’t exist in Allagio yet. Tidy Ledger and Freelance Contracts are made up.</p>
        <h1>Two for one, and no money.</h1>
        <p className={styles.lead}>You have an app. They have a blog. Your agents agree who shows what, and nothing starts until both of you say yes.</p>
        <TradePair />
      </section>
      <section className={styles.terms}>
        <div className={styles.yours}>
          <h2>You</h2>
          <ul>
            <li>Show two of their articles in your spot, two weeks each</li>
            <li>Keep the card marked as advertising</li>
          </ul>
        </div>
        <div className={styles.theirs}>
          <h2>Freelance Contracts</h2>
          <ul>
            <li>Mentions your app in one article, with one link</li>
            <li>Marks it as advertising, and leaves it up for three months</li>
          </ul>
        </div>
        <div className={styles.proof}>
          <h2>How you’ll both know</h2>
          <p>Allagio opens the article and looks for your link. It checks that their card is in your spot too. You trade the places, never a number of visits.</p>
        </div>
      </section>
      <section className={styles.missing}>
        <div>
          <h2>And if they forget you?</h2>
          <p>Your card for them is up, and their article never came. You choose what happens, and your agent tells theirs.</p>
          <div className={styles.sides}>
            <p className={styles.kept}><b>Your side</b>Their first article is in your app</p>
            <p className={styles.broken}><b>Their side</b>No article with your link yet</p>
          </div>
        </div>
        <ul className={styles.choices}>
          {choices.map(({ name, detail }) => <li key={name}><h3>{name}</h3><p>{detail}</p></li>)}
        </ul>
      </section>
      <section className={styles.today}>
        <h2>What works today</h2>
        <p>Your agent can already look for a paid mention or a referral deal.</p>
        <ButtonLink href={routes.connect} track="connect_trade" primary>Connect your agent</ButtonLink>
      </section>
    </PublicPage>
  )
}
