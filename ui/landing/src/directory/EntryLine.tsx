import { countLine } from '@/directory/client.mjs'
import type { DirectoryCard } from '@/directory/types'
import { categories, categoryLabelOf } from '@/marketplace/categories.mjs'
import styles from './Directory.module.css'

export const categorySlugs = categories.map(({ slug }) => slug)
export const commonLanguages = ['de', 'en', 'es', 'fr', 'it', 'pt']

const languageNames = new Intl.DisplayNames(['en'], { type: 'language', fallback: 'code' })

export function languageLabel(code: string) {
  try {
    return languageNames.of(code) ?? code
  } catch {
    return code
  }
}

export const groupLabel = (slug: string) => categoryLabelOf(slug) || slug
export const groupsOf = (item: DirectoryCard) => item.categories ?? item.topics ?? []

export function EntryLine({ item }: { item: DirectoryCard }) {
  return (
    <>
      <h3>{item.name}</h3>
      {item.verified && <span className={styles.proved}>Domain proved</span>}
      <span className={styles.summary}>{item.summary}</span>
      <span className={styles.tags}>{[groupsOf(item).map(groupLabel), item.languages.map(languageLabel)].map((labels) => labels.join(', ')).join(' · ')}</span>
      <span className={styles.count}>{countLine(item)}</span>
    </>
  )
}
