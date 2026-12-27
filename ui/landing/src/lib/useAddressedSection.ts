import { useEffect } from 'react'

export function useAddressedSection(ready = true) {
  useEffect(() => {
    if (!ready || !window.location.hash) return
    let id = window.location.hash.slice(1)
    try { id = decodeURIComponent(id) } catch { /* use the raw fragment */ }
    // On a direct visit, React can mount the fragment target after the browser looks for it.
    document.getElementById(id)?.scrollIntoView({ block: 'start', behavior: 'instant' })
  }, [ready])
}
