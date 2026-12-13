// Interface for the landing. Import these two strings. Do not copy them.
// import { claudeConnectLine, cursorConnectLine } from './agents/connect-lines.mjs'
//
// Each string is one pasteable shell line. It mints a bearer with the existing
// keyless POST /v1/agent-tokens and hands that bearer to the client's own MCP
// add. There is no export command and no token value in the string.

const origin = 'https://allagio.dev'
const join = `curl -fsS -X POST ${origin}/v1/agent-tokens -H 'Content-Type: application/json' -d '{}'`
const readToken = `python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])'`

// Claude Code: https://code.claude.com/docs/en/mcp
// `claude mcp add --transport http <name> <url> --header "Authorization: Bearer <token>"`
// `claude mcp list` prints Connected when tools/list succeeds. It does not print
// the tool names, so the same line then requests tools/list and prints that JSON.
export const claudeConnectLine = `set -o pipefail; token=$(${join} | ${readToken}) && claude mcp add --transport http allagio ${origin}/mcp --header "Authorization: Bearer $token" && claude mcp list && curl -fsS -X POST ${origin}/mcp -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'`

// Cursor CLI: `agent mcp add` registers a local command. A remote HTTP server
// is the documented ~/.cursor/mcp.json url entry. The header uses the documented
// ${env:ALLAGIO_TOKEN} interpolation. The line passes the bearer only to the
// agent process, then `agent mcp enable` and `agent mcp list-tools`.
// https://cursor.com/docs/mcp
export const cursorConnectLine = `set -o pipefail; token=$(${join} | ${readToken}) && mkdir -p "$HOME/.cursor" && printf '%s\\n' '{"mcpServers":{"allagio":{"url":"${origin}/mcp","headers":{"Authorization":"Bearer \${env:ALLAGIO_TOKEN}"}}}}' > "$HOME/.cursor/mcp.json" && ALLAGIO_TOKEN="$token" agent mcp enable allagio && ALLAGIO_TOKEN="$token" agent mcp list-tools allagio`
