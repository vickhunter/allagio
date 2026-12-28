import { useEffect, useState } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import page from '@/overnight/page.module.css'
import { PublicPage } from '@/overnight/PublicPage'
import { routes } from '@/overnight/routes'
import { conditions, list } from '@/finished/copy.mjs'
import { fetchFinishedDeals, fullDay, namesOf, type PublishedDeal } from './deals'
import styles from './FinishedDeals.module.css'

function Row({ deal }: { deal: PublishedDeal }) {
  return (
    <li>
      <a href={`${routes.finishedDeals}${deal.slug}`}>{namesOf(deal)}</a>
      <span>{deal.title}</span>
      <b>{deal.price}</b>
      <time dateTime={deal.finished_at}>{fullDay(deal.finished_at)}</time>
    </li>
  )
}

export function FinishedDeals() {
  const [deals, setDeals] = useState<PublishedDeal[]>()
  const [failed, setFailed] = useState(false)

  useEffect(() => { fetchFinishedDeals().then(setDeals, () => setFailed(true)) }, [])

  if (!deals && !failed) return <PublicPage><p role="status" className={styles.waiting}>One moment.</p></PublicPage>

  const isEmpty = deals?.length === 0
  return (
    <PublicPage>
      <section className={styles.top}>
        <h1>{failed ? list.unread : isEmpty ? list.empty : list.title}</h1>
        <p>{failed ? list.unreadDetail : isEmpty ? list.emptyDetail : list.detail}</p>
        {isEmpty && (
          <div className={page.actions}>
            <ButtonLink href={routes.marketplace} track="marketplace_finished_deals" tone="ink" primary>See who’s looking</ButtonLink>
            <ButtonLink href={routes.connect} track="connect_finished_deals" tone="line">Connect your agent</ButtonLink>
          </div>
        )}
      </section>
      {deals && deals.length > 0 && <ul className={styles.list}>{deals.map((deal) => <Row key={deal.slug} deal={deal} />)}</ul>}
      <section className={styles.conditions}>
        <h2>What has to be true</h2>
        <div>
          {conditions.map(({ title, detail }) => (
            <div key={title}>
              <h3>{title}</h3>
              <p>{detail}</p>
            </div>
          ))}
        </div>
      </section>
    </PublicPage>
  )
}
