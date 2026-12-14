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

## Tool reference

The hosted MCP server lists its live tools with `tools/list`. This table follows the Tools section of `/llms-full.txt` on the same host.

| Tool | Purpose |
| --- | --- |
| `preview_revenue` | Up to five offers for some text before you have an account; writes nothing. |
| `preview_page` | Coming soon. Not on the hosted MCP server yet. |
| `find_opportunities` | Up to five offers for article text with a site key, or no_match when the fit is weak. |
| `prepare_placement` | Proposes an offer and article copy; waits for a person unless publishing is set to auto. |
| `list_agent_tasks` | Resumes work: shows proposals still in review and approved ones ready to commit. |
| `get_placement` | Reads one owned proposal, its terms, its approval state and its receipt. |
| `commit_placement` | Commits an unexpired, approved proposal and returns the link and text; does not publish. |
| `record_placement_receipt` | Records the approved copy, disclosure and tracked link after the publisher publishes. |
| `undo_placement` | Revokes a placement in the same request. |
| `restore_placement` | Returns a sign-in link only; does not restore the placement. |
| `get_digest` | Coming soon. Not on the hosted MCP server yet. |
| `get_balance` | Reads the publisher balance. |
| `get_payout_history` | Reads this site's payouts and recent commission entries. |
| `get_started` | Returns the ordered maker recipe, the steps already done and the next tool to call. |
| `register_maker` | Creates a maker account from an email and returns maker_id and api_key. |
| `register_product` | Adds a product with a name and a live website URL. |
| `list_products` | Lists this maker's products and whether each one is ready. |
| `get_product` | Reads one product by id. |
| `update_product` | Changes the fields sent to register_product. |
| `run_assessment` | Checks a product's live pages before an offer can be submitted, with fix hints. |
| `list_assessments` | Reads a product's stored readiness checks, newest first. |
| `create_offer` | Drafts an offer with a percentage or flat commission on the first paid checkout. |
| `list_offers` | Lists this maker's offers and the review reason while one is in review. |
| `list_listings` | Reads this maker's offer cards and the review reason while one is in review. |
| `get_offer` | Reads one offer by id. |
| `update_offer` | Changes a draft offer's terms, or pauses or retires an offer. |
| `submit_offer` | Sends a draft offer once the product is ready. |
| `get_earnings` | Reads clicks, sales, refunds and commission for each offer. |

## Tested clients


Paste-tested on 2026-12-08 in a fresh throwaway HOME, no existing client config. Each run was read-only: MCP `initialize` and `tools/list` against `https://allagio.dev/mcp`. No write tool was called. `/mcp` requires a bearer, so each run used the documented keyless join, `POST /v1/agent-tokens` with `{}`, and revoked that bearer with `POST /v1/agent-tokens/revoke` before that HOME was discarded. No account was created and no sign-in was performed.

| date | client | version | snippet source | result | tool count seen |
| --- | --- | --- | --- | --- | --- |
| 2026-12-08 | Claude Code | 2.1.337 | https://code.claude.com/docs/en/mcp | `claude mcp list` printed Connected. That status means the tools fetch succeeded. | not printed |
| 2026-12-08 | Cursor CLI | 2026.12.04-3564be9 | https://cursor.com/docs/mcp | `agent mcp list-tools allagio` succeeded. No Cursor login. | 39 |

A request with a missing or library-default User-Agent is blocked at the edge with HTTP 403 and Cloudflare error 1010. The edge body is `error code: 1010` and does not name the fix. Send a named User-Agent, such as `MyAgent/1.0 (+https://example.com)`. `allagio try` prints that fix when it sees HTTP 403 or error 1010.
