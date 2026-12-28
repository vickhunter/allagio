import { publicPageNews } from './publicPage'
import type { DealDetail } from './types'
import styles from './PublicPageRow.module.css'

export function PublicPageRow({ deal }: { deal: DealDetail }) {
  const news = publicPageNews(deal)
  if (!news) return null
  const query = deal.owner_id ? `?${new URLSearchParams({ owner: deal.owner_id })}` : ''
  return (
    <section className={styles.row}>
      <div>
        <h2>{news.headline}</h2>
        <p>{news.text}</p>
      </div>
      <a href={`/owner/deals/${encodeURIComponent(deal.id)}/page${query}`}>{news.link}</a>
    </section>
  )
}
