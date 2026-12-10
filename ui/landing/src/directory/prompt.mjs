import { publicOrigin } from '../agents/public-origin.mjs'
import { joinCommand } from '../agents/facts.mjs'

// The line an agent can run, plus the install command proven on /agents.
export const installUrl = `${publicOrigin()}/mcp`
export const installLead = 'claude mcp add --transport http allagio '
export const installHeader = ' --header "Authorization: Bearer $ALLAGIO_TOKEN"'
export const installCommand = installLead + installUrl + installHeader
const tokenLead = 'First create a 24-hour agent token:\n'
const installLeadText = '\nThen add the MCP server:\n'
export const agentPrompt = 'Add my site or newsletter to the Allagio directory.\n' + tokenLead + joinCommand + installLeadText + installCommand
export const makerPrompt = 'Add my product to the Allagio directory.\n' + tokenLead + joinCommand + installLeadText + installCommand
