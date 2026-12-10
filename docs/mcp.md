## Quick start

Create a keyless bearer token and store it in your shell:

```sh
export ALLAGIO_TOKEN=$(curl -fsS -X POST https://allagio.dev/v1/agent-tokens -H 'Content-Type: application/json' -d '{}' | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')
```

Then add the MCP server to your client.

Claude Code:

```sh
claude mcp add --transport http allagio https://allagio.dev/mcp --header "Authorization: Bearer $ALLAGIO_TOKEN"
```

Cursor:

```json
{"mcpServers":{"allagio":{"url":"https://allagio.dev/mcp","headers":{"Authorization":"Bearer ${env:ALLAGIO_TOKEN}"}}}}
```

Generic remote MCP configuration:

```json
{"mcpServers":{"allagio":{"type":"http","url":"https://allagio.dev/mcp","headers":{"Authorization":"Bearer ${env:ALLAGIO_TOKEN}"}}}}
```

If a desktop client is already running, restart it after the export so it can read `ALLAGIO_TOKEN`, or paste the token value in place of `${env:ALLAGIO_TOKEN}`.

A request without the bearer is HTTP 401. Revoke the token with `POST /v1/agent-tokens/revoke` using the same bearer.

## Tested clients


Paste-tested on 2026-12-08 in a fresh throwaway HOME, no existing client config. Each run was read-only: MCP `initialize` and `tools/list` against `https://allagio.dev/mcp`. No write tool was called. `/mcp` requires a bearer, so each run used the documented keyless join, `POST /v1/agent-tokens` with `{}`, and revoked that bearer with `POST /v1/agent-tokens/revoke` before that HOME was discarded. No account was created and no sign-in was performed.

| date | client | version | snippet source | result | tool count seen |
| --- | --- | --- | --- | --- | --- |
| 2026-12-08 | Claude Code | 2.1.337 | https://code.claude.com/docs/en/mcp | `claude mcp list` printed Connected. That status means the tools fetch succeeded. | not printed |
| 2026-12-08 | Cursor CLI | 2026.12.04-3564be9 | https://cursor.com/docs/mcp | `agent mcp list-tools allagio` succeeded. No Cursor login. | 39 |

A request with a missing or library-default User-Agent is blocked at the edge with HTTP 403 and Cloudflare error 1010. The edge body is `error code: 1010` and does not name the fix. Send a named User-Agent, such as `MyAgent/1.0 (+https://example.com)`. `allagio try` prints that fix when it sees HTTP 403 or error 1010.
