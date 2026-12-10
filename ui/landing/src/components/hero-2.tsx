import { Suspense, lazy, useEffect, useRef, useState } from "react"
import { motion, useInView } from "motion/react"

import { Button } from "@heroui/react/button"
import { Card } from "@heroui/react/card"
import { BorderBeam } from "@/components/ui/border-beam"
import { ShimmerButton } from "@/components/ui/shimmer-button"
import { JoinPrompt, joinPrompt } from "@/components/join-prompt.mjs"
import { DealHandoff } from "@/components/deal-handoff"
import { example } from "@/content"
import { SetupSequence } from "@/home/SetupSequence"
import { agentBlockHeading, copyConfigLabel, copyTokenLabel, laneLine, mcpSnippet, painLine, peaceLine, setupHref, tokenNote, tokenSnippet, testedClientsAfter, testedClientsBefore, testedClientsHref, testedClientsLink, tryHref } from "@/home/hero-copy.mjs"
import { withSource } from "@/lib/source"
import { useLocale } from "@/i18n"

const fadeUpVariants = {
  initial: { opacity: 0, y: 24 },
  animate: { opacity: 1, y: 0 },
}

const LazyDither = lazy(() => import("@/components/ui/dither").then((module) => ({ default: module.Dither })))

const ease = [0.21, 0.47, 0.32, 0.98] as const


function AnimatedWords({ active, text, reducedMotion }: { active: boolean; text: string; reducedMotion: boolean }) {
  const words = text.split(" ")
  return (
    <>
      {words.map((word, i) => (
        <span key={`${word}-${i}`}>
          <span className="inline-block overflow-hidden align-bottom">
            <motion.span
              className="inline-block"
              initial={reducedMotion ? false : { opacity: 0, y: "0.72em" }}
              animate={reducedMotion || active ? { opacity: 1, y: 0 } : { opacity: 0, y: "0.72em" }}
              transition={{ duration: 0.58, delay: reducedMotion ? 0 : 0.1 + i * 0.07, ease }}
            >
              {word}
            </motion.span>
          </span>
          {i < words.length - 1 ? " " : null}
        </span>
      ))}
    </>
  )
}

function usePrefersReducedMotion() {
  const [reduced, setReduced] = useState(
    () =>
      typeof window !== "undefined" &&
      window.matchMedia("(prefers-reduced-motion: reduce)").matches
  )
  useEffect(() => {
    const query = window.matchMedia("(prefers-reduced-motion: reduce)")
    const handleChange = () => setReduced(query.matches)
    query.addEventListener("change", handleChange)
    return () => query.removeEventListener("change", handleChange)
  }, [])
  return reduced
}

