import { useInView, useMotionValue, useReducedMotion, useSpring } from "motion/react"
import { useEffect, useRef } from "react"
import type { ComponentPropsWithoutRef } from "react"

import { cn } from "@/lib/utils"

// Magic UI number-ticker: counts up from 0 once the element scrolls into view.
export function NumberTicker({
  value,
  startValue = 0,
  direction = "up",
  delay = 0,
  className,
  decimalPlaces = 0,
  prefix = "",
  suffix = "",
  ...props
}: ComponentPropsWithoutRef<"span"> & {
  value: number
  startValue?: number
  direction?: "up" | "down"
  delay?: number
  decimalPlaces?: number
  prefix?: string
  suffix?: string
}) {
  const ref = useRef<HTMLSpanElement>(null)
  const reduced = useReducedMotion()
  const finalValue = direction === "down" ? startValue : value
  const initialValue = reduced ? finalValue : direction === "down" ? value : startValue
  const motionValue = useMotionValue(initialValue)
  const springValue = useSpring(motionValue, { damping: 60, stiffness: 100 })
  const isInView = useInView(ref, { once: true, margin: "0px" })

  useEffect(() => {
    if (isInView) {
      if (reduced) {
        motionValue.set(finalValue)
        return
      }
      const timer = setTimeout(() => {
        motionValue.set(finalValue)
      }, delay * 1000)
      return () => clearTimeout(timer)
    }
  }, [motionValue, isInView, delay, finalValue, reduced])

  useEffect(
    () =>
      springValue.on("change", (latest) => {
        if (ref.current) {
          ref.current.textContent =
            prefix +
            Intl.NumberFormat("en-US", {
              minimumFractionDigits: decimalPlaces,
              maximumFractionDigits: decimalPlaces,
            }).format(Number(latest.toFixed(decimalPlaces))) +
            suffix
        }
      }),
    [springValue, decimalPlaces, prefix, suffix],
  )

  return (
    <span
      ref={ref}
      className={cn("inline-block tabular-nums tracking-wider", className)}
      {...props}
    >
      {prefix}
      {initialValue.toFixed(decimalPlaces)}
      {suffix}
    </span>
  )
}
