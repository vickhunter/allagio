import type { Deal } from './types'
import { dealNews, price } from './wording'
import styles from './DealRow.module.css'

const shortDate = (value: string) => new Date(value).toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })

export function DealRow({ deal, dated = false }: { deal: Deal; dated?: boolean }) {
  return (
    <a className={styles.row} href={`/owner/deals/${deal.id}`}>
      <b>{deal.title || 'Untitled deal'}</b>
      <span>{deal.pay && price(deal.pay)}</span>
      <small>{dealNews(deal)}{dated && `, ${shortDate(deal.updated_at)}`}</small>
    </a>
  )
}
