import { LegalDocument } from '@/legal/Document'
import { privacy } from '@/legal/copy'

export function App() {
  return (
    <LegalDocument
      title={privacy.title}
      updated={privacy.updated}
      lede={privacy.lede}
      sections={privacy.sections}
      otherHref="/terms"
      otherLabel="Read the terms draft"
    />
  )
}
