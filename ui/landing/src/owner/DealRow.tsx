import type { Deal } from './types'
import { dealNews, price } from './wording'
import styles from './DealRow.module.css'

const shortDate = (value: string) => new Date(value).toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })

export function DealRow({ deal, asked = false, dated = false }: { deal: Deal; asked?: boolean; dated?: boolean }) {
  return (
    <a className={styles.row} href={`/owner/deals/${deal.id}`}>
      <b>{deal.title || 'Untitled deal'}</b>
      <span>{deal.pay && price(deal.pay)}</span>
      <small>{dealNews(deal, asked)}{dated && `, ${shortDate(deal.updated_at)}`}</small>
    </a>
  )
}
