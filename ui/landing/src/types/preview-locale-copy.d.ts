declare module '@/home/preview-locale-copy.mjs' {
  import type { Messages } from '@/i18n/messages'
  export const previewCopyByLocale: Record<'es' | 'fr' | 'hi' | 'zh', {
    pastePlaceholder: string
    previewSection: Messages['previewSection']
    showcase: Messages['showcase']
    wire: Messages['preview']['wire']
  }>
}
