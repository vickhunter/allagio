// The page origin is the public host the browser is on. Static shells are
// generated in Node, where there is no browser origin; those public shells use
// the canonical allagio.dev host rather than the legacy API default.
export function publicOrigin() {
  if (typeof window !== 'undefined' && window.location && window.location.origin && window.location.origin !== 'null') {
    return window.location.origin.replace(/\/$/, '')
  }
  return 'https://allagio.dev'
}
