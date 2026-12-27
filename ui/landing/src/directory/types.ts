export type DirectoryKind = 'maker' | 'publisher'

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
  welcomes?: string
  refuses?: string
  verified: boolean
}

export type DirectoryList = {
  items: DirectoryCard[]
  next_cursor: string | null
  total: number
}
