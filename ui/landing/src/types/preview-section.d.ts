declare module '@/home/preview-section.mjs' {
  export const pastePlaceholder: string
  export const previewSectionCopy: {
    kicker: string
    heading: string
    lead: string
    disclosure: string
  }
  export const showcaseCopy: {
    tabsLabel: string
    slotKicker: string
    slotHeading: string
    slotBody: string
    emptyPrompt: string
    unsupported: string
    unsupportedNext: string
    platforms: {
      id: 'x' | 'pinterest' | 'instagram' | 'tiktok' | 'youtube' | 'newsletter' | 'blog' | 'podcast'
      name: string
      mock: { author: string; handle: string; title: string; body: string; offer: string; meta: string }
    }[]
  }
  export function sectionCopy(): string
  export function sectionFailsCopyLint(text: string): boolean
  export function channelUnsupported(tab: string, url: string): boolean
  export const offerSlotLabel: string
  export const sponsoredLabel: string
  export const offerCta: string
  export const previewIssueCopy: Record<string, { message: string; next: string }>
  export function mismatchCopy(tabName: string): { message: string; next: string }
  export function displayOfferLine(line: string): string
}
