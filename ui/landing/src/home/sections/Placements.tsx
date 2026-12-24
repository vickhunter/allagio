import kitchen from '@/overnight/assets/freelancer-kitchen.webp'
import desk from '@/overnight/assets/round-desk.webp'
import section from './section.module.css'
import styles from './Placements.module.css'

function InstagramGlyph() {
  return (
    <svg width="34" height="34" viewBox="0 0 34 34" fill="none" stroke="currentColor" strokeWidth="3" role="img" aria-label="Instagram">
      <rect x="1.5" y="1.5" width="31" height="31" rx="9" />
      <circle cx="17" cy="17" r="7" />
      <circle cx="26" cy="8" r="2" fill="currentColor" stroke="none" />
    </svg>
  )
}

export function Placements() {
  return (
    <section id="how" className={`${section.section} ${styles.band}`}>
      <div className={section.intro}>
        <h2 className={section.title}>This is what a deal turns into.</h2>
        <p className={section.lead}>A mention in a blog article, an Instagram post or a newsletter. Always marked as paid, and always in the creator’s own words or approved by them.</p>
      </div>
      <div className={styles.pieces}>
        <article className={styles.article}>
          <p className={styles.masthead}><b>Working for yourself</b><span>A blog by one freelancer</span></p>
          <h3>What I stopped doing by hand this year</h3>
          <img src={kitchen} width="916" height="492" loading="lazy" alt="A person typing on a laptop at a kitchen table" />
          <p>January is when I look at where my hours went. Last year, a whole day each month went into chasing people who owed me money.</p>
          <div className={styles.mention}>
            <small>Sponsored</small>
            <p>Invoicing eats a freelancer’s Friday. Tidy Ledger sends the invoice, chases it and tells you when it’s paid. It’s free for your first three clients. <u>tidyledger.app</u></p>
          </div>
        </article>
        <article className={styles.post}>
          <div className={styles.postHeader}>
            <InstagramGlyph />
            <p><b>A freelance designer</b><mark>Paid partnership with Tidy Ledger</mark></p>
          </div>
          <img src={desk} width="622" height="622" loading="lazy" alt="A round table by a window with a laptop, books and a camera" />
          <p>Quiet desk, no unpaid invoices. This does the chasing for me now. Link in my bio.</p>
        </article>
        <article className={styles.newsletter}>
          <p className={styles.masthead}><b>The Self-Employed Letter</b><span>Issue 41</span></p>
          <h3>How much should you save for tax?</h3>
          <p>Good morning. More than you think, and sooner than you’d like. Here is the simple rule I use.</p>
          <div className={styles.mention}>
            <small>Sponsor of this issue</small>
            <p>Still writing invoices on Sunday night? Tidy Ledger sends them, reminds the client and tells you when the money is in. Free for your first three clients. <u>tidyledger.app</u></p>
          </div>
          <p>First, open a second bank account. Every time you’re paid, move a quarter of it there the same day.</p>
        </article>
      </div>
      <p className={section.note}>Example app and example creators.</p>
    </section>
  )
}
