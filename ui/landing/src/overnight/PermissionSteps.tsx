import { permissionChoices, permissionSteps, type Permissions } from './permissions'
import styles from './PermissionSteps.module.css'

type PermissionStepsProps = {
  value: Permissions
  onChange: (value: Permissions) => void
}

export function PermissionSteps({ value, onChange }: PermissionStepsProps) {
  return (
    <div className={styles.steps}>
      {permissionSteps.map((step) => (
        <div key={step.id} className={styles.step} role="radiogroup" aria-labelledby={`permission-${step.id}`}>
          <div>
            <b id={`permission-${step.id}`}>{step.name}</b>
            <small>{step.detail}</small>
          </div>
          <div className={styles.choices}>
            {permissionChoices.map((choice) => (
              <label key={choice.id} className={styles[choice.id]}>
                <input
                  type="radio"
                  name={`permission-${step.id}`}
                  checked={value[step.id] === choice.id}
                  onChange={() => onChange({ ...value, [step.id]: choice.id })}
                />
                {choice.name}
              </label>
            ))}
          </div>
        </div>
      ))}
    </div>
  )
}
