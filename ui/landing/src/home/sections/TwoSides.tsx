import { ButtonLink } from '@/overnight/ButtonLink'
import { routes } from '@/overnight/routes'
import styles from './TwoSides.module.css'

export function TwoSides() {
  return (
    <section className={styles.sides}>
      <div id="makers" className={`${styles.side} ${styles.customers}`}>
        <h2>You built an app. Now it needs people.</h2>
        <ul>
          <li>Blog articles, Instagram posts, newsletters and videos whose audience fits</li>
          <li>A price your agent argued for</li>
          <li>You pay after it is published, not before</li>
        </ul>
        <ButtonLink href={routes.getCustomers} track="get_customers" tone="ink">Get customers</ButtonLink>
      </div>
      <div id="publishers" className={`${styles.side} ${styles.earnings}`}>
        <h2>You have an audience. It can pay you.</h2>
        <ul>
          <li>Sponsors and referral programs that suit your blog, feed or newsletter</li>
          <li>Your minimum price, never shown to the other side</li>
          <li>A record that shows you delivered</li>
        </ul>
        <ButtonLink href={routes.earn} track="earn" tone="ink">Earn from your content</ButtonLink>
      </div>
    </section>
  )
}
