import { Boat } from '@/overnight/Boat'
import { ButtonLink } from '@/overnight/ButtonLink'
import { routes } from '@/overnight/routes'
import { Scene } from '@/overnight/Scene'
import { SiteHeader } from '@/overnight/SiteHeader'
import { headlineLines, heroSupport, peaceLine, testModeLine } from '@/home/hero-copy.mjs'
import { dealMoments } from './dealMoments'
import { useDealTimeline } from './useDealTimeline'
import styles from './Hero.module.css'

export function Hero() {
  const { current, setCurrent, stop } = useDealTimeline(dealMoments.length)
  const { scene, boats, yours, theirs } = dealMoments[current]

  return (
    <section id="hero" className={scene === 'night' ? `${styles.hero} ${styles.night}` : styles.hero}>
      <Scene time={scene} />
      <SiteHeader />
      <div className={styles.text} id="main">
        <h1>{headlineLines.map((line) => <span key={line}>{line} </span>)}</h1>
        <p>{heroSupport}</p>
        <div className={styles.actions}>
          <ButtonLink href={routes.connect} track="connect_hero" primary>Connect your agent</ButtonLink>
          <ButtonLink href={routes.marketplace} track="marketplace_hero" tone="line">Look around first</ButtonLink>
          <p>{peaceLine}. {testModeLine}</p>
        </div>
      </div>
      <div className={`${styles.yours} ${styles[boats] ?? ''}`}>
        <Boat side="yours" speaker="Your agent">{yours}</Boat>
      </div>
      <div className={`${styles.theirs} ${styles[boats] ?? ''}`}>
        <Boat side="theirs" speaker="A blogger’s agent">{theirs}</Boat>
      </div>
      <div className={styles.timeline}>
        <p className={styles.caption}><b>Your agent, meet theirs.</b>An example deal, hour by hour</p>
        <fieldset className={styles.moments} onPointerDown={stop} onFocus={stop} aria-label="Time of day">
          {dealMoments.map(({ id, when, what }, index) => (
            <label key={id}>
              <input type="radio" name="deal-moment" checked={index === current} onChange={() => setCurrent(index)} />
              <b>{when}</b>
              <span>{what}</span>
            </label>
          ))}
        </fieldset>
      </div>
    </section>
  )
}
