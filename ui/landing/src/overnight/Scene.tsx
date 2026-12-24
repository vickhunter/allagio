import canalDusk from './assets/canal-dusk.webp'
import canalNight from './assets/canal-night.webp'
import styles from './Scene.module.css'

export type SceneTime = 'dusk' | 'night' | 'morning' | 'noon'

const stars = [
  [1010, 60, 3], [1130, 190, 2.5], [860, 150, 2.5], [1240, 40, 2], [980, 270, 2.5], [1530, 60, 3],
  [1880, 110, 3], [1990, 40, 2.5], [1330, 280, 2.5], [560, 320, 2], [1800, 190, 2],
]

export function Scene({ time = 'dusk' }: { time?: SceneTime }) {
  const className = time === 'dusk' ? styles.scene : `${styles.scene} ${styles[time]}`
  return (
    <div className={className} aria-hidden="true">
      <svg className={styles.canal} viewBox="0 0 2098 749">
        <g className={styles.stars}>
          {stars.map(([x, y, radius]) => <circle key={`${x}-${y}`} cx={x} cy={y} r={radius} />)}
        </g>
        <circle className={styles.moon} cx="1400" cy="140" r="46" />
        <circle className={styles.sun} cx="376" cy="457" r="49" />
        <image href={canalDusk} width="2098" height="749" />
        <image className={styles.nightCity} href={canalNight} width="2098" height="749" />
      </svg>
      <div className={styles.water} />
    </div>
  )
}
