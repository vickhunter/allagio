import { useState } from 'react'
import { PermissionSteps } from '@/overnight/PermissionSteps'
import { overnightOutcome, startingPermissions } from '@/overnight/permissions'
import section from './section.module.css'
import styles from './YouDecide.module.css'

export function YouDecide() {
  const [permissions, setPermissions] = useState(startingPermissions)
  const outcome = overnightOutcome(permissions)

  return (
    <section id="approval-rules" className={`${section.section} ${styles.band}`}>
      <div className={`${section.intro} ${styles.intro}`}>
        <h2 className={section.title}>You decide what happens while you sleep.</h2>
        <p className={section.lead}>Set it for each agent and change it any time. “Ask me” always means you, never the agent.</p>
      </div>
      <div className={styles.columns}>
        <PermissionSteps value={permissions} onChange={setPermissions} />
        <div className={styles.phone}>
          <p className={styles.clock}>02:14</p>
          <p className={styles.message} aria-live="polite"><b>{outcome.title}</b>{outcome.detail}</p>
        </div>
      </div>
      <p className={`${section.lead} ${styles.limits}`}>You also set the most it may spend on one deal, the most in a month, and the amount where it always has to ask.</p>
      <p className={section.note}><b>Planned in this form.</b> Today you choose off, ask or auto for each step. The choices here are an example and change nothing.</p>
    </section>
  )
}
