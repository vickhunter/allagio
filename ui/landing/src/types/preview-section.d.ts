declare module '@/home/preview-section.mjs' {
  type ShowcaseId = 'x' | 'pinterest' | 'instagram' | 'tiktok' | 'youtube' | 'newsletter' | 'blog' | 'podcast'
  type ShowcaseMock = { author: string; handle: string; title: string; body: string; offer: string; meta: string; emptyNote?: string }
  type ShowcaseCopy = {
    tabsLabel: string
    slotNote: string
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
  }
  export const pastePlaceholder: string
  export const previewSectionCopy: PreviewSectionCopy
  export const showcaseCopy: ShowcaseCopy
  export function buildShowcaseCopy(overrides?: Partial<Omit<ShowcaseCopy, 'platforms'>> & { platformNames?: Partial<Record<ShowcaseId, string>> }): ShowcaseCopy
  export function buildPreviewSectionCopy(overrides?: Partial<PreviewSectionCopy>): PreviewSectionCopy
  export function buildPreviewCopy(overrides?: {
    pastePlaceholder?: string
    previewSection?: Partial<PreviewSectionCopy>
    showcase?: Partial<Omit<ShowcaseCopy, 'platforms'>> & { platformNames?: Partial<Record<ShowcaseId, string>> }
  }): { pastePlaceholder: string; previewSection: PreviewSectionCopy; showcase: ShowcaseCopy }
  export function sectionCopy(): string
  export function sectionFailsCopyLint(text: string): boolean
  export function unsupportedSocialHost(hostname: string): boolean
  export function detectLinkPlatform(url: string): 'x' | 'youtube' | 'page' | 'unsupported' | 'invalid'
  export function previewUrlDecision(tab: string | undefined, url: string): { state: 'ok' | 'unsupported' | 'mismatch' | 'invalid'; platform: 'x' | 'youtube' | 'page' | 'unsupported' | 'invalid' }
  export function channelUnsupported(tab: string, url: string): boolean
  export const offerSlotLabel: string
  export function displayOfferLine(line: string): string
  export function sponsoredSlotParts(line: string, label: string): { label: string; line: string } | null
  export function showcaseMockFromPreview(preview: unknown, fallback: ShowcaseMock, noMatchNote: string): ShowcaseMock
}
