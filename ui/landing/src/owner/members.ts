export type Member = { owner_id: string; name: string; party: string; current: boolean }

export function memberName(members: Member[], ownerId?: string) {
  if (members.length < 2) return ''
  const member = members.find(({ owner_id: id }) => id === ownerId)
  return member ? member.name || member.party.replace(/^orp:/, '') : ''
}

export function connectedNews(grants: string[]) {
  const agents = [...new Set(grants)]
  if (agents.length === 0) return 'Connect your agent'
  return agents.length === 1 ? `${agents[0]} is connected` : `${agents.length} agents are connected`
}
