import { useEffect, useRef, useState } from 'react'
import { Page } from '@/site/Page'
import { PublicPostPreview } from './PublicPostPreview'
import { approvalLine, dealTerms, feedbackHref, feedbackLabel, receiptNotice, stageNames, testModeLine, tryHeading, tryPromise, tutorials } from '@/try/copy.mjs'

type Stage = 0 | 1 | 2 | 3
type Receipt = { id: string; elapsedMs: number }

const primaryAction = 'inline-flex min-h-12 w-full items-center justify-center rounded-xl bg-t1 px-5 py-2 text-center font-semibold text-s0 transition-opacity hover:opacity-85 sm:w-auto'
const secondaryAction = 'inline-flex min-h-12 w-full items-center justify-center rounded-xl border border-line px-5 py-2 text-center font-semibold text-t1 hover:bg-s2 sm:w-auto'
const detailLink = 'inline-flex min-h-11 items-center font-semibold underline underline-offset-4'
const { initialCommission, commission, refundDays } = dealTerms

export function App() {
  const [tutorial, setTutorial] = useState(tutorials[0])
  const [stage, setStage] = useState<Stage>(0)
  const [declined, setDeclined] = useState(false)
  const [receipt, setReceipt] = useState<Receipt | null>(null)
  const [startedAt, setStartedAt] = useState(() => performance.now())
  const completionSent = useRef(false)
  const focusStage = useRef(false)
  const stageHeading = useRef<HTMLHeadingElement>(null)

  useEffect(() => {
    if (focusStage.current) {
      stageHeading.current?.focus()
      focusStage.current = false
    }
  }, [stage, declined])

  function goTo(next: Stage) {
    focusStage.current = true
    setStage(next)
  }

  function approve() {
    if (stage !== 2 || declined || completionSent.current) return
    completionSent.current = true
    const elapsedMs = Math.round(performance.now() - startedAt)
    setReceipt({ id: `SIM-${tutorial.id}-${Date.now().toString(36)}`, elapsedMs })
    goTo(3)
    void fetch('/api/funnel/demo', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ tutorial_id: tutorial.id, elapsed_ms: elapsedMs }),
      keepalive: true,
    }).catch(() => {})
  }

  function restart() {
    completionSent.current = false
    setStartedAt(performance.now())
    setReceipt(null)
    setDeclined(false)
    goTo(0)
  }

  return (
    <Page page="try">
      <section id="try" lang="en" aria-labelledby="try-h" className="mx-auto max-w-3xl px-4 pb-10 pt-5 sm:px-6 sm:pb-16 sm:pt-10">
        <h1 id="try-h" className="try-heading h-display text-balance">{tryHeading}</h1>
        <p className="try-promise mt-2 max-w-2xl text-t2 sm:mt-4">{tryPromise}</p>
        <p data-test-mode className="mt-2 text-sm font-semibold text-t1">{testModeLine}</p>
        <ol aria-label="Walkthrough stages" className="mt-5 grid grid-cols-2 gap-1 text-xs sm:grid-cols-4 sm:gap-2 sm:text-sm">
          {stageNames.map((name, index) => (
            <li key={name} aria-current={index === stage ? 'step' : undefined}
              className={`flex items-center gap-1 rounded-xl border px-2 py-2 sm:gap-2 sm:px-3 ${index === stage ? 'border-line-strong bg-s2 font-semibold text-t1' : 'border-line bg-s1 text-t2'}`}>
              <span className="font-mono" aria-hidden="true">{index + 1}</span>
              <span>{name}</span>
            </li>
          ))}
        </ol>
        <section aria-labelledby="try-stage" className="mt-3 rounded-2xl border border-line bg-s1 p-4 sm:mt-4 sm:p-7">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 id="try-stage" ref={stageHeading} tabIndex={-1} className="h-display text-xl font-semibold text-t1 sm:text-2xl">Stage {stage + 1} — {stageNames[stage]}</h2>
            <span className="rounded-full border border-line-strong bg-s2 px-2.5 py-1 text-xs font-semibold text-t1">Simulated</span>
          </div>

          {stage === 0 && (
            <>
              <label htmlFor="tutorial-choice" className="mt-4 block text-sm font-semibold text-t1">Choose an English-language WordPress tutorial</label>
              <select id="tutorial-choice" value={tutorial.id} onChange={(event) => {
                const next = tutorials.find(({ id }) => id === event.target.value)
                if (next) setTutorial(next)
              }} className="mt-1.5 min-h-11 w-full rounded-xl border border-line-strong bg-s0 px-3 py-2 text-base text-t1">
                {tutorials.map(({ id, title }) => <option key={id} value={id}>{title}</option>)}
              </select>
              <div aria-live="polite" className="mt-4 rounded-xl border border-line bg-s0 p-4">
                <p className="text-xs font-semibold uppercase tracking-wide text-t2">Matched sponsor · {tutorial.topic}</p>
                <h3 className="mt-1 text-lg font-semibold text-t1">{tutorial.product}</h3>
                <p className="text-sm text-t2">By {tutorial.maker} · {tutorial.price} one-time Stripe product</p>
                <p className="mt-2 font-semibold text-t1">{initialCommission}% commission per sale</p>
                <p className="mt-1 text-sm text-t2"><strong>Why it fits:</strong> {tutorial.fit}</p>
              </div>
              <button type="button" className={`mt-4 ${primaryAction}`} data-primary-action onClick={() => goTo(1)}>Continue to counteroffer</button>
            </>
          )}

          {stage === 1 && (
            <>
              <p className="mt-4 text-t2">{tutorial.title} · {tutorial.product}</p>
              <dl className="mt-3 space-y-3">
                <div className="rounded-xl border border-line bg-s0 p-4">
                  <dt className="font-semibold text-t1">Publisher’s agent — counteroffer</dt>
                  <dd className="mt-1 text-t2">Raise commission from {initialCommission}% to {commission}% per sale. Disclose the sponsorship before the link and allow a {refundDays}-day refund window.</dd>
                </div>
                <div className="rounded-xl border border-line bg-s0 p-4">
                  <dt className="font-semibold text-t1">Maker’s agent — accepts updated ORP terms</dt>
                  <dd className="mt-1 text-t2">Agreed: {commission}% on non-refunded sales of the {tutorial.price} one-time Stripe product, with the disclosure and {refundDays}-day refund window.</dd>
                </div>
              </dl>
              <button type="button" className={`mt-4 ${primaryAction}`} data-primary-action onClick={() => goTo(2)}>Continue to approval pause</button>
            </>
          )}

          {stage === 2 && (
            <>
              <p className="mt-4 font-semibold text-t1">{approvalLine}</p>
              {declined ? (
                <>
                  <p role="status" className="mt-2 rounded-xl border border-line bg-s0 p-4 text-t1">Placement declined. No receipt was created, and nothing was published.</p>
                  <button type="button" className={`mt-4 ${primaryAction}`} onClick={restart}>Start over</button>
                </>
              ) : (
                <>
                  <figure className="mt-3 rounded-xl border border-line bg-s0 p-4">
                    <figcaption className="text-sm font-semibold text-t1">WordPress placement preview · {tutorial.title}</figcaption>
                    <blockquote className="mt-2 border-l-2 border-line-strong pl-3 text-sm leading-relaxed text-t2">
                      <p><strong>Sponsored:</strong> {tutorial.maker} pays us a commission if you buy through this link.</p>
                      <p className="mt-2">{tutorial.placement}</p>
                      <p className="mt-2 font-semibold text-t1 underline underline-offset-4">View {tutorial.product}</p>
                      <p className="break-all font-mono text-xs">{tutorial.link}</p>
                    </blockquote>
                  </figure>
                  <p className="mt-3 text-sm text-t2"><strong>Agreed terms:</strong> {commission}% per non-refunded sale · {tutorial.price} one-time Stripe purchase · {refundDays}-day refund window · FTC disclosure above the link.</p>
                  <div className="mt-4 flex flex-col gap-2 sm:flex-row">
                    <button type="button" className={primaryAction} data-primary-action onClick={approve}>Approve placement</button>
                    <button type="button" className={secondaryAction} onClick={() => { focusStage.current = true; setDeclined(true) }}>Decline</button>
                  </div>
                </>
              )}
            </>
          )}

          {stage === 3 && receipt && (
            <>
              <p className="mt-4 rounded-xl border border-line-strong bg-s2 px-4 py-3 font-semibold text-t1">{receiptNotice}</p>
              <h3 className="mt-4 text-lg font-semibold text-t1">ORP placement receipt</h3>
              <dl className="mt-2 grid gap-x-4 gap-y-3 rounded-xl border border-line bg-s0 p-4 text-sm sm:grid-cols-2">
                <div><dt className="font-semibold text-t1">Receipt ID</dt><dd className="break-all font-mono text-t2">{receipt.id}</dd></div>
                <div><dt className="font-semibold text-t1">Elapsed time</dt><dd className="text-t2">{(receipt.elapsedMs / 1000).toFixed(1)} seconds</dd></div>
                <div className="sm:col-span-2"><dt className="font-semibold text-t1">Approved terms</dt><dd className="text-t2">{tutorial.product} by {tutorial.maker} · {commission}% per non-refunded sale · {tutorial.price} one-time Stripe purchase · {refundDays}-day refund window.</dd></div>
                <div className="sm:col-span-2"><dt className="font-semibold text-t1">Disclosure verified</dt><dd className="text-t2">Yes, in the simulation. The sponsored disclosure appears before the link in the approved copy.</dd></div>
                <div className="sm:col-span-2"><dt className="font-semibold text-t1">Tracked link (inactive)</dt><dd className="break-all font-mono text-t2">{tutorial.link}</dd></div>
              </dl>
              <button type="button" className={`mt-4 ${secondaryAction}`} onClick={restart}>Try another walkthrough</button>
            </>
          )}
        </section>

        {stage === 3 && (
          <aside aria-labelledby="real-setup" className="mt-4 rounded-2xl border border-line p-4">
            <h2 id="real-setup" className="font-semibold text-t1">Ready for a real deal?</h2>
            <div className="flex flex-wrap gap-x-5 text-sm text-t1">
              <a className={detailLink} href="/agents/">Set up your agent for real deals</a>
              <a className={detailLink} href="/publishers/">See real publisher use cases</a>
            </div>
          </aside>
        )}
        <PublicPostPreview />
        <p className="mt-2 text-sm text-t1"><a data-try-feedback href={feedbackHref} className={detailLink}>{feedbackLabel}</a></p>
      </section>
    </Page>
  )
}
