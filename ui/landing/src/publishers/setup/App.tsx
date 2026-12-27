import type { ReactNode } from 'react'
import { signInHref, useSource } from '@/lib/source'
import { ButtonLink } from '@/overnight/ButtonLink'
import { LineBand } from '@/overnight/LineBand'
import page from '@/overnight/page.module.css'
import { PublicPage } from '@/overnight/PublicPage'
import { Questions } from '@/overnight/Questions'
import { routes } from '@/overnight/routes'
import { elsewhere, hero, improve, install, privacy, questions } from './copy'
import { PluginScreen } from './PluginScreen'
import styles from './App.module.css'

const stepAside: ReactNode[] = [
  null,
  <PluginScreen place="Settings" title="Find earning opportunities in your posts" action="Connect and find opportunities">
    <p>Published posts that will be sent: 24. Drafts and private posts stay here.</p>
    <p>Ready to connect. No API key to copy.</p>
  </PluginScreen>,
  <PluginScreen place="Distribution" title="Connect your publisher account." action="Connect publisher account">
    <p>Sign in once to review placements for this site and connect your agent.</p>
  </PluginScreen>,
  null,
]

export function App() {
  const source = useSource()

  return (
    <PublicPage ground="morning">
      <section className={styles.hero}>
        <div>
          <h1>{hero.title}</h1>
          <p>{hero.lead}</p>
          <ButtonLink href={routes.wordpressPlugin} track="wordpress_plugin" event="zip_download" primary>Download the plugin</ButtonLink>
          <small>{hero.needs}</small>
        </div>
        <PluginScreen place="Improve posts" title="2 paid links are not marked as sponsored" action="Change the live post" second="Ignore">
          <p>Search engines ask for this mark. Readers see no difference.</p>
          <b>Before</b>
          <code>{'<a href="https://tidyledger.app">'}</code>
          <b>After</b>
          <code>{'<a href="https://tidyledger.app"'}<mark>{' rel="sponsored"'}</mark>{'>'}</code>
        </PluginScreen>
      </section>
      <section className={styles.improve}>
        <h2 className={page.heading}>{improve.title}</h2>
        <div>
          <p>{improve.lead}</p>
          <ul>{improve.finds.map((find) => <li key={find}>{find}</li>)}</ul>
          <p>{improve.undo}</p>
        </div>
      </section>
      <section className={styles.steps}>
        <h2 className={page.heading}>{install.title}</h2>
        <ol>
          {install.steps.map(({ name, detail }, index) => (
            <li key={name}>
              <div>
                <h3>{name}</h3>
                <p>{detail}</p>
                {index === install.steps.length - 1 && <ButtonLink href={signInHref(routes.permissions, source)} track="wordpress_permissions" tone="ink">See the choices</ButtonLink>}
              </div>
              {stepAside[index]}
            </li>
          ))}
        </ol>
      </section>
      <section className={styles.privacy}>
        {privacy.map(({ title, when, items }) => (
          <div key={title}>
            <h2>{title}</h2>
            <p>{when}</p>
            <ul>{items.map((item) => <li key={item}>{item}</li>)}</ul>
          </div>
        ))}
      </section>
      <Questions {...questions} ground="dusk" />
      <LineBand {...elsewhere} />
    </PublicPage>
  )
}
