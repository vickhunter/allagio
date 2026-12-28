declare module '@/finished/copy.mjs' {
  type Words = { title: string; detail: string }
  export const list: Words & { pageTitle: string; empty: string; emptyDetail: string; unread: string; unreadDetail: string }
  export const missing: Words & { pageTitle: string }
  export const conditions: Words[]
  export const consent: Words
}
