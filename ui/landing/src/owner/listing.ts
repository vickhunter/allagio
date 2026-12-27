import type { DirectoryCard, DirectoryKind } from '@/directory/types'

export type EntryText = {
  name: string
  summary: string
  website: string
  groups: string[]
  languages: string[]
  audience?: string
  welcomes?: string[]
  refuses?: string[]
}

export type ListingEntry = { kind: DirectoryKind; listed: boolean; text: EntryText; shown: DirectoryCard }

export const emptyText: EntryText = { name: '', summary: '', website: '', groups: [], languages: [] }

export function forKind(kind: DirectoryKind, text: EntryText): EntryText {
  const written = (lines: string[] = []) => lines.filter((line) => line.trim())
  if (kind === 'publisher') return { ...text, welcomes: written(text.welcomes), refuses: written(text.refuses) }
  const { name, summary, website, groups, languages } = text
  return { name, summary, website, groups, languages }
}