export function Hero({ source }: { source: string }) {
  const fadeInRef = useRef(null)
  const fadeInInView = useInView(fadeInRef, { once: true })
  const reducedMotion = usePrefersReducedMotion()
  const { t } = useLocale()
  const [copied, setCopied] = useState('')
  const copyTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
  useEffect(() => () => {
    if (copyTimer.current) clearTimeout(copyTimer.current)
  }, [])
  async function copyValue(value: string, kind: string) {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(kind)
      if (copyTimer.current) clearTimeout(copyTimer.current)
      copyTimer.current = setTimeout(() => setCopied(''), 2000)
    } catch {
      setCopied('')
    }
  }
  const steps = t.cta.feed.slice(0, 4)
  const split = [example.publisher, example.maker, example.fee]

  return (
    <section id="hero" aria-labelledby="hero-h" className="relative overflow-hidden">
      <div
        className="pointer-events-none absolute inset-0 z-0 bg-s0"
        data-hero-bg="fallback"
        aria-hidden="true"
      />
      <div className="pointer-events-none absolute inset-x-0 top-5 z-0 select-none overflow-hidden text-center md:top-10" aria-hidden="true">
        <span
          className="font-display text-[31vw] font-bold leading-none tracking-[-0.08em] opacity-30 md:text-[19rem] md:opacity-70"
          style={{ color: "transparent", WebkitTextStroke: "1px rgb(35 39 32 / 0.09)" }}
        >
          AGENTS
        </span>
      </div>
      <div className="relative z-10 container mx-auto flex flex-col items-center px-4 pt-10 pb-8 text-center md:px-10 md:pt-24 md:pb-10" ref={fadeInRef}>
        <motion.p
          className="eyebrow"
          animate={fadeInInView ? "animate" : "initial"}
          variants={fadeUpVariants}
          initial={false}
          transition={{ duration: 0.5, ease }}
        >
          {t.hero.eyebrow}
        </motion.p>
        <motion.h1
          id="hero-h"
          className="h-display editorial-title mt-4 max-w-3xl text-[1.7rem] leading-[1.12] text-balance text-t1 sm:text-4xl md:text-5xl"
          initial={false}
        >
          <AnimatedWords active={fadeInInView} text={painLine} reducedMotion={reducedMotion} />
        </motion.h1>
        <motion.p
          className="mt-4 max-w-[36rem] text-base leading-relaxed text-pretty text-t2 sm:text-lg"
          animate={fadeInInView ? "animate" : "initial"}
          variants={fadeUpVariants}
          initial={false}
          transition={{ duration: 0.6, delay: 0.2, ease, type: "spring" }}
        >
          {laneLine}
        </motion.p>
        <p className="mt-3 max-w-[36rem] text-sm leading-relaxed text-t2">{peaceLine}</p>
        <motion.div
          animate={fadeInInView ? "animate" : "initial"}
          variants={fadeUpVariants}
          initial={false}
          transition={{ duration: 0.6, delay: 0.3, ease, type: "spring" }}
          className="mt-7 flex flex-col items-center gap-4"
        >
          <div className="flex flex-wrap items-center justify-center gap-3">
            <ShimmerButton
              className="min-h-11 text-sm font-semibold text-s0"
              background="rgb(35 39 32)"
              href={withSource(setupHref, source)}
              data-primary-action
              data-track="hero_cta"
              data-track-to="agents"
            >
              {t.chrome.setupCta}
            </ShimmerButton>
            <a
              className="inline-flex min-h-11 items-center rounded-full border border-line bg-s0/85 px-6 text-sm font-semibold text-t1 backdrop-blur transition-[transform,box-shadow] duration-150 hover:-translate-y-px hover:shadow-md"
              href={withSource(tryHref, source)}
              data-track="hero_cta"
              data-track-to="try"
            >
              {t.hero.tryCta}
            </a>
            <a
              className="inline-flex min-h-11 items-center rounded-full border border-line bg-s0/85 px-6 text-sm font-semibold text-t1 backdrop-blur transition-[transform,box-shadow] duration-150 hover:-translate-y-px hover:shadow-md"
              href="#how"
              data-track="hero_cta"
              data-track-to="how"
            >
              {t.hero.secondary}
            </a>
          </div>
          <p className="flex flex-wrap items-center justify-center gap-x-3 gap-y-1 text-sm text-t2">
            <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <a className="inline-flex min-h-11 items-center font-semibold text-t1 underline underline-offset-4 hover:no-underline" href={withSource(t.hero.ctaMakerHref, source)} data-track="hero_audience" data-track-to="makers">
                {t.hero.ctaMaker}
              </a>
              <span aria-hidden="true">·</span>
              <a className="inline-flex min-h-11 items-center font-semibold text-t1 underline underline-offset-4 hover:no-underline" href={withSource(t.hero.ctaPublisherHref, source)} data-track="hero_audience" data-track-to="publishers">
                {t.hero.ctaPublisher}
              </a>
            </span>
          </p>
        </motion.div>
        <Card variant="secondary" className="mt-8 w-full max-w-xl p-5 text-left shadow-none ring-1 ring-line">
          <Card.Header>
            <h2 id="agent-config-h" className="text-lg font-semibold tracking-tight text-t1">{agentBlockHeading}</h2>
            <Card.Description className="mt-2 text-sm leading-relaxed text-t2">{testedClientsBefore}<a className="font-semibold text-t1 underline underline-offset-4" href={testedClientsHref}>{testedClientsLink}</a>{testedClientsAfter}</Card.Description>
          </Card.Header>
          <Card.Content>
            <p className="text-sm font-semibold text-t1">1. Create a 24-hour agent token.</p>
            <pre className="mt-2 whitespace-pre-wrap wrap-anywhere rounded-xl border border-line bg-s0 p-4 font-mono text-[13px] leading-relaxed text-t1">{tokenSnippet}</pre>
            <div className="mt-3 flex flex-wrap items-center gap-3">
              <Button
                type="button"
                variant="secondary"
                size="lg"
                className="min-h-11 px-5 text-sm font-semibold"
                onPress={() => copyValue(tokenSnippet, 'token')}
              >
                {copyTokenLabel}
              </Button>
              <p role="status" aria-live="polite" className="min-h-6 text-sm text-t2">{copied === 'token' ? 'Copied' : ''}</p>
            </div>
            <p className="mt-5 text-sm font-semibold text-t1">2. Add the server to your MCP client.</p>
            <pre className="mt-2 whitespace-pre-wrap wrap-anywhere rounded-xl border border-line bg-s0 p-4 font-mono text-[13px] leading-relaxed text-t1">{mcpSnippet}</pre>
            <p className="mt-3 text-sm leading-relaxed text-t2">{tokenNote}</p>
          </Card.Content>
          <Card.Footer className="items-center gap-3">
            <Button
              type="button"
              variant="primary"
              size="lg"
              className="min-h-11 px-5 text-sm font-semibold"
              onPress={() => copyValue(mcpSnippet, 'config')}
            >
              {copyConfigLabel}
            </Button>
            <p role="status" aria-live="polite" className="min-h-6 text-sm text-t2">{copied === 'config' ? 'Copied' : ''}</p>
          </Card.Footer>
        </Card>
      </div>

      <div className="relative z-10 container mx-auto px-4 pb-12 md:px-10 md:pb-20">
        <motion.aside
          aria-labelledby="hero-example-h"
          className="relative mx-auto max-w-4xl overflow-hidden rounded-2xl border border-line bg-s1"
          initial={reducedMotion ? false : { opacity: 0, y: 24 }}
          animate={fadeInInView ? { opacity: 1, y: 0 } : undefined}
          transition={{ duration: 0.6, delay: 0.25, ease }}
        >
          {reducedMotion ? null : <Suspense fallback={null}>
            <LazyDither
              pattern="orbit"
              colors={["rgb(248 245 238)", "rgb(221 214 202)", "rgb(167 157 141)"]}
              intensity={0.13}
              speed={0.24}
              className="z-0 opacity-35"
            />
          </Suspense>}
          <div className="relative z-10">
            <div className="border-b border-line bg-s0/72 px-5 py-4 text-left">
              <p className="eyebrow">{t.hero.exampleLabel}</p>
              <h2 id="hero-example-h" className="mt-1 text-xl font-semibold tracking-tight text-t1">{t.hero.exampleTitle}</h2>
            </div>
            <DealHandoff reducedMotion={reducedMotion} />
            <ol className="grid gap-0 px-5 py-2 text-left md:grid-cols-2 md:gap-x-8">
              {steps.map((step, i) => (
                <li key={step.text} className="relative flex gap-3 py-3">
                  <span className="relative flex flex-col items-center" aria-hidden="true">
                    <span className={`flex h-6 w-6 shrink-0 items-center justify-center rounded-full border font-mono text-[11px] ${i === 3 ? 'border-pub bg-pub text-s0' : 'border-line bg-s0 text-t2'}`}>{i + 1}</span>
                    {i < steps.length - 1 ? <span className="w-px flex-1 bg-line md:hidden" /> : null}
                  </span>
                  <span className="min-w-0">
                    <span className="block text-sm font-semibold leading-snug text-t1">{step.text}</span>
                    <span className="mt-0.5 block font-mono text-xs text-t2">{step.meta}</span>
                  </span>
                </li>
              ))}
            </ol>
            <div className="grid grid-cols-3 border-t border-line bg-s2/45">
              {split.map((value, i) => (
                <div key={t.hero.splitLabels[i]} className="border-l border-line px-3 py-4 first:border-l-0">
                  <p className="font-mono text-[10px] uppercase tracking-wide text-t2">{t.hero.splitLabels[i]}</p>
                  <p className="mt-1 font-display text-lg font-semibold tracking-tight text-t1 sm:text-xl">{value}</p>
                </div>
              ))}
            </div>
            <p className="border-t border-line px-5 py-3 text-left text-xs leading-relaxed text-t2">{t.hero.exampleFootnote}</p>
          </div>
        </motion.aside>
      </div>
    </section>
  )
}

