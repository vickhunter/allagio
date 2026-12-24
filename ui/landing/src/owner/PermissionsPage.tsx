import { useState } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { PermissionSteps } from '@/overnight/PermissionSteps'
import type { Permissions } from '@/overnight/permissions'
import { orNull, ownerApi, useOwnerData } from './api'
import { Notice, OwnerPage } from './OwnerPage'
import { changedSteps, toMoney, toPermissions, typedAmount, type OwnerPermissions, type Rules } from './permissions'
import styles from './PermissionsPage.module.css'

type AmountKey = 'max_per_deal' | 'max_per_month' | 'ask_above' | 'min_price'

const amounts: { key: AmountKey; name: string }[] = [
  { key: 'max_per_deal', name: 'Most for one deal' },
  { key: 'max_per_month', name: 'Most in a month' },
  { key: 'ask_above', name: 'Always ask me above' },
  { key: 'min_price', name: 'Least for one mention' },
]

const loadPermissions = () => orNull(ownerApi<OwnerPermissions>('/permissions'))

export function PermissionsPage() {
  const { data, error, reload } = useOwnerData(loadPermissions)
  const [chosen, setChosen] = useState('')
  const [problem, setProblem] = useState('')
  const [saving, setSaving] = useState(false)

  if (error) return <OwnerPage title="Permissions" ground="morning"><Notice>Your permissions could not be loaded. {error}</Notice></OwnerPage>
  if (data === undefined) return <OwnerPage title="Permissions" ground="morning"><Notice>One moment.</Notice></OwnerPage>
  if (data === null) {
    return (
      <OwnerPage title="Permissions" ground="morning">
        <Notice action={<ButtonLink href="/owner/settings" track="owner_settings" tone="ink">Open your approval settings</ButtonLink>}>For now, you choose what your agent may do in your settings.</Notice>
      </OwnerPage>
    )
  }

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

  return (
    <OwnerPage title="Permissions" ground="morning">
      <div className={styles.permissions} aria-busy={saving}>
        <section className={styles.top}>
          <h1>While you sleep, your agent may</h1>
          <div className={styles.agents} role="radiogroup" aria-label="Agent">
            <label><input type="radio" name="agent" checked={!agent} onChange={() => setChosen('')} />All agents</label>
            {data.agents.map(({ id, name }) => (
              <label key={id}><input type="radio" name="agent" checked={id === chosen} onChange={() => setChosen(id)} />{name}</label>
            ))}
            <a href="/start/#connect">Add another</a>
          </div>
        </section>
        <fieldset className={styles.rules} disabled={data.paused || saving}>
          <PermissionSteps value={toPermissions(rules)} onChange={changeSteps} />
          <div className={styles.trade}>
            <b>Trade a mention</b>
            <small>Planned. A swap with no money, marked as advertising</small>
          </div>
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
                    onBlur={({ target }) => { if (target.value.trim() !== typedAmount(rules[key])) void change({ [key]: toMoney(target.value, currency) }) }}
                    onKeyDown={(event) => { if (event.key === 'Enter') event.currentTarget.blur() }}
                  />
                </i>
              </label>
            ))}
          </div>
        </fieldset>
        <section className={styles.bottom}>
          <p><b>“Ask me” always means you.</b> Your agent can’t answer for you, and silence is never a yes. The other side never sees your limits.</p>
          <button type="button" className={data.paused ? styles.start : styles.stop} disabled={saving} onClick={() => save('/permissions/paused', { paused: !data.paused })}>
            {data.paused ? 'Stopped. Start again' : 'Stop everything'}
          </button>
        </section>
        <p className={styles.problem} role="alert">{problem}</p>
      </div>
    </OwnerPage>
  )
}
