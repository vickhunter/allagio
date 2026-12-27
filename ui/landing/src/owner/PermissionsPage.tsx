import { useState } from 'react'
import { PermissionSteps } from '@/overnight/PermissionSteps'
import type { Permissions } from '@/overnight/permissions'
import { routes } from '@/overnight/routes'
import { AgentAccess } from './AgentAccess'
import { ownerApi, useOwnerData } from './api'
import { memberName, type Member } from './members'
import { Notice, OwnerPage } from './OwnerPage'
import { accessEnded, changedSteps, toMoney, toPermissions, typedAmount, type OwnerPermissions, type Rules } from './permissions'
import { Slots } from './Slots'
import styles from './PermissionsPage.module.css'

type AmountKey = 'max_per_deal' | 'max_per_month' | 'ask_above' | 'min_price'

const amounts: { key: AmountKey; name: string }[] = [
  { key: 'max_per_deal', name: 'Most for one deal' },
  { key: 'max_per_month', name: 'Most in a month' },
  { key: 'ask_above', name: 'Always ask me above' },
  { key: 'min_price', name: 'Least for one mention' },
]

async function loadPermissions() {
  const [permissions, { members = [] }] = await Promise.all([
    ownerApi<OwnerPermissions>('/permissions'),
    ownerApi<{ members?: Member[] }>('/session'),
  ])
  return { ...permissions, members }
}

export function PermissionsPage() {
  const { data, error, reload } = useOwnerData(loadPermissions)
  const [chosen, setChosen] = useState('')
  const [problem, setProblem] = useState('')
  const [saving, setSaving] = useState(false)

  if (error) return <OwnerPage title="Permissions" ground="morning"><Notice>Your permissions could not be loaded. {error}</Notice></OwnerPage>
  if (data === undefined) return <OwnerPage title="Permissions" ground="morning"><Notice>One moment.</Notice></OwnerPage>
  const agent = data.agents.find(({ id }) => id === chosen)
  const rules = agent?.effective ?? data.general

  async function save(path: string, changes: Rules | { paused: boolean }) {
    setSaving(true)
    setProblem('')
    try {
      await ownerApi(path, 'PUT', changes)
      await reload()
    } catch (failure) {
      setProblem((failure as Error).message)
    } finally {
      setSaving(false)
    }
  }

  const change = (changes: Rules) => save(agent ? `/agents/${encodeURIComponent(agent.id)}/permissions` : '/permissions', changes)
  const changeSteps = (next: Permissions) => change({ steps: changedSteps(toPermissions(rules), next) })
  const currency = amounts.map(({ key }) => rules[key]?.currency).find(Boolean) ?? 'EUR'

  function changeAmount(key: AmountKey, typed: string) {
    setProblem('')
    if (typed.trim() === typedAmount(rules[key])) return
    try {
      void change({ [key]: toMoney(typed, currency) })
    } catch (failure) {
      setProblem((failure as Error).message)
    }
  }

  return (
    <OwnerPage title="Permissions" ground="morning">
      <div className={styles.permissions} aria-busy={saving}>
        <section className={styles.top}>
          <h1>While you sleep, your agent may</h1>
          <div className={styles.agents} role="radiogroup" aria-label="Agent">
            <label><input type="radio" name="agent" checked={!agent} onChange={() => setChosen('')} />All agents</label>
            {data.agents.map((item) => (
              <label key={item.id}>
                <input type="radio" name="agent" checked={item.id === chosen} onChange={() => setChosen(item.id)} />
                <span>{[item.name, memberName(data.members, item.owner_id)].filter(Boolean).join(', ')}{accessEnded(item) && <small>Access ended</small>}</span>
              </label>
            ))}
            <a href="/start/#connect">Add another</a>
          </div>
        </section>
        {agent && <AgentAccess key={agent.id} agent={agent} onChange={reload} />}
        <fieldset className={styles.rules} disabled={data.paused || saving}>
          <PermissionSteps value={toPermissions(rules)} onChange={changeSteps} />
          <div className={styles.amounts} key={`${chosen}-${JSON.stringify(rules)}`}>
            {amounts.map(({ key, name }) => (
              <label key={key}>
                <span>{name}</span>
                <i>
                  {new Intl.NumberFormat('en', { style: 'currency', currency }).formatToParts(0).find(({ type }) => type === 'currency')?.value}
                  <input
                    inputMode="decimal"
                    placeholder="–"
                    defaultValue={typedAmount(rules[key])}
                    onBlur={({ target }) => changeAmount(key, target.value)}
                    onKeyDown={(event) => { if (event.key === 'Enter') event.currentTarget.blur() }}
                  />
                </i>
              </label>
            ))}
          </div>
        </fieldset>
        <Slots />
        <p className={styles.listing}>Your name appears on Allagio’s public list only if you choose it. <a href={routes.listing}>See your entry</a></p>
        <section className={styles.bottom}>
          <p><b>“Ask me” always means you.</b> Your agent can’t answer for you, and silence is never a yes. The other side never sees your limits. Stopping your agents does not stop the plugin on your site.</p>
          <button type="button" className={data.paused ? styles.start : styles.stop} disabled={saving} onClick={() => save('/permissions/paused', { paused: !data.paused })}>
            {data.paused ? 'Stopped. Start again' : 'Stop my agents'}
          </button>
        </section>
        <p className={styles.problem} role="alert">{problem}</p>
      </div>
    </OwnerPage>
  )
}
