declare module '@/try/copy.mjs' {
  export const tryHeading: string
  export const tryPromise: string
  export const testModeLine: string
  export const stageNames: readonly [string, string, string, string]
  export const approvalLine: string
  export const receiptNotice: string
  type Tutorial = {
    id: string
    title: string
    topic: string
    maker: string
    product: string
    price: string
    fit: string
    placement: string
    link: string
  }
  export const tutorials: readonly [Tutorial, ...Tutorial[]]
  export const dealTerms: { initialCommission: number; commission: number; refundDays: number }
  export const pasteLabel: string
  export const pastePlaceholder: string
  export const submitLabel: string
  export const chipGroupLabel: string
  export const emptyNext: string
  export const loadingLine: string
  export const loadingNext: string
  export const noOfferLine: string
  export const noOfferNext: string
  export const detailsSummary: string
  export const detailsBody: string
  export const setupLinkLabel: string
  export const feedbackLabel: string
  export const feedbackHref: string
  export const tryPosts: { id: string; url: string; label: string; hint: string }[]
}
