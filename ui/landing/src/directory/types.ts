import type { Pay } from '@/owner/types'

export type DirectoryKind = 'maker' | 'publisher'

export type DirectoryOffer = { offer?: string; title: string; place?: string; pay?: Pay[]; link?: string }

export type DirectoryCard = {
  slug: string
  kind: DirectoryKind
  name: string
  url: string
  summary: string
  languages: string[]
  categories?: string[]
  topics?: string[]
  open_offers: number
  audience?: string
  welcomes?: string[]
  refuses?: string[]
  offers?: DirectoryOffer[]
  verified: boolean
}

export type DirectoryList = {
  items: DirectoryCard[]
  next_cursor: string | null
  total: number
}
