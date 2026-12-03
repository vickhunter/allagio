import { useEffect, useId, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { roleReturn, signInHref, useSource } from '@/lib/source'
import { PreviewStatus, barCount, codeFromStatus, fixtureBody, previewTimeoutMs, rateLimitPauseMs, readPreviewFixture, slotAfterBar } from '@/lib/preview-map.mjs'
import { adaptPreview, groupsFixtureBody, includeUnverifiedFixture, readNotifyIntent, storeNotifyIntent, type PreviewGroups, type ReadFailure, type UnverifiedProgram, type VerifiedOffer } from '@/lib/preview-groups.mjs'
import { useLocale } from '@/i18n'
import type { ErrorCopy, ShowcaseId } from '@/i18n/messages'
import { PlatformPostFrame, platformFromHostname } from '@/components/platform-frames'
import { previewView } from '@/home/preview-contract.mjs'
import { decisionMismatchCopy, previewUrlDecision, showcaseMockFromPreview } from '@/home/preview-section.mjs'

// Signed-out preview. The URL stays in the field. previewFixture skips the network.
type Phase = 'idle' | 'loading' | 'ready' | 'unread' | 'error' | 'unsupported' | 'mismatch'
type PreviewCard = NonNullable<ReturnType<typeof previewView>['card']>

const outlineClass = 'inline-flex min-h-12 w-full items-center justify-center rounded-xl border border-line-strong bg-s0 px-5 text-center font-semibold text-t1 transition-colors duration-150 hover:bg-s2 disabled:text-t1 sm:w-auto'
const barWidth = ['w-full', 'w-11/12', 'w-4/5', 'w-3/4']

function wait(ms: number) {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

function failureCopy(reason: ReadFailure, errors: Record<string, ErrorCopy>) {
  switch (reason) {
    case 'private':
      return errors['403']
    case 'unread':
      return errors['422']
    case 'empty':
      return errors['empty']
    default: {
      const unexpected: never = reason
      return unexpected
    }
  }
}

async function requestPreview(url: string, signal: AbortSignal): Promise<{ status: number; body: unknown }> {
  const timeout = new AbortController()
  const timer = setTimeout(() => timeout.abort(), previewTimeoutMs)
  const onAbort = () => timeout.abort()
  signal.addEventListener('abort', onAbort)
  try {
    const response = await fetch('/api/preview', {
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

async function loadPreview(url: string, signal: AbortSignal): Promise<PreviewGroups> {
  const search = window.location.search
  const fixture = readPreviewFixture(search)
  const includeFixture = includeUnverifiedFixture(search)
  if (fixture === '400' || fixture === '403' || fixture === '422' || fixture === '429') {
    await wait(700)
    throw new PreviewStatus(Number(fixture))
  }
  if (fixture === 'empty') {
    await wait(700)
    return adaptPreview({ title: 'Draft with no text', text: '', offer: null })
  }
  if (fixture) {
    await wait(700)
    const body = fixture === 'groups' ? groupsFixtureBody() : fixtureBody(fixture)
    const parsed = adaptPreview(body, { includeFixture: includeFixture || fixture === 'groups' || fixture === 'nomatch' })
    if (!parsed.title) throw new PreviewStatus(422)
    return parsed
  }
  const timeout = new AbortController()
  const timer = setTimeout(() => timeout.abort(), previewTimeoutMs)
  const onAbort = () => timeout.abort()
  signal.addEventListener('abort', onAbort)
  try {
    const response = await fetch('/api/preview', {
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
    if (!response.ok) throw new PreviewStatus(codeFromStatus(response.status, false))
    const parsed = adaptPreview(body, { includeFixture })
    if (parsed.readFailure) return parsed
    if (!parsed.title) throw new PreviewStatus(422)
    return parsed
  } catch (err) {
    if (err instanceof PreviewStatus) throw err
    const aborted = !!err && typeof err === 'object' && 'name' in err && err.name === 'AbortError'
    throw new PreviewStatus(codeFromStatus(0, aborted))
  } finally {
    clearTimeout(timer)
    signal.removeEventListener('abort', onAbort)
  }
}

function OfferCard({ offer, label }: { offer: VerifiedOffer; label: string }) {
  return (
    <div data-offer className="my-1 rounded-xl border-2 border-pub bg-pub-soft p-4">
      <p className="text-[13px] font-semibold text-pub">{label}</p>
      <p className="mt-1 break-words font-display text-lg font-bold text-t1">{offer.name}</p>
      <p className="mt-1 break-words text-[15px] leading-relaxed text-t1">{offer.blurb}</p>
    </div>
  )
}

function SuggestedCard({ program }: { program: UnverifiedProgram }) {
  const { t } = useLocale()
  return (
    <a href={program.program_url} data-suggested rel="noreferrer" className="mt-3 block min-h-12 min-w-0 rounded-xl border border-line bg-s0 p-4 text-t1 no-underline">
      <Badge variant="neutral">{t.preview.unverified}</Badge>
      <p className="mt-2 break-words font-display text-lg font-bold">{program.name}</p>
      <p className="mt-1 break-words text-[15px] leading-relaxed">{program.blurb}</p>
    </a>
  )
}

function PostCard({ preview, platform }: { preview: PreviewGroups; platform: ShowcaseId }) {
  const { t } = useLocale()
  const mock = showcaseMockFromPreview(preview, {
    author: t.preview.postFallback,
    handle: '',
    title: '',
    body: '',
    offer: '',
    meta: '',
  }, t.preview.closestLead)
  return (
    <article className="mt-3" aria-label={t.preview.ariaLabel}>
      <PlatformPostFrame platform={platform} mock={mock} />
    </article>
  )
}

function GroupHeading({ level, id, children }: { level: 3 | 4; id: string; children: ReactNode }) {
  const className = 'font-display text-lg font-bold'
  if (level === 3) return <h3 id={id} className={className}>{children}</h3>
  return <h4 id={id} className={className}>{children}</h4>
}

function SuggestedGroup({ id, heading, programs, level }: { id: string; heading: string; programs: UnverifiedProgram[]; level: 3 | 4 }) {
  const { t } = useLocale()
  if (!programs.length) return null
  return (
    <section aria-labelledby={id} className="mt-5">
      <GroupHeading level={level} id={id}>{heading}</GroupHeading>
      <p className="mt-1 text-[15px] leading-relaxed text-t1">{t.preview.suggestedNote}</p>
      {programs.map((program) => <SuggestedCard key={program.program_url} program={program} />)}
    </section>
  )
}

function GroupsView({ preview, approveHref, statusId, titleLevel }: { preview: PreviewGroups; approveHref: string; statusId: string; titleLevel: 2 | 3 }) {
  const { t } = useLocale()
  const at = slotAfterBar(preview.slot || '')
  const offer = preview.verified[0]
  const slotKey = (preview.slot || '') as keyof typeof t.preview.slotLabels
  const slotName = t.preview.slotLabels[slotKey] ?? t.preview.slotLabels.fallback
  const rows: ReactNode[] = []
  if (offer) {
    for (let i = 1; i <= barCount; i++) {
      rows.push(<div key={i} data-paragraph aria-hidden="true" className={`h-2.5 rounded-full bg-s2 ${barWidth[i - 1]}`} />)
      if (i === at) rows.push(<OfferCard key="offer" offer={offer} label={slotName} />)
    }
  }
  const groupLevel = titleLevel === 2 ? 3 : 4
  return (
    <div>
      {offer && (
        <section aria-labelledby={`${statusId}-verified`} className="mt-4">
          <GroupHeading level={groupLevel} id={`${statusId}-verified`}>{t.preview.verifiedHeading}</GroupHeading>
          <div className="mt-3 grid gap-2">{rows}</div>
        </section>
      )}
      <SuggestedGroup id={`${statusId}-suggested`} heading={t.preview.suggestedHeading} programs={preview.suggested} level={groupLevel} />
      {offer && <a href={approveHref} className={`${outlineClass} mt-4`}>{t.preview.approve}</a>}
    </div>
  )
}

export function PostPreview({ titleLevel = 3, channel, onDrawn, onPending }: { titleLevel?: 2 | 3; channel?: ShowcaseId; onDrawn?: (tab: ShowcaseId, card: PreviewCard | null) => void; onPending?: (tab: ShowcaseId, pending: boolean) => void }) {
  const source = useSource()
  const { t } = useLocale()
  const id = useId()
  const inputRef = useRef<HTMLInputElement>(null)
  const ticket = useRef(0)
  const flight = useRef<AbortController | null>(null)
  const [url, setUrl] = useState('')
  const [platform, setPlatform] = useState<ShowcaseId>('blog')
  const [phase, setPhase] = useState<Phase>('idle')
  const [preview, setPreview] = useState<PreviewGroups | null>(null)
  const [errorCode, setErrorCode] = useState<number | null>(null)
  const [readFailure, setReadFailure] = useState<ReadFailure | null>(null)
  const [note, setNote] = useState<'saved' | 'failed' | null>(null)
  const [notice, setNotice] = useState<string[]>([])
  const [paused, setPaused] = useState(false)
  const [pauseNonce, setPauseNonce] = useState(0)
  const [resultTab, setResultTab] = useState<ShowcaseId | null>(null)
  const showing = !channel || resultTab === channel
  const approveHref = signInHref(roleReturn('publisher'), source)
  const copy = errorCode == null ? null : t.preview.errors[String(errorCode) as keyof typeof t.preview.errors] ?? t.preview.errors['422']
  const unread = readFailure ? failureCopy(readFailure, t.preview.errors) : null
  const view = phase === 'ready' && preview ? preview.kind : phase

  useEffect(() => {
    if (!pauseNonce) return
    const timer = window.setTimeout(() => setPaused(false), rateLimitPauseMs)
    return () => window.clearTimeout(timer)
  }, [pauseNonce])

  function stopFlight() {
    ticket.current += 1
    flight.current?.abort()
    flight.current = null
  }

  function resetResult() {
    setPreview(null)
    setErrorCode(null)
    setReadFailure(null)
    setNote(null)
    setNotice([])
  }

  async function onSubmit(event: FormEvent) {
    event.preventDefault()
    if (paused || phase === 'loading') return
    const value = url.trim()
    let parsedUrl: URL | null = null
    try { parsedUrl = new URL(value) } catch { parsedUrl = null }
    if (!parsedUrl || (parsedUrl.protocol !== 'http:' && parsedUrl.protocol !== 'https:') || !parsedUrl.hostname.includes('.')) {
      stopFlight()
      resetResult()
      setResultTab(channel ?? null)
      if (channel) {
        const view = previewView(channel, 400, { code: 'invalid_url' }, t.preview.wire)
        onDrawn?.(channel, null)
        setNotice(view.lines)
        setPhase(view.kind === 'unsupported' ? 'unsupported' : 'error')
        return
      }
      setErrorCode(400)
      setPhase('error')
      return
    }
    const decision = previewUrlDecision(channel, value)
    if (decision.state === 'unsupported') {
      stopFlight()
      resetResult()
      setResultTab(channel ?? null)
      if (channel) {
        onDrawn?.(channel, null)
        const copy = t.preview.wire.errors.channel_unsupported
        setNotice([copy.message, copy.next])
      }
      setPhase('unsupported')
      return
    }
    if (decision.state === 'mismatch' && channel) {
      stopFlight()
      resetResult()
      setResultTab(channel)
      onDrawn?.(channel, null)
      const copy = decisionMismatchCopy(decision.platform, t.preview.wire)
      setNotice([copy.message, copy.next])
      setPhase('mismatch')
      return
    }
    stopFlight()
    const detected = decision.platform === 'x' || decision.platform === 'youtube' ? decision.platform : platformFromHostname(parsedUrl.hostname)
    setPlatform(channel || detected)
    setResultTab(channel ?? null)
    const mine = ticket.current
    const controller = new AbortController()
    flight.current = controller
    resetResult()
    setPhase('loading')
    if (channel) {
      onPending?.(channel, true)
      try {
        const result = await requestPreview(value, controller.signal)
        if (ticket.current !== mine) return
        const view = previewView(channel, result.status, result.body, t.preview.wire)
        if (view.kind === 'card' && view.card) {
          onDrawn?.(channel, view.card)
          setPhase('ready')
          return
        }
        onDrawn?.(channel, null)
        setNotice(view.lines)
        setPhase(view.kind === 'unsupported' ? 'unsupported' : view.kind === 'mismatch' ? 'mismatch' : 'error')
        if (view.code === 'rate_limited') {
          setPaused(true)
          setPauseNonce((n) => n + 1)
        }
      } finally {
        if (ticket.current === mine) onPending?.(channel, false)
      }
      return
    }
    try {
      const result = await loadPreview(value, controller.signal)
      if (ticket.current !== mine) return
      setPreview(result)
      if (result.readFailure) {
        setReadFailure(result.readFailure)
        setPhase('unread')
        return
      }
      setPhase('ready')
    } catch (err) {
      if (ticket.current !== mine) return
      const code = err instanceof PreviewStatus ? err.code : 422
      if (code === 403 || code === 422) {
        setReadFailure(code === 403 ? 'private' : 'unread')
        setPhase('unread')
        return
      }
      setErrorCode(code)
      setPhase('error')
      if (code === 429) {
        setPaused(true)
        setPauseNonce((n) => n + 1)
      }
    }
  }

  function tryAnother() {
    stopFlight()
    resetResult()
    setPhase('idle')
    inputRef.current?.focus()
  }

  function notify() {
    // TODO: no notify endpoint exists. Keep the intent in this browser until one does.
    try {
      const before = readNotifyIntent(window.localStorage)
      const after = storeNotifyIntent(window.localStorage)
      if (JSON.stringify(before) !== JSON.stringify(after)) setNote('saved')
    } catch {
      setNote('failed')
    }
  }

  return (
    <div data-post-preview data-preview-state={view} className="min-w-0 max-w-full rounded-2xl border border-line bg-s1 p-5">
      <form noValidate onSubmit={onSubmit} className="grid gap-3">
        <label htmlFor={id} className="scroll-mt-24 text-[15px] font-semibold text-t1">{t.preview.label}</label>
        <Input
          id={id}
          ref={inputRef}
          type="url"
          inputMode="url"
          name="post-url"
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          value={url}
          placeholder={t.preview.placeholder}
          aria-invalid={errorCode === 400}
          aria-describedby={`${id}-public ${id}-status`}
          onChange={(event) => setUrl(event.target.value)}
          className="min-h-12 min-w-0 bg-s0"
        />
        <p id={`${id}-public`} className="text-[13px] leading-relaxed text-t2">{t.preview.publicNote}</p>
        <button type="submit" disabled={phase === 'loading' || paused} aria-busy={phase === 'loading'} className={outlineClass}>{t.preview.submit}</button>
      </form>
      <div id={`${id}-status`} role="status" aria-live="polite" aria-atomic="true" aria-busy={phase === 'loading'} className="mt-4 break-words text-[15px] leading-relaxed text-t1 empty:mt-0">
        {showing && phase === 'loading' && <p>{t.preview.loading}</p>}
        {showing && channel && phase !== 'loading' && phase !== 'ready' && notice.length > 0 && (
          <div data-unsupported={phase === 'unsupported' ? 'true' : undefined} data-url-mismatch={phase === 'mismatch' ? 'true' : undefined} data-channel-mismatch={phase === 'mismatch' ? 'true' : undefined} data-preview-issue={phase === 'error' ? 'true' : undefined}>
            {notice.map((line, index) => <p key={`${index}-${line}`} className={index ? 'mt-1' : undefined}>{line}</p>)}
          </div>
        )}
        {showing && !channel && phase === 'unsupported' && (
          <div data-unsupported>
            <p>{t.showcase.unsupported}</p>
            <p className="mt-1">{t.showcase.unsupportedNext}</p>
          </div>
        )}
        {showing && !channel && phase === 'error' && copy && (
          <div>
            <p>{copy.message}</p>
            <p className="mt-1">{copy.next}</p>
            {errorCode !== 429 && <button type="button" onClick={tryAnother} className={`${outlineClass} mt-4`}>{t.preview.tryAnother}</button>}
          </div>
        )}
        {showing && phase === 'unread' && unread && (
          <div data-read-failure={readFailure}>
            <p>{unread.message}</p>
            <p className="mt-1">{unread.next}</p>
            <button type="button" onClick={tryAnother} className={`${outlineClass} mt-4`}>{t.preview.tryAnother}</button>
          </div>
        )}
        {showing && phase === 'ready' && preview && !channel && <PostCard preview={preview} platform={platform} />}
        {showing && phase === 'ready' && preview?.kind === 'groups' && <GroupsView preview={preview} approveHref={approveHref} statusId={id} titleLevel={titleLevel} />}
        {showing && phase === 'ready' && preview?.kind === 'closest' && (
          <div>
            <p className="mt-3">{t.preview.closestLead}</p>
            <SuggestedGroup id={`${id}-closest`} heading={t.preview.closestHeading} programs={preview.closest} level={titleLevel === 2 ? 3 : 4} />
            <button type="button" onClick={notify} className={`${outlineClass} mt-4`}>{t.preview.notify}</button>
            {note === 'saved' && <p className="mt-2">{t.preview.saved}</p>}
            {note === 'failed' && <p className="mt-2">{t.preview.saveFailed}</p>}
            <button type="button" onClick={tryAnother} className={`${outlineClass} mt-4`}>{t.preview.tryAnother}</button>
          </div>
        )}
      </div>
    </div>
  )
}
