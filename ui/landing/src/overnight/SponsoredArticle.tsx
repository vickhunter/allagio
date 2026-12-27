import kitchen from './assets/freelancer-kitchen.webp'
import styles from './SponsoredArticle.module.css'

export function SponsoredArticle({ outlined = false, heading: Heading = 'h3' }: { outlined?: boolean; heading?: 'h2' | 'h3' }) {
  return (
    <article className={styles.article}>
      <p className={styles.masthead}><b>Working for yourself</b><span>A blog by one freelancer</span></p>
      <Heading className={styles.title}>What I stopped doing by hand this year</Heading>
      <img src={kitchen} width="916" height="492" loading="lazy" alt="A person typing on a laptop at a kitchen table" />
      <p>January is when I look at where my hours went. Last year, a whole day each month went into chasing people who owed me money.</p>
      <div className={outlined ? `${styles.mention} ${styles.outlined}` : styles.mention}>
        <small>Sponsored</small>
        <p>Invoicing eats a freelancer’s Friday. Tidy Ledger sends the invoice, chases it and tells you when it’s paid. It’s free for your first three clients. <u>tidyledger.app</u></p>
      </div>
    </article>
  )
}
