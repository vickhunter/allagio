import { useState } from 'react'
import styles from './TradePair.module.css'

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

export function TradePair() {
  return (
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
          <p className={styles.title}>Getting paid starts with the contract</p>
          <p>Write the payment date into the contract, and name what happens if it passes. Then send the invoice the day the work is done, not the week after.</p>
          <div className={styles.mention}>
            <small>Partner mention, advertising</small>
            <p>I send mine with Tidy Ledger. It reminds late clients, so I don’t have to. <u>tidyledger.app</u></p>
          </div>
        </article>
      </div>
    </div>
  )
}
