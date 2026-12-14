import { useRef, useState, type FormEvent } from 'react'
import { PastedPreviewCard, XCardSkeleton, XPostCard } from '@/components/platform-frames'
import { previewView } from '@/home/preview-contract.mjs'
import { previewUrlDecision } from '@/home/preview-section.mjs'
import { useLocale } from '@/i18n'
import { previewTimeoutMs } from '@/lib/preview-map.mjs'
import { Page } from '@/site/Page'
import { launchRefFrom } from '@/lib/launch-ref.mjs'
import { publicApplyUrl } from '@/try/apply-url.mjs'
import { exampleOfferFor, exampleOfferNote } from '@/try/public-info-offers.mjs'
import {
  chipGroupLabel,
  detailsBody,
  detailsSummary,
  emptyNext,
  feedbackHref,
  feedbackLabel,
  loadingLine,
  loadingNext,
  noOfferLine,
  noOfferNext,
  pasteLabel,
  pastePlaceholder,
  setupLinkLabel,
  submitLabel,
  testModeLine,
  tryHeading,
  tryPosts,
  tryPromise,
} from '@/try/copy.mjs'

type Phase = 'idle' | 'loading' | 'card' | 'error'
type Card = NonNullable<ReturnType<typeof previewView>['card']>

function tabFor(url: string) {
  const decision = previewUrlDecision(undefined, url)
  if (decision.platform === 'x' || decision.platform === 'youtube') return decision.platform
  return 'blog'
}

async function requestPreview(url: string, signal: AbortSignal) {
  const timeout = new AbortController()
  const timer = setTimeout(() => timeout.abort(), previewTimeoutMs)
  const onAbort = () => timeout.abort()
  signal.addEventListener('abort', onAbort)
  try {
    const ref = typeof window === 'undefined' ? '' : launchRefFrom(window.location.search)
    const response = await fetch(ref ? `/api/preview?ref=${encodeURIComponent(ref)}` : '/api/preview', {
      method: 'POST',
      headers: { 'content-type': 'application/json', accept: 'application/json' },
      body: JSON.stringify({ url }),
      cache: 'no-store',
      signal: timeout.signal,
    })
    const raw = await response.text()
    let body: unknown = null
    if (raw) {
      try { body = JSON.parse(raw) } catch { body = null }
    }
    return { status: response.status, body }
  } catch {
    return { status: 500, body: { code: 'preview_failed', error: 'preview failed' } }
  } finally {
    clearTimeout(timer)
    signal.removeEventListener('abort', onAbort)
  }
}

