import { ButtonLink } from '@/overnight/ButtonLink'
import page from '@/overnight/page.module.css'
import { PublicPage } from '@/overnight/PublicPage'
import { routes } from '@/overnight/routes'
import { missing } from '@/directory/copy.mjs'
import styles from './MissingProfile.module.css'

export function MissingProfile() {
  return (
    <PublicPage footer={false}>
      <div data-not-found className={styles.berth}>
        <section className={styles.sign}>
          <h1>{missing.title}</h1>
          <p>{missing.detail}</p>
          <div className={page.actions}>
            <ButtonLink href={`${routes.getCustomers}#directory`} track="makers_missing_profile" tone="ink" primary>See makers</ButtonLink>
            <ButtonLink href={`${routes.earn}#directory`} track="publishers_missing_profile" tone="line">See publishers</ButtonLink>
          </div>
        </section>
        <svg className={styles.water} viewBox="0 0 1440 260" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
          <rect y="96" width="1440" height="164" />
          <path className={styles.poles} d="M560 20V196M880 20V196" />
          <path className={styles.rope} d="M560 62C640 128 800 128 880 62" />
          <path className={styles.ripples} d="M610 176H700M740 208H850M300 160H420M1010 170H1130" />
        </svg>
      </div>
    </PublicPage>
  )
}
