import { useCallback, useState } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { orNull, ownerApi, useOwnerData } from './api'
import { AskDetails } from './AskDetails'
import { greeting } from './day'
import { DealScene } from './DealScene'
import { Decision } from './Decision'
import { Moment } from './Moment'
import { Notice, OwnerPage } from './OwnerPage'
import { RequestAsk } from './RequestAsk'
import { sidesOf, sidesOfUnsent, type Sides } from './sides'
import { SpacePreview } from './SpacePreview'
import { noun, textOfAsked } from './spaces'
import { TermsColumns } from './TermsColumns'
import type { Approval, DealDetail } from './types'
import { askHeadline } from './wording'

const withTerms: Approval['kind'][] = ['deal', 'proposal', 'counter', 'offer']

type LoadedAsk = { approval: Approval; sides: Sides }

async function loadAsk(id: string, ownerId?: string): Promise<LoadedAsk | null> {
  const waiting = await ownerApi<{ approvals: Approval[] }>('/approvals')
  const approval = waiting.approvals.find((candidate) => candidate.id === id && (!ownerId || candidate.owner_id === ownerId))
  if (!approval) return null
  const found = approval.kind === 'counter' && approval.deal_id ? await orNull(ownerApi<{ deal: DealDetail }>(`/deals/${encodeURIComponent(approval.deal_id)}`)) : null
  return { approval, sides: found ? sidesOf(found.deal) : sidesOfUnsent(approval) }
}

function SpaceScene({ terms = {} }: { terms: Approval['terms'] }) {
  const text = textOfAsked(terms)
  return <Moment headline={`Your agent wants to list your ${noun(text.kind)}.`} text="Nobody sees it until you say yes. This is everything it wrote." aside={<SpacePreview text={text} address={text.url} />} />
}

export function AskPage({ id, ownerId }: { id: string; ownerId?: string }) {
  const { data, error } = useOwnerData(useCallback(() => loadAsk(id, ownerId), [id, ownerId]))
  const [answer, setAnswer] = useState('')
  const [hour] = useState(() => new Date().getHours())
  const back = <ButtonLink href="/owner/deals" track="owner_back" tone="ink">Back to your deals</ButtonLink>

  if (answer) return <OwnerPage title="Answered" ground="morning"><Notice action={back}>{answer}</Notice></OwnerPage>
  if (error) return <OwnerPage title="Your answer" ground="morning"><Notice action={back}>This could not be loaded. {error}</Notice></OwnerPage>
  if (data === undefined) return <OwnerPage title="Your answer" ground="morning"><Notice>One moment.</Notice></OwnerPage>
  if (data === null) return <OwnerPage title="Your answer" ground="morning"><Notice action={back}>This no longer waits for you.</Notice></OwnerPage>

  const { approval, sides } = data
  const headline = `${greeting(hour)} ${askHeadline(approval.step)}`
  return (
    <OwnerPage title="Your answer" ground="morning" ownerId={approval.owner_id}>
      {approval.kind === 'space' && <SpaceScene terms={approval.terms} />}
      {approval.kind === 'request' && <RequestAsk title={approval.title} facts={approval.terms ?? {}} />}
      {!withTerms.includes(approval.kind) && approval.kind !== 'space' && approval.kind !== 'request' && (
        <>
          <Notice action={<p>{approval.title}</p>}>{headline}</Notice>
          <AskDetails facts={approval.terms ?? {}} />
        </>
      )}
      {withTerms.includes(approval.kind) && (
        <>
          <DealScene time="morning" headline={headline} terms={approval.terms} sides={sides}>{approval.title}</DealScene>
          <TermsColumns terms={approval.terms} sides={sides} />
        </>
      )}
      <Decision approval={approval} onAnswered={setAnswer} />
    </OwnerPage>
  )
}
