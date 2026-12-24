import { useState } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { routes } from '@/overnight/routes'
import section from './section.module.css'
import styles from './AskBeforeBed.module.css'

const requests = [
  {
    ask: 'Find creators to promote my app. My limit is €300.',
    before: 'A blog for freelancers can put your app in its article of 8 January for ',
    price: '€260',
    after: '.',
    next: routes.getCustomers,
  },
  {
    ask: 'Sell the sponsor spot in my blog or newsletter.',
    before: 'An invoicing app will pay ',
    price: '€230',
    after: ' for your next issue. Your minimum was €200.',
    next: routes.earn,
  },
  {
    ask: 'Find a referral program that fits what I write about.',
    before: 'A time tracker pays ',
    price: '30%',
    after: ' for each customer you send. It fits your last six posts.',
    next: routes.earn,
  },
  {
    ask: 'Find partners who will earn commission on my product.',
    before: 'Two bloggers and a designer on Instagram want to recommend it for ',
    price: '25%',
    after: ' of each sale.',
    next: routes.getCustomers,
  },
]

export function AskBeforeBed() {
  const [selected, setSelected] = useState(0)
  const { before, price, after, next } = requests[selected]

  return (
    <section className={`${section.section} ${styles.band}`}>
      <h2 className={section.title}>Ask before bed.</h2>
      <div className={styles.columns}>
        <fieldset className={styles.requests} aria-label="What you ask">
          {requests.map(({ ask }, index) => (
            <label key={ask}>
              <input type="radio" name="request" checked={index === selected} onChange={() => setSelected(index)} />
              {ask}
            </label>
          ))}
        </fieldset>
        <div className={styles.answer} aria-live="polite">
          <p className={styles.when}>Waiting for you at breakfast</p>
          <p className={styles.result}>{before}<b>{price}</b>{after}</p>
          <div className={styles.next}>
            <ButtonLink href={next} track="ask_before_bed">See how you say yes</ButtonLink>
            <small>Example answers. If nobody fits, your agent tells you that.</small>
          </div>
        </div>
      </div>
    </section>
  )
}
