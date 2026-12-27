declare module '@/directory/client.mjs' {
  import type { DirectoryCard, DirectoryKind, DirectoryList } from '@/directory/types'

  type Query = Record<string, string | number | undefined>

  export class DirectoryFailure extends Error {
    status: number
    constructor(status: number, message: string)
  }
  export function wantsFixtures(): boolean
  export function fixtureHeaders(): Record<string, string>
  export function makersUrl(query?: Query): string
  export function publishersUrl(query?: Query): string
  export function memberUrl(kind: string, slug: string): string
  export function httpsUrl(value: string | null | undefined): string | null
  export function memberRoute(pathname: string): { kind: DirectoryKind; slug: string } | null
  export const audienceRanges: Map<string, string>
  export function offersLine(item: DirectoryCard): string
  export function countLine(item: DirectoryCard): string
  export function listDirectory(kind: DirectoryKind, query?: Query, fetchImpl?: typeof fetch): Promise<DirectoryList>
  export function getMember(kind: DirectoryKind, slug: string, fetchImpl?: typeof fetch): Promise<DirectoryCard>
}
