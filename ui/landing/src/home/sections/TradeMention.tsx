import { useState } from 'react'
import section from './section.module.css'
import styles from './TradeMention.module.css'

function ExampleApp() {
  const [hidden, setHidden] = useState(false)
  return (
    <div className={styles.app}>
      <p className={styles.appBar}><b>Tidy Ledger</b><span>Invoices</span></p>
      <ul>
        <li><span>Studio Nord</span><span>Paid</span><b>€480</b></li>
        <li><span>Harbour Café</span><span>Due Friday</span><b>€1,200</b></li>
      </ul>
      <div className={styles.slot}>
        {hidden ? (
          <button type="button" className={styles.restore} onClick={() => setHidden(false)}>Hidden. Show it again</button>
        ) : (
          <>
            <div className={styles.partner}>
              <small>Partner, advertising</small>
              <strong>Five clauses I put in every contract</strong>
              <p>An article on Freelance Contracts. <u>Read it</u></p>
            </div>
            <button type="button" className={styles.hide} aria-label="Hide the partner card" onClick={() => setHidden(true)}>×</button>
          </>
        )}
      </div>
    </div>
  )
}

export function TradeMention() {
  return (
    <section className={`${section.section} ${styles.band}`}>
      <div className={section.intro}>
        <h2 className={section.title}>No budget? Trade a mention.</h2>
        <p className={section.lead}>Show a writer’s work in a small spot in your app, and they mention your app in an article. Both are marked as advertising.</p>
      </div>
      <div className={styles.trade}>
        <div>
          <p className={styles.caption}>You give: two of their articles in your app</p>
          <ExampleApp />
        </div>
        <p className={styles.ratio}>2<span>for</span>1</p>
        <div>
          <p className={styles.caption}>You get: a mention in one of theirs</p>
          <article className={styles.article}>
            <p className={styles.source}>Freelance Contracts</p>
            <h3>Getting paid starts with the contract</h3>
            <p>Write the payment date into the contract, and name what happens if it passes. Then send the invoice the day the work is done, not the week after.</p>
            <div className={styles.mention}>
              <small>Partner mention, advertising</small>
              <p>I send mine with Tidy Ledger. It reminds late clients, so I don’t have to. <u>tidyledger.app</u></p>
            </div>
          </article>
        </div>
      </div>
      <p className={section.note}><b>Planned.</b> Spots inside apps don’t exist in Allagio yet. Example app and example blog.</p>
    </section>
  )
}
