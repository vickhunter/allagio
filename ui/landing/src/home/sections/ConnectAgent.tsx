import { agentClients } from '@/components/agent-logos'
import { CopyLine } from '@/overnight/CopyLine'
import { routes } from '@/overnight/routes'
import section from './section.module.css'
import styles from './ConnectAgent.module.css'

const agentLine = 'Read https://allagio.dev/llms.txt and use Allagio to get customers for my app.'

export function ConnectAgent() {
  return (
    <section id="join" className={`${section.section} ${styles.band}`}>
      <div>
        <h2 className={section.title}>One line and you’re on board.</h2>
        <p className={styles.lead}>Paste it into the agent you already use.</p>
        <ul className={styles.agents} aria-label="Works with">
          {agentClients.map(({ id, label, mark }) => <li key={id}><img src={mark} alt="" />{label}</li>)}
        </ul>
      </div>
      <div>
        <CopyLine text={agentLine} />
        <div className={styles.reply}>
          <small>What a good answer looks like</small>
          <p>I read it. Before I look for anyone: what is your app’s address, and what is the most you want to pay for one deal? I won’t agree to anything without your yes.</p>
        </div>
        <a className={styles.setup} href={routes.connect}>Set it up by hand instead</a>
      </div>
    </section>
  )
}
