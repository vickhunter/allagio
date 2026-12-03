declare module '@/marketplace/trust.mjs' {
  export type ListingTrust = 'verified' | 'joined' | 'unverified'
  export interface CatalogOffer {
    id: string
    name: string
    tagline: string
    listing_trust: ListingTrust
    last_checked: string
    source_url: string | null
    commission_text: string
    commission_source_href: string | null
    commission_source_text: string
    apply_url: string | null
    website_url: string | null
  }
  export const TRUSTS: readonly ListingTrust[]
  export const pageTitle: string
  export const agentLine: string
  export const filterAll: string
  export const filterVerified: string
  export const filterJoined: string
  export const filterPublic: string
  export const loadingLine: string
  export const errorLine: string
  export const errorNext: string
  export const retryLabel: string
  export const emptyLine: string
  export const emptyNext: string
  export const makerCheckLabel: string
  export const verifiedLabel: string
  export const joinedLabel: string
  export const unverifiedTag: string
  export const joinedNote: string
  export const programPageLabel: string
  export const quotedFromLabel: string
  export const lastCheckedLabel: string
  export const applyLabel: string
  export const claimLabel: string
  export const productPageLabel: string
  export const filterEmptyLine: string
  export const seeAllLabel: string
  export const loadMoreLabel: string
  export const loadingMoreLabel: string
  export const moreErrorLine: string
  export const limitErrorLine: string
  export function showingLine(count: number): string
  export function endLine(count: number): string
  export const staticShell: string
  export function httpsUrl(value: unknown): string | null
  export function adaptOffer(raw: unknown): CatalogOffer | null
  export function adaptOffers(rows: unknown): CatalogOffer[]
  export function sortOffers(offers: CatalogOffer[]): CatalogOffer[]
  export function trustFromSearch(search: string): ListingTrust | null
  export function offersUrl(search: string, cursor?: string | null): string
  export function formatChecked(value: string): string
  export function makerVerifyReturn(offerId: string): string
  export function renderedCopy(offers: CatalogOffer[]): string
}

declare module '@/marketplace/fixtures.mjs' {
  export function catalogFixtureRows(): unknown[]
}

declare module '@/marketplace/catalog.mjs' {
  import type { CatalogOffer } from '@/marketplace/trust.mjs'
  export class OfferPageError extends Error {
    code: string
    status: number
  }
  export interface OfferPage { offers: CatalogOffer[]; nextCursor: string | null }
  export type OfferContinuation =
    | { kind: 'page'; page: OfferPage; restarted: boolean }
    | { kind: 'error'; error: OfferPageError; restarted: boolean }
  export function wantsCatalogFixtures(): boolean
  export function setCatalogSource(rows: (() => unknown) | null): void
  export function catalogFromRows(rows: unknown, search?: string): CatalogOffer[]
  export function pageLimit(search?: string): number | null
  export function fixtureCursor(search: string, id: string): string
  export function pageFromRows(rows: unknown, search?: string, cursor?: string | null): OfferPage
  export function fetchOfferPage(fetchImpl?: typeof fetch, search?: string, cursor?: string | null): Promise<OfferPage>
  export function retryableOfferError(error: unknown): boolean
  export function continueOffers(fetchImpl: typeof fetch, search?: string, cursor?: string | null): Promise<OfferContinuation>
  export function appendOffers(current: CatalogOffer[], incoming: CatalogOffer[]): { offers: CatalogOffer[]; added: CatalogOffer[] }
  export function loadCatalog(fetchImpl?: typeof fetch, search?: string): Promise<CatalogOffer[]>
}
