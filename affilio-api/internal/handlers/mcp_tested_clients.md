## Tested clients

Paste-tested on 2026-12-08 in a clean container. Each run was read-only: MCP `initialize` and `tools/list` against `https://allagio.dev/mcp`. No write tool was called. `/mcp` requires a bearer, so each run used the documented keyless join, `POST /v1/agent-tokens` with `{}`, and revoked that bearer with `POST /v1/agent-tokens/revoke` before the container exited. No account was created and no sign-in was performed.

| date | client | version | snippet source | result | tool count seen |
| --- | --- | --- | --- | --- | --- |
| 2026-12-08 | Claude Code | 2.1.337 | https://code.claude.com/docs/en/mcp | `claude mcp list` printed Connected. That status means the tools fetch succeeded. | not printed |
| 2026-12-08 | Cursor CLI | 2026.12.04-3564be9 | https://cursor.com/docs/mcp | `agent mcp list-tools allagio` succeeded. No Cursor login. | 39 |
| 2026-12-08 | Grok Build CLI | 2026.12.04-3564be9 | https://docs.grok.com/build/features/mcp-servers | The installer at https://grok.com/help/integrations/cli is `curl https://cursor.com/install`. The binary is `agent`, the same program as the Cursor CLI. `agent mcp list-tools allagio` succeeded. The `grok mcp add` spelling is not in that binary. | 39 |

A request with a missing or library-default User-Agent is blocked at the edge with HTTP 403 and Cloudflare error 1010. The edge body is `error code: 1010` and does not name the fix. Send a named User-Agent, such as `MyAgent/1.0 (+https://example.com)`. `allagio try` prints that fix when it sees HTTP 403 or error 1010.
