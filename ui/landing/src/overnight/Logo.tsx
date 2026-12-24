import styles from './Logo.module.css'

export function Logo() {
  return (
    <a className={styles.logo} href="/">
      <svg width="36" height="36" viewBox="0 0 32 32" aria-hidden="true">
        <path
          d="M2.4 9.6C8.8 9.6 11.6 9.6 14.8 15.2M2.4 22.4C8.8 22.4 11.6 22.4 14.8 16.8M14.2 16H29.4"
          fill="none"
          stroke="currentColor"
          strokeLinecap="round"
          strokeWidth="3.7"
        />
        <circle cx="17.2" cy="16" r="4.6" fill="var(--color-sun)" />
      </svg>
      Allagio
    </a>
  )
}
