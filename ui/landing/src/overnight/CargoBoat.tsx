import type { ReactNode } from 'react'
import { hullPath } from './Boat'
import styles from './CargoBoat.module.css'

type CargoBoatProps = {
  label: string
  title: ReactNode
  detail?: string
  price: string
  when?: string
  hull?: 'gold' | 'sun' | 'noon'
}

export function CargoBoat({ label, title, detail, price, when, hull = 'gold' }: CargoBoatProps) {
  return (
    <div className={styles.boat}>
      <div className={styles.cargo}>
        <small>{label}</small>
        <div className={styles.title}>{title}</div>
        {detail && <p>{detail}</p>}
        <p className={styles.price}><b>{price}</b>{when && <span>{when}</span>}</p>
      </div>
      <svg className={styles[hull]} viewBox="0 0 400 92" aria-hidden="true"><path d={hullPath} /></svg>
    </div>
  )
}
