import { protocolRepo, protocolSite } from '@/lib/protocol'
import { useSource, withSource } from '@/lib/source'
import { ButtonLink } from '@/overnight/ButtonLink'
import page from '@/overnight/page.module.css'
import { PublicPage } from '@/overnight/PublicPage'
import { allagioDecides, builders, dealKinds, everywhere, hero, missing, protocolDecides } from './copy'
import { HostDiagram } from './HostDiagram'
import styles from './AboutPage.module.css'

export function AboutPage() {
  const source = useSource()
  return (
    <PublicPage ground="morning">
      <section className={styles.hero}>
        <h1 className={`${page.title} ${styles.title}`}>{hero.title}</h1>
        <p className={page.lead}>{hero.lead}</p>
        <div className={page.actions}>
          <ButtonLink href={`${protocolSite}/`} track="protocol_site" tone="ink">Open the protocol’s own site</ButtonLink>
          <ButtonLink href={protocolRepo} track="protocol_repo" tone="line">Read the text on GitHub</ButtonLink>
        </div>
      </section>
      <HostDiagram />
      <div className={styles.decisions}>
        <section className={styles.protocol}>
          <h2>{protocolDecides.title}</h2>
          <ul>{protocolDecides.items.map((item) => <li key={item}>{item}</li>)}</ul>
        </section>
        <section className={styles.allagio}>
          <h2>{allagioDecides.title}</h2>
          <ul>{allagioDecides.items.map((item) => <li key={item}>{item}</li>)}</ul>
        </section>
      </div>
      <section className={`${page.band} ${styles.kinds}`}>
        <div className={styles.intro}>
          <h2>{dealKinds.title}</h2>
          <p>{dealKinds.lead}</p>
        </div>
        <table>
          <thead><tr><th>One side</th><th>The other side</th><th>On Allagio today</th></tr></thead>
          <tbody>
            {dealKinds.rows.map(({ one, other, today, works }) => (
              <tr key={`${one} ${other}`}>
                <td><span className={styles.label}>One side</span>{one}</td>
                <td><span className={styles.label}>The other side</span>{other}</td>
                <td className={works ? styles.works : undefined}>{today}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
      <section className={`${styles.pair} ${styles.everywhere}`}>
        <h2>{everywhere.title}</h2>
        <ul>{everywhere.items.map((item) => <li key={item}>{item}</li>)}</ul>
      </section>
      <section className={`${styles.pair} ${styles.missing}`}>
        <div>
          <h2>{missing.title}</h2>
          <p>{missing.lead}</p>
        </div>
        <dl>{missing.items.map(({ name, detail }) => <div key={name}><dt>{name}</dt><dd>{detail}</dd></div>)}</dl>
      </section>
      <section className={`${styles.pair} ${styles.builders}`}>
        <h2>{builders.title}</h2>
        <ul>
          {builders.links.map(({ name, href, detail }) => (
            <li key={href}><a href={withSource(href, source)}>{name}</a><span>{detail}</span></li>
          ))}
        </ul>
      </section>
    </PublicPage>
  )
}
