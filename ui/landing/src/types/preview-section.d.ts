declare module '@/home/preview-section.mjs' {
  type ShowcaseId = 'x' | 'pinterest' | 'instagram' | 'facebook' | 'tiktok' | 'youtube' | 'newsletter' | 'blog' | 'podcast'
  type ShowcaseMock = { author: string; handle: string; title: string; body: string; offer: string; meta: string; emptyNote?: string }
  type ErrorCopy = { message: string; next: string }
  type ShowcaseCopy = {
    tabsLabel: string
    slotNote: string
    feedLabel: string
    emptyPrompt: string
    unsupported: string
    unsupportedNext: string
    mismatchX: string
    mismatchYouTube: string
    mismatchPage: string
    platforms: {
      id: ShowcaseId
      name: string
      mock: ShowcaseMock
    }[]
  }
  type PreviewSectionCopy = {
    kicker: string
    heading: string
    lead: string
    disclosure: string
    tryLabel: string
  }
  type PreviewWireCopy = {
    sponsored: string
    offerCta: string
    noMatch: string
    fallbackBlurb: string
    errors: Record<string, ErrorCopy>
    mismatchMessage: string
    mismatchNext: string
    tabs: Record<'x' | 'youtube' | 'blog', string>
  }
  export const pastePlaceholder: string
  export const previewSectionCopy: PreviewSectionCopy
  export const showcaseCopy: ShowcaseCopy
  export function buildShowcaseCopy(overrides?: Partial<Omit<ShowcaseCopy, 'platforms'>> & { platformNames?: Partial<Record<ShowcaseId, string>> }): ShowcaseCopy
  export function buildPreviewSectionCopy(overrides?: Partial<PreviewSectionCopy>): PreviewSectionCopy
  export function buildWireCopy(overrides?: Partial<PreviewWireCopy> & { errors?: Record<string, Partial<ErrorCopy>> }): PreviewWireCopy
  export function buildPreviewCopy(overrides?: {
    pastePlaceholder?: string
    previewSection?: Partial<PreviewSectionCopy>
    showcase?: Partial<Omit<ShowcaseCopy, 'platforms'>> & { platformNames?: Partial<Record<ShowcaseId, string>> }
    wire?: Partial<PreviewWireCopy> & { errors?: Record<string, Partial<ErrorCopy>> }
  }): { pastePlaceholder: string; previewSection: PreviewSectionCopy; showcase: ShowcaseCopy; wire: PreviewWireCopy }
  export function sectionCopy(): string
  export function sectionFailsCopyLint(text: string): boolean
  export function unsupportedSocialHost(hostname: string): boolean
  export function detectLinkPlatform(url: string): 'x' | 'youtube' | 'page' | 'unsupported' | 'invalid'
  export function previewUrlDecision(tab: string | undefined, url: string): { state: 'ok' | 'unsupported' | 'mismatch' | 'invalid'; platform: 'x' | 'youtube' | 'page' | 'unsupported' | 'invalid' }
  export function channelUnsupported(tab: string, url: string): boolean
  export const offerSlotLabel: string
  export const sponsoredLabel: string
  export const offerCta: string
  export const exampleOfferLabel: string
  export const noMatchCopy: string
  export const fallbackBlurbCopy: string
  export const previewIssueCopy: Record<string, ErrorCopy>
  export const previewWireCopy: PreviewWireCopy
  export function localizedMismatchCopy(wire: PreviewWireCopy | undefined, tab: string): ErrorCopy
  export function mismatchCopy(tabName: string): ErrorCopy
  export function decisionMismatchCopy(platform: string, wire: PreviewWireCopy | undefined): ErrorCopy & { tab: string }
  export function displayOfferLine(line: string): string
  export function sponsoredSlotParts(line: string, label: string): { label: string; line: string } | null
  export function showcaseMockFromPreview(preview: unknown, fallback: ShowcaseMock, noMatchNote: string): ShowcaseMock
}
