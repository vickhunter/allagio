import { hullPath } from './Boat'
import styles from './DealBoat.module.css'

export type DealStage = 'looking' | 'bargaining' | 'waiting' | 'agreed' | 'delivered'

export const stageNames: Record<DealStage, string> = {
  looking: 'Looking',
  bargaining: 'Bargaining',
  waiting: 'Waiting for a yes',
  agreed: 'Agreed',
  delivered: 'Delivered',
}

export function DealBoat({ name, stage }: { name: string; stage: DealStage }) {
  return (
    <div className={styles.boat}>
      <div className={styles.cargo}>
        <b>{name}</b>
        <span>{stageNames[stage]}</span>
      </div>
      <svg className={styles.hull} viewBox="0 0 400 92" aria-hidden="true">
        <path className={styles[stage]} d={hullPath} />
      </svg>
    </div>
  )
}