export function App() {
  const { t } = useLocale()
  const inputRef = useRef<HTMLInputElement>(null)
  const flight = useRef<AbortController | null>(null)
  const ticket = useRef(0)
  const [url, setUrl] = useState('')
  const [picked, setPicked] = useState('')
  const [phase, setPhase] = useState<Phase>('idle')
  const [notice, setNotice] = useState<string[]>([])
  const [card, setCard] = useState<Card | null>(null)

  async function run(value: string) {
    const next = value.trim()
    setUrl(next)
    setPicked(tryPosts.some((post) => post.url === next) ? next : '')
    let parsed: URL | null = null
    try { parsed = new URL(next) } catch { parsed = null }
    if (!parsed || (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') || !parsed.hostname.includes('.')) {
      ticket.current += 1
      flight.current?.abort()
      const view = previewView('blog', 400, { code: 'invalid_url' }, t.preview.wire)
      setCard(null)
      setNotice(view.lines)
      setPhase('error')
      return
    }
    ticket.current += 1
    const mine = ticket.current
    flight.current?.abort()
    const controller = new AbortController()
    flight.current = controller
    setCard(null)
    setNotice([])
    setPhase('loading')
    const tab = tabFor(next)
    const result = await requestPreview(next, controller.signal)
    if (ticket.current !== mine) return
    const view = previewView(tab, result.status, result.body, t.preview.wire)
    if (view.kind === 'card' && view.card) {
      const offer = view.card.offer
      const cleaned = offer ? { ...offer, applyUrl: publicApplyUrl(offer.applyUrl) } : exampleOfferFor(next)
      setCard({ ...view.card, offer: cleaned })
      setNotice([])
      setPhase('card')
      return
    }
    setCard(null)
    setNotice(view.lines.length ? view.lines : [t.preview.wire.errors.unreadable.message, t.preview.wire.errors.unreadable.next])
    setPhase('error')
  }

  function onSubmit(event: FormEvent) {
    event.preventDefault()
    void run(url)
  }

  const offer = card?.offer
  return (
    <Page page="try">
      <section id="try" aria-labelledby="try-h" data-try-state={phase} className="mx-auto max-w-3xl px-4 pb-8 pt-3 sm:px-5 sm:pb-16 sm:pt-10 md:pt-16">
        <h1 id="try-h" className="try-heading h-display text-balance">{tryHeading}</h1>
        <p className="try-promise mt-2 max-w-xl text-t2 sm:mt-4">{tryPromise}</p>
        <p data-test-mode className="mt-2 text-sm font-semibold text-t1 sm:mt-3">{testModeLine}</p>
        <form noValidate onSubmit={onSubmit} className="mt-3 sm:mt-8">
          <div role="group" aria-label={chipGroupLabel} className="try-chips flex flex-wrap gap-1.5 sm:gap-2">
            {tryPosts.map((post) => {
              const selected = picked === post.url
              return (
                <button
                  key={post.id}
                  type="button"
                  data-try-chip={post.id}
                  aria-pressed={selected}
                  onClick={() => { void run(post.url) }}
                  className={`inline-flex min-h-11 max-w-full flex-col items-start justify-center rounded-full border px-4 py-1.5 text-left transition-colors ${selected ? 'border-maker-brand bg-maker-soft text-t1' : 'border-line bg-s1 text-t1 hover:bg-s2'}`}
                >
                  <span className="text-sm font-semibold">{post.label}</span>
                  <span className="text-[13px] leading-4 text-t2">{post.hint}</span>
                </button>
              )
            })}
          </div>
          <label htmlFor="try-url" className="mt-3 block text-[15px] font-semibold text-t1 sm:mt-5">{pasteLabel}</label>
          <input
            id="try-url"
            ref={inputRef}
            autoFocus
            type="url"
            inputMode="url"
            name="post-url"
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            value={url}
            placeholder={pastePlaceholder}
            aria-describedby="try-status"
            onChange={(event) => setUrl(event.target.value)}
            className="mt-2 min-h-12 w-full rounded-xl border border-line bg-s0 px-3 text-base text-t1 outline-none focus-visible:border-maker-brand focus-visible:ring-2 focus-visible:ring-maker-brand/40"
          />
          <button type="submit" data-primary-action disabled={phase === 'loading'} aria-busy={phase === 'loading'} className="mt-3 inline-flex min-h-12 w-full items-center justify-center rounded-xl bg-t1 px-5 text-base font-semibold text-s0 transition-colors hover:bg-[rgb(60_66_55)] disabled:opacity-70 sm:w-auto">
            {submitLabel}
          </button>
        </form>
        <div id="try-status" role="status" aria-live="polite" aria-atomic="true" aria-busy={phase === 'loading'} className="try-status mt-3 text-[15px] leading-snug text-t1 sm:mt-6 sm:leading-relaxed">
          {phase === 'idle' && <p data-try-next>{emptyNext}</p>}
          {phase === 'loading' && (
            <div>
              <p>{loadingLine}</p>
              <p data-try-next className="mt-1">{loadingNext}</p>
            </div>
          )}
          {phase === 'error' && (
            <div data-try-issue>
              {notice.map((line, index) => <p key={`${index}-${line}`} data-try-next={index === notice.length - 1 ? true : undefined} className={index ? 'mt-1' : undefined}>{line}</p>)}
            </div>
          )}
          {phase === 'card' && !offer && (
            <div data-try-empty-offer>
              <p>{noOfferLine}</p>
              <p data-try-next className="mt-1">{noOfferNext}</p>
            </div>
          )}
          {phase === 'card' && offer?.publicInfo ? <p data-try-public-info className="mt-2 text-sm text-t2">{exampleOfferNote}</p> : null}
        </div>
        <div className="try-result mt-2 sm:mt-4" aria-busy={phase === 'loading' || undefined}>
          {phase === 'loading' && tabFor(url) === 'x' ? <XCardSkeleton /> : null}
          {phase === 'card' && card ? (
            <div className="try-reveal" data-try-card>
              {card.channel === 'x'
                ? <XPostCard card={card} showLabelledOffer={false} />
                : <PastedPreviewCard card={card} showLabelledOffer={false} />}
              {offer ? (
                <details className="mt-4 rounded-2xl border border-line bg-s1 p-4">
                  <summary className="cursor-pointer text-[15px] font-semibold">{detailsSummary}</summary>
                  <p className="mt-2 text-[15px] leading-relaxed text-t2">{detailsBody}</p>
                  <p className="mt-2"><a className="inline-flex min-h-11 items-center font-semibold underline underline-offset-4" href="/landing-v9/agents/">{setupLinkLabel}</a></p>
                </details>
              ) : null}
            </div>
          ) : null}
        </div>
        <p className="mt-3 sm:mt-6">
          <a data-try-feedback href={feedbackHref} className="inline-flex min-h-11 items-center text-[15px] font-semibold underline underline-offset-4">{feedbackLabel}</a>
        </p>
      </section>
    </Page>
  )
}
