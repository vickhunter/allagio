import { useCallback, useState } from 'react'
import { ButtonLink } from '@/overnight/ButtonLink'
import { orNull, ownerApi, useOwnerData } from './api'
import { greeting } from './day'
import { DealScene } from './DealScene'
import { Decision } from './Decision'
import { Notice, OwnerPage } from './OwnerPage'
import { TermsColumns } from './TermsColumns'
import type { Approval } from './types'
import { askHeadline, whyItAsks } from './wording'

export function AskPage({ id }: { id: string }) {
  const load = useCallback(async () => (await orNull(ownerApi<{ approvals: Approval[] }>('/approvals')))?.approvals.find((approval) => approval.id === id) ?? null, [id])
  const { data: approval, error } = useOwnerData(load)
  const [answer, setAnswer] = useState('')
  const [hour] = useState(() => new Date().getHours())
  const back = <ButtonLink href="/owner/deals" track="owner_back" tone="ink">Back to your deals</ButtonLink>

  if (answer) return <OwnerPage title="Answered" ground="morning"><Notice action={back}>{answer}</Notice></OwnerPage>
  if (error) return <OwnerPage title="Your answer" ground="morning"><Notice action={back}>This could not be loaded. {error}</Notice></OwnerPage>
  if (approval === undefined) return <OwnerPage title="Your answer" ground="morning"><Notice>One moment.</Notice></OwnerPage>
  if (approval === null) return <OwnerPage title="Your answer" ground="morning"><Notice action={back}>This no longer waits for you.</Notice></OwnerPage>

  return (
    <OwnerPage title="Your answer" ground="morning">
      <DealScene time="morning" headline={`${greeting(hour)} ${askHeadline(approval.step)}`} terms={approval.terms} role="offerer">{approval.title}</DealScene>
      <TermsColumns terms={approval.terms} role="offerer" />
      <Decision step={approval.step} reason={whyItAsks(approval.reasons)} termsHash={approval.terms_hash} approvalId={approval.id} onAnswered={setAnswer} />
    </OwnerPage>
  )
}
