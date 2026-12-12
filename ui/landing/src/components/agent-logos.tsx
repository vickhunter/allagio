import claudeMark from '@/assets/agents/claude.svg'
import cursorMark from '@/assets/agents/cursor.svg'
import mcpMark from '@/assets/agents/mcp.svg'

export const agentClients = [
  { id: 'claude', label: 'Claude Code', mark: claudeMark },
  { id: 'cursor', label: 'Cursor CLI', mark: cursorMark },
  { id: 'mcp', label: 'MCP-compatible agents', mark: mcpMark },
] as const

export function AgentMarks({ large = false }: { large?: boolean }) {
  const size = large ? 'h-8 w-8' : 'h-7 w-7'
  const image = large ? 'h-[18px] w-[18px]' : 'h-4 w-4'
  return (
    <span className="flex -space-x-2" aria-hidden="true">
      {agentClients.map((client) => (
        <span key={client.id} className={`flex ${size} items-center justify-center rounded-full border border-line bg-s0 shadow-sm`}>
          <img src={client.mark} alt="" className={`${image} object-contain`} />
        </span>
      ))}
    </span>
  )
}

export function AgentClientChips() {
  return (
    <ul className="mt-6 flex flex-wrap items-center justify-center gap-2" aria-label="Compatible agent clients">
      {agentClients.map((client) => (
        <li key={client.id} className="inline-flex min-h-11 items-center gap-2 rounded-full border border-line bg-s0 px-4 text-sm font-semibold text-t1">
          <img src={client.mark} alt="" className="h-4 w-4 object-contain" aria-hidden="true" />
          {client.label}
        </li>
      ))}
    </ul>
  )
}
