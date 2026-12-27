import { agentClients } from '@/components/agent-logos'
import { signInHref, useSource } from '@/lib/source'
import { ButtonLink } from '@/overnight/ButtonLink'
import { CopyLine } from '@/overnight/CopyLine'
import { NoAgent } from '@/overnight/NoAgent'
import { routes } from '@/overnight/routes'
import { Scene } from '@/overnight/Scene'
import { agentLine, type Plan } from '@/start/plan.mjs'
import styles from './ConnectStep.module.css'

export function ConnectStep({ plan }: { plan: Plan }) {
  const source = useSource()
  return (
    <div className={styles.step}>
      <Scene time="night" />
      <div className={styles.content}>
        <h1>Paste this. Then go to bed.</h1>
        <ul className={styles.agents} aria-label="Works with">
          {agentClients.map(({ id, label, mark }) => <li key={id}><img src={mark} alt="" />{label}</li>)}
        </ul>
        <CopyLine text={agentLine(plan)} />
        <p className={styles.hint}>Open a new chat with your agent and paste it. It has to be able to read web pages. {plan.goal === 'trade' ? 'Trades need an agent that joins with this line.' : <a href={routes.setup}>Set it up by hand instead</a>}</p>
        {plan.goal === 'earn' && <NoAgent href={routes.listSpace}>List your blog or newsletter yourself</NoAgent>}
        <div className={styles.reply}>
          <p>
            <b>Your agent will ask you to claim it.</b>
            It gives you a link. Open it and sign in, then choose what your agent may do alone.{plan.goal !== 'trade' && plan.finalYes === 'agent' && ' Until you allow it there, Allagio still asks you before a deal starts.'}{plan.goal === 'trade' && ' Your first trade always asks you.'}
          </p>
          <ButtonLink href={signInHref(routes.dashboard, source)} track="start_dashboard" primary>Open my dashboard</ButtonLink>
        </div>
      </div>
    </div>
  )
}
