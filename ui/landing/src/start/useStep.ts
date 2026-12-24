import { useEffect, useState } from 'react'

export const steps = ['need', 'limits', 'connect'] as const
export type Step = (typeof steps)[number]

const firstStep = steps[0]

const stepInAddress = () => steps.find((step) => window.location.hash === `#${step}`)

export function useStep() {
  const [step, setStep] = useState<Step>(() => stepInAddress() ?? firstStep)

  useEffect(() => {
    const follow = () => {
      const next = window.location.hash ? stepInAddress() : firstStep
      if (!next) return
      setStep(next)
      window.scrollTo(0, 0)
    }
    window.addEventListener('hashchange', follow)
    return () => window.removeEventListener('hashchange', follow)
  }, [])

  return step
}
