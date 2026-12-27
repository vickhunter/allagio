import type { ReactNode } from 'react'
import styles from './PluginScreen.module.css'

type PluginScreenProps = {
  place: string
  title: string
  children: ReactNode
  action: string
  second?: string
}

export function PluginScreen({ place, title, children, action, second }: PluginScreenProps) {
  return (
    <div className={styles.screen} role="img" aria-label={`A picture of the ${place} screen in the plugin: ${title}`}>
      <div className={styles.bar}><span>Allagio</span><span>{place}</span></div>
      <div className={styles.body}>
        <strong>{title}</strong>
        {children}
        <div className={styles.actions}><span>{action}</span>{second && <span>{second}</span>}</div>
      </div>
    </div>
  )
}
