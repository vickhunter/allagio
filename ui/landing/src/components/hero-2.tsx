import { useEffect, useRef, useState } from "react"
import { motion, useInView } from "motion/react"

import { Button } from "@heroui/react/button"
import { Dropdown } from "@heroui/react/dropdown"
import { Label } from "@heroui/react/label"
import { Description } from "@heroui/react/description"
import { BorderBeam } from "@/components/ui/border-beam"
import { JoinPrompt, joinPrompt } from "@/components/join-prompt.mjs"
import { installs } from "@/agents/facts.mjs"
import { AgentMarks, agentClients } from "@/components/agent-logos"
import { SetupSequence } from "@/home/SetupSequence"
import { XPostCard } from "@/components/platform-frames"
import { exampleCopy, examplePost } from "@/home/priya-card.mjs"
import { heroSampleLabel, setupHref, tokenNote, tokenSnippet, trustAfter, trustBefore, trustHref, trustLinkLabel, tryHref } from "@/home/hero-copy.mjs"
import { withSource } from "@/lib/source"
import { useLocale } from "@/i18n"
import { ChevronDown } from "lucide-react"

const fadeUpVariants = {
  initial: { opacity: 0, y: 24 },
  animate: { opacity: 1, y: 0 },
}

const ease = [0.21, 0.47, 0.32, 0.98] as const
const installMarks: Record<string, string> = Object.fromEntries(agentClients.map((client) => [client.id, client.mark]))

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

function HeroSample() {
  const { lang } = useLocale()
  const copy = exampleCopy(lang)
  return (
    <div data-outcome-card className="mx-auto w-full max-w-[380px] justify-self-center">
      <XPostCard decorative card={{
        channel: 'x',
        author: examplePost.author,
        text: examplePost.body,
        title: '',
        imageUrl: '',
        url: '',
        offer: {
          id: 'public-acme',
          name: examplePost.offerName,
          blurb: copy.offerBlurb,
          listingTrust: 'joined',
          applyUrl: '',
          publicInfo: true,
          exampleLabel: heroSampleLabel,
        },
        x: {
          name: examplePost.author,
          handle: examplePost.handle,
          avatarUrl: null,
          verified: null,
          createdAt: null,
          metrics: { replies: null, reposts: null, likes: null, views: null },
          media: [],
          postUrl: null,
          cardSource: null,
        },
        video: null,
        article: null,
      }} />
    </div>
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

export function Hero(_props: { source: string }) {
  const fadeInRef = useRef(null)
  const fadeInInView = useInView(fadeInRef, { once: true })
  const reducedMotion = usePrefersReducedMotion()
  const { t } = useLocale()

  return (
    <section id="hero" aria-labelledby="hero-h" data-outcome-hero className="home-hero relative overflow-hidden bg-[radial-gradient(120%_90%_at_0%_0%,rgb(239_233_222),rgb(248_245_238)_58%)]">
      <div className="relative z-10 container mx-auto grid items-center gap-8 px-4 pb-6 pt-8 md:px-10 md:pb-8 md:pt-16 lg:grid-cols-[minmax(0,1.05fr)_minmax(280px,380px)] lg:gap-12" ref={fadeInRef}>
        <div className="max-w-xl text-left">
          <motion.h1
            id="hero-h"
            className="h-display editorial-title text-[1.85rem] leading-[1.08] text-balance text-t1 sm:text-5xl"
            initial={false}
          >
            <AnimatedWords active={fadeInInView} text={t.hero.h1} reducedMotion={reducedMotion} />
          </motion.h1>
          <motion.p
            className="mt-4 text-[17px] leading-relaxed text-pretty text-t2"
            animate={fadeInInView ? "animate" : "initial"}
            variants={fadeUpVariants}
            initial={false}
            transition={{ duration: 0.6, delay: 0.2, ease, type: "spring" }}
          >
            {t.hero.support}
          </motion.p>
          <motion.div
            animate={fadeInInView ? "animate" : "initial"}
            variants={fadeUpVariants}
            initial={false}
            transition={{ duration: 0.6, delay: 0.3, ease, type: "spring" }}
            className="mt-6"
          >
            <a className="keycap" href={tryHref} data-primary-action data-track="hero_cta" data-track-to="try">
              <span>{t.hero.tryCta}</span>
            </a>
          </motion.div>
          <p data-test-mode className="mt-4 text-sm font-semibold text-t1">{t.hero.peace}</p>
        </div>
        <HeroSample />
      </div>
      <p data-hero-trust className="relative z-10 container mx-auto px-4 pb-8 text-left text-sm leading-relaxed text-t2 md:px-10 md:pb-12">
        {trustBefore}<a className="inline-flex min-h-11 items-center font-semibold text-t1 underline underline-offset-4" href={trustHref}>{trustLinkLabel}</a>{trustAfter}
      </p>
    </section>
  )
}

export function ConnectionCard({ source }: { source: string }) {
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
  const copiedLabel = copied ? `Copied ${installs.find((install) => install.id === copied)?.label ?? 'the'} setup` : ''
  return (
    <div className="relative mx-auto w-full max-w-4xl" data-connection-card>
      <div className="relative overflow-hidden rounded-2xl border border-line bg-card">
        <div className="grid gap-6 p-6 text-left md:grid-cols-[minmax(0,1fr)_minmax(280px,.85fr)] md:p-8">
          <div id="join" className="flex flex-col justify-center gap-3">
            <Dropdown>
              <Button
                type="button"
                variant="primary"
                size="lg"
                className="connect-trigger min-h-12 w-full whitespace-nowrap rounded-full py-2 pl-2 pr-5 text-base font-semibold sm:w-auto"
                data-track="hero_cta"
                data-track-to="connect"
              >
                <span className="mr-3 inline-flex shrink-0"><AgentMarks /></span>
                {t.hero.primary}
                <ChevronDown aria-hidden="true" className="ml-3 h-4 w-4" />
              </Button>
              <Dropdown.Popover>
                <Dropdown.Menu aria-label="Choose an MCP client" onAction={(key) => {
                  const install = installs.find((item) => item.id === String(key))
                  if (install) {
                    const setup = `Allagio MCP setup for ${install.label}

1. Run this in your terminal to create a 24-hour agent token:
${tokenSnippet}

2. Add the server to ${install.label} with this step:
${install.snippet}

${tokenNote}`
                    void copyValue(setup, install.id)
                  }
                }}>
                  {installs.map((install) => (
                    <Dropdown.Item key={install.id} id={install.id} textValue={install.label}>
                      <div className="flex min-w-64 items-center gap-3 py-1">
                        <img src={installMarks[install.id] ?? installMarks.mcp} alt="" aria-hidden="true" className="h-5 w-5 shrink-0 object-contain" />
                        <span className="flex min-w-0 flex-col">
                          <Label>{install.label}</Label>
                          <Description>{install.id === 'claude' ? 'Copy terminal instructions' : 'Copy terminal and config instructions'}</Description>
                        </span>
                      </div>
                    </Dropdown.Item>
                  ))}
                </Dropdown.Menu>
              </Dropdown.Popover>
            </Dropdown>
            <p role="status" aria-live="polite" className="sr-only">{copiedLabel}</p>
            {copiedLabel ? <p aria-hidden="true" className="text-sm text-t2">{copiedLabel}</p> : null}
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
