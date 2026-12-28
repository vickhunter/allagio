import { useEffect, useState } from 'react'
import { httpsUrl } from '@/directory/client.mjs'
import missingStyles from '@/directory/MissingProfile.module.css'
import { ButtonLink } from '@/overnight/ButtonLink'
import { LineBand } from '@/overnight/LineBand'
import page from '@/overnight/page.module.css'
import { PublicPage } from '@/overnight/PublicPage'
import { routes } from '@/overnight/routes'
import { consent, missing } from '@/finished/copy.mjs'
import { DealsError, fetchFinishedDeal, fullDay, hostOf, namesOf, type DealSide, type PublishedDeal } from './deals'
import styles from './FinishedDeal.module.css'

function Side({ side }: { side: DealSide }) {
  const site = httpsUrl(side.website)
  return (
    <article>
      <h3>{side.name}</h3>
      {site && <a href={site} rel="nofollow noopener">{hostOf(site)}</a>}
      {side.gave.map((gave) => <p key={gave}>{gave}</p>)}
      {side.comment && <blockquote>“{side.comment}”</blockquote>}
    </article>
  )
}

function Dated({ at }: { at?: string }) {
  return at ? <time dateTime={at}>{fullDay(at)}</time> : <span />
}

function Deal({ deal }: { deal: PublishedDeal }) {
  return (
    <PublicPage>
      <article>
        <section className={styles.top}>
          <div>
            <a className={styles.back} href={routes.finishedDeals}>All finished deals</a>
            <h1>{namesOf(deal)}</h1>
            <p>{deal.title}</p>
          </div>
          <dl>
            <div><dt>Finished</dt><dd>{fullDay(deal.finished_at)}</dd></div>
            <div><dt>Kind of deal</dt><dd>{deal.kind}</dd></div>
            <div><dt>Price</dt><dd>{deal.price}</dd></div>
          </dl>
        </section>
        <section className={styles.sides}>
          <h2>Who gave what</h2>
          <div>{deal.sides.map((side, index) => <Side key={index} side={side} />)}</div>
        </section>
        <section className={styles.proof}>
          <h2>How we know</h2>
          <ol>
            {deal.proof.map(({ at, text, url }, index) => {
              const link = httpsUrl(url)
              return (
                <li key={index}>
                  <Dated at={at} />
                  <span>{text}{link && <> <a href={link} rel="nofollow noopener">Open the page</a></>}</span>
                </li>
              )
            })}
            {deal.last_looks?.map(({ obligation, at, there, text }) => (
              <li key={obligation}>
                <Dated at={at} />
                <span className={there ? undefined : styles.gone}>{text}</span>
              </li>
            ))}
          </ol>
        </section>
        <section className={styles.consent}>
          <h2>{consent.title}</h2>
          <p>{consent.detail}</p>
        </section>
        <LineBand
          title="Make a deal like this one"
          line="Read allagio.dev/llms.txt and find me a deal like this one."
          note="Paste it into the agent you already use. It asks you before it agrees to anything, unless you decide otherwise."
        />
      </article>
    </PublicPage>
  )
}

function NoDealHere() {
  return (
    <PublicPage footer={false}>
      <div data-not-found className={missingStyles.berth}>
        <section className={missingStyles.sign}>
          <h1>{missing.title}</h1>
          <p>{missing.detail}</p>
          <div className={page.actions}>
            <ButtonLink href={routes.finishedDeals} track="finished_deals_missing" tone="ink" primary>See finished deals</ButtonLink>
          </div>
        </section>
      </div>
    </PublicPage>
  )
}

export function FinishedDealPage() {
  const [slug] = useState(() => decodeURIComponent(location.pathname.split('/')[2] ?? ''))
  const [deal, setDeal] = useState<PublishedDeal | null>()
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    let gone = false
    fetchFinishedDeal(slug).then((found) => {
      if (gone) return
      document.title = `${namesOf(found)}: a finished deal on Allagio`
      setDeal(found)
    }, (error) => {
      if (gone) return
      if (error instanceof DealsError && error.status === 404) setDeal(null)
      else setFailed(true)
    })
    return () => { gone = true }
  }, [slug])

  if (failed) return <PublicPage><p role="alert" className={styles.waiting}>This page could not load. Try again in a moment.</p></PublicPage>
  if (deal === undefined) return <PublicPage><p role="status" className={styles.waiting}>One moment.</p></PublicPage>
  return deal ? <Deal deal={deal} /> : <NoDealHere />
}