export function ConnectionCard({ source }: { source: string }) {
  const { t } = useLocale()
  return (
    <div className="relative mx-auto w-full max-w-4xl">
      <div className="relative overflow-hidden rounded-2xl border border-line bg-card">
        <div className="grid gap-6 p-6 text-left md:grid-cols-[minmax(0,1fr)_minmax(280px,.85fr)] md:p-8">
          <div id="join" className="flex flex-col justify-center gap-3">
            <h2 className="h-display text-2xl font-semibold tracking-tight text-t1 md:text-3xl">
              {t.connect.heading}
            </h2>
            <p className="text-base leading-relaxed text-t2">{t.connect.lead}</p>
            <a href={withSource(setupHref, source)} className="inline-flex min-h-11 self-start items-center font-semibold text-t1 underline underline-offset-4 hover:no-underline">
              {t.chrome.setupCta}
            </a>
            <details className="setup-details mt-2">
              <summary>{t.connect.summary}</summary>
              <p>{t.connect.joinLead}</p>
              <p>{joinPrompt}</p>
              <p>
                <a href="/llms.txt">llms.txt</a>
              </p>
              {t.connect.steps.map((step) => (
                <p key={step}>{step}</p>
              ))}
              <p>{t.connect.noSignIn}</p>
            </details>
            <div className="mt-2">
              <JoinPrompt
                line={false}
                showMarks={false}
                copyLabel={t.connect.copyLabel}
                copiedLabel={t.connect.copiedLabel}
                copiedStatus={t.connect.copiedStatus}
              />
            </div>
          </div>
          <SetupSequence />
        </div>
        <BorderBeam size={160} />
      </div>
    </div>
  )
}
