import { TradePair } from '@/overnight/TradePair'
import { routes } from '@/overnight/routes'
import section from './section.module.css'
import styles from './TradeMention.module.css'

export function TradeMention() {
  return (
    <section className={`${section.section} ${styles.band}`}>
      <div className={section.intro}>
        <h2 className={section.title}>No budget? Trade a mention.</h2>
        <p className={section.lead}>Show a writer’s work in a small spot in your app, and they mention your app in an article. Both are marked as advertising.</p>
      </div>
      <div className={styles.pair}><TradePair /></div>
      <p className={section.note}>Example app and example blog. <a href={routes.trade}>See how a trade goes</a></p>
    </section>
  )
}
