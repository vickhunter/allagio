const names = new Intl.DisplayNames(['en'], { type: 'language', fallback: 'code' })

export const commonLanguages = ['en', 'it', 'es', 'fr', 'de', 'pt']
export const otherLanguages = ['ar', 'bg', 'ca', 'cs', 'da', 'el', 'et', 'fi', 'he', 'hi', 'hr', 'hu', 'id', 'ja', 'ko', 'lt', 'lv', 'nl', 'no', 'pl', 'ro', 'ru', 'sk', 'sl', 'sr', 'sv', 'th', 'tr', 'uk', 'vi', 'zh']

export function languageLabel(code: string) {
  try {
    return names.of(code) ?? code
  } catch {
    return code
  }
}
