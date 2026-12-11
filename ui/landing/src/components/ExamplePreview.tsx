import { exampleCopy, examplePost } from '@/home/priya-card.mjs'
import { useLocale } from '@/i18n'
import { NewsletterExample, PodcastExample, SocialExample, YouTubeExample } from '@/components/platform-frames'

function Field({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <p className="text-[11px] font-semibold uppercase tracking-wider text-t2">{label}</p>
      <p className="mt-0.5 text-sm font-semibold text-t1">{value}</p>
    </div>
  )
}

export function ExamplePreview({ surface = 'x' }: { surface?: string }) {
  const { lang } = useLocale()
  const copy = exampleCopy(lang)
  const steps = [copy.offerStep, copy.counterStep, copy.agreed, copy.approved, copy.live]
  if (surface === 'instagram' || surface === 'pinterest' || surface === 'tiktok' || surface === 'facebook' || surface === 'youtube' || surface === 'newsletter' || surface === 'podcast') {
    return (
      <div data-priya-card className="grid gap-4">
        <p data-priya-label className="inline-flex w-fit items-center rounded-full border border-line bg-s2 px-2.5 py-1 text-[13px] font-semibold text-t1">{copy.label}</p>
        {surface === 'youtube' ? <YouTubeExample /> : surface === 'newsletter' ? <NewsletterExample /> : surface === 'podcast' ? <PodcastExample /> : <SocialExample surface={surface as 'instagram' | 'facebook' | 'pinterest' | 'tiktok'} />}
      </div>
    )
  }
  return (
    <div data-priya-card className="grid gap-4">
      <p data-priya-label className="inline-flex w-fit items-center rounded-full border border-line bg-s2 px-2.5 py-1 text-[13px] font-semibold text-t1">{copy.label}</p>
      <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,0.82fr)_minmax(0,1.18fr)]">
        <article data-layout="x" className="rounded-2xl border border-line bg-s0 p-4">
          <div className="flex items-center gap-3">
            <div aria-hidden="true" className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-s2 font-display text-sm font-bold text-t1">P</div>
            <div className="min-w-0">
              <p className="truncate font-display text-base font-bold text-t1">{examplePost.author}</p>
              <p className="truncate text-sm text-t2">@{examplePost.handle}</p>
            </div>
          </div>
          <p className="mt-4 text-[17px] leading-relaxed text-t1">{examplePost.body}</p>
          <p className="mt-3 text-[13px] leading-snug text-t2">{examplePost.offerLine}</p>
        </article>
        <div data-x-negotiation className="rounded-2xl border border-line bg-s1 p-5">
          <div className="grid gap-3 sm:grid-cols-2">
            <Field label={copy.partnership} value={copy.partnershipValue} />
            <Field label={copy.terms} value={copy.termsValue} />
            <div className="sm:col-span-2">
              <p className="text-[11px] font-semibold uppercase tracking-wider text-t2">{copy.parties}</p>
              <ul className="mt-1 flex flex-wrap gap-1.5">
                {[copy.partyMaker, copy.partyPublisher].map((party) => (
                  <li key={party} className="rounded-full border border-line bg-s0 px-2.5 py-0.5 text-xs font-medium text-t1">{party}</li>
                ))}
              </ul>
            </div>
          </div>
          <div className="mt-4 border-t border-line pt-4">
            <p className="text-[11px] font-semibold uppercase tracking-wider text-t2">{copy.negotiation}</p>
            <ol className="mt-3 grid gap-2 sm:grid-cols-2">
              {steps.map((step, index) => (
                <li key={step} className="flex gap-3 text-[13px] leading-snug text-t1">
                  <span aria-hidden="true" className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full border border-line text-[10px] text-t2">{index + 1}</span>
                  <span>{step}</span>
                </li>
              ))}
            </ol>
          </div>
        </div>
      </div>
    </div>
  )
}
