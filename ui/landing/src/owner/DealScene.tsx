import type { ReactNode } from 'react'
import { Boat } from '@/overnight/Boat'
import { Scene, type SceneTime } from '@/overnight/Scene'
import type { Deal, Terms } from './types'
import { promise } from './wording'
import styles from './DealScene.module.css'

type DealSceneProps = { time: SceneTime; headline: string; children: ReactNode; terms?: Terms; role: Deal['role']; close?: boolean }

export function DealScene({ time, headline, children, terms, role, close = false }: DealSceneProps) {
  const cargo = (mine: boolean) => terms?.obligations?.find(({ by }) => (by === role) === mine)
  const [yours, theirs] = [cargo(true), cargo(false)]
  return (
    <section className={`${styles.scene} ${styles[time]} ${close ? styles.close : ''}`}>
      <Scene time={time} />
      <div className={styles.words}>
        <h1>{headline}</h1>
        <p>{children}</p>
      </div>
      <div className={styles.boats}>
        <Boat side="yours" speaker="You">{yours ? promise(yours) : 'Nothing in these terms'}</Boat>
        <Boat side="theirs" speaker="They">{theirs ? promise(theirs) : 'Nothing in these terms'}</Boat>
      </div>
    </section>
  )
}
