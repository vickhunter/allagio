// A launch ref is lowercase letters, digits, and hyphens, at most 32 characters.
const launchRefPattern = /^[a-z0-9-]{1,32}$/

export function launchRefFrom(search) {
  const raw = String(search || '')
  const query = raw.startsWith('?') ? raw.slice(1) : raw
  const value = (new URLSearchParams(query).get('ref') || '').trim().toLowerCase()
  if (!launchRefPattern.test(value)) return ''
  return value
}
