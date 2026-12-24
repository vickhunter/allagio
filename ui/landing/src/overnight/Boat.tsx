import type { ReactNode } from 'react'
import styles from './Boat.module.css'

type BoatProps = {
  side: 'yours' | 'theirs'
  speaker: string
  children: ReactNode
}

export const hullPath = 'M6 20C36 40 76 44 118 44H326C360 44 382 28 396 4C396 46 372 80 328 80H92C50 80 18 56 6 20Z'

export function Boat({ side, speaker, children }: BoatProps) {
  return (
    <div className={side === 'theirs' ? `${styles.boat} ${styles.theirs}` : styles.boat}>
      <div className={styles.cargo}>
        <small>{speaker}</small>
        <p>{children}</p>
      </div>
      <svg className={styles.hullDrawing} viewBox="0 0 400 92" fill="none" aria-hidden="true">
        <path className={styles.mast} d="M378 30V-40" />
        <circle className={styles.lantern} cx="378" cy="-46" r="10" />
        <path className={styles.hull} d={hullPath} />
        <path d="M26 45C60 61 92 62 120 62H344" />
      </svg>
    </div>
  )
}
