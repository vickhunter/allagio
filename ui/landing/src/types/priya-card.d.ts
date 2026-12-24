declare module '@/home/priya-card.mjs' {
  export const examplePost: {
    author: string
    handle: string
    body: string
    offerName: string
    offerLine: string
  }
  export function exampleCopy(lang: string): {
    label: string
    negotiation: string
    partnership: string
    partnershipValue: string
    terms: string
    termsValue: string
    parties: string
    partyMaker: string
    partyPublisher: string
    offerStep: string
    counterStep: string
    agreed: string
    approved: string
    live: string
    viewOnX: string
    previewCaption: string
    imageAlt: string
    replies: string
    reposts: string
    likes: string
    views: string
    verified: string
    offerBlurb: string
  }
  export function exampleLocales(): Record<string, ReturnType<typeof exampleCopy>>
}
