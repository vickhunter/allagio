const trackingKey = /^(ref|via|aff|affiliate|aff_id|affid|partner|referral|referrer|referralcode)$/i

export function publicApplyUrl(raw) {
  if (!raw) return ''
  try {
    const parsed = new URL(raw)
    for (const key of parsed.searchParams.keys()) {
      if (trackingKey.test(key) || key.toLowerCase().startsWith('utm_')) return ''
    }
    return parsed.toString()
  } catch {
    return ''
  }
}
