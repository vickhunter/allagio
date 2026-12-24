import { useCallback, useEffect, useState } from 'react'

const momentDuration = 4600

export function useDealTimeline(momentCount: number) {
  const [current, setCurrent] = useState(0)
  const [playing, setPlaying] = useState(() => !matchMedia('(prefers-reduced-motion: reduce)').matches)

  useEffect(() => {
    if (!playing) return
    const timer = setInterval(() => {
      if (!document.hidden) setCurrent((moment) => (moment + 1) % momentCount)
    }, momentDuration)
    const onePass = setTimeout(() => setPlaying(false), momentDuration * (momentCount + 0.5))
    return () => {
      clearInterval(timer)
      clearTimeout(onePass)
    }
  }, [playing, momentCount])

  const stop = useCallback(() => setPlaying(false), [])

  return { current, setCurrent, stop }
}
