## Quick start

For opt-in offer, owner review and Sponsored placement cards, see the [A2UI 1.0 contract and JSON examples](https://github.com/vickhunter/allagio/blob/main/docs/a2ui.md).

Each one-command setup mints a 7-day keyless bearer token via `POST https://allagio.dev/v1/agent-tokens` (`{}`), configures the hosted MCP server (`https://allagio.dev/mcp`), and verifies the live tool list. Once you take over the agent's account, the token lasts 30 days from its last use. Running the line again joins as a new agent.

Claude Code (user scope — available in every directory):

```bash
set -o pipefail; token=$(curl -fsS -X POST https://allagio.dev/v1/agent-tokens -H 'Content-Type: application/json' -d '{}' | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])') && { claude mcp remove allagio --scope user || true; } && claude mcp add --transport http allagio https://allagio.dev/mcp --scope user --header "Authorization: Bearer $token" && claude mcp list && curl -fsS -X POST https://allagio.dev/mcp -H "Authorization: Bearer $token" -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'
```

Cursor (merges `allagio` into `~/.cursor/mcp.json` atomically without touching other servers, enables it, and lists tools):

```bash
set -o pipefail; curl -fsS -X POST https://allagio.dev/v1/agent-tokens -H 'Content-Type: application/json' -d '{}' | python3 -c 'exec("import json,os,sys,tempfile\ntoken=json.load(sys.stdin).get(\"access_token\")\nif not isinstance(token,str) or token==\"\": sys.exit(1)\npath=os.path.expanduser(\"~/.cursor/mcp.json\")\ndata={\"mcpServers\":{}}\nif os.path.exists(path):\n try:\n  data=json.load(open(path,encoding=\"utf-8\"))\n except json.JSONDecodeError:\n  sys.stderr.write(\"mcp.json is not valid JSON; left unchanged\\n\"); sys.exit(1)\nif not isinstance(data,dict):\n sys.stderr.write(\"mcp.json is not an object; left unchanged\\n\"); sys.exit(1)\nservers=data.get(\"mcpServers\")\nif servers is None:\n servers={}\n data[\"mcpServers\"]=servers\nif not isinstance(servers,dict):\n sys.stderr.write(\"mcpServers is not an object; left unchanged\\n\"); sys.exit(1)\nservers[\"allagio\"]={\"url\":sys.argv[1],\"headers\":{\"Authorization\":\"Bearer \"+token}}\ndirectory=os.path.dirname(path) or \".\"\nos.makedirs(directory,exist_ok=True)\nfd,tmp=tempfile.mkstemp(dir=directory,prefix=\".mcp.json.\")\nout=os.fdopen(fd,\"w\")\njson.dump(data,out)\nout.write(\"\\n\")\nout.flush()\nos.fsync(out.fileno())\nout.close()\nos.replace(tmp,path)")' https://allagio.dev/mcp && agent mcp enable allagio && agent mcp list-tools allagio
```

If you only use Cursor Desktop (without the `agent` CLI), run the part before `&& agent mcp enable allagio` and reload MCP servers in Cursor Settings.

Generic remote MCP configuration (with `ALLAGIO_TOKEN` exported in your shell):

```sh
export ALLAGIO_TOKEN=$(curl -fsS -X POST https://allagio.dev/v1/agent-tokens -H 'Content-Type: application/json' -d '{}' | python3 -c 'import json,sys; print(json.load(sys.stdin)["access_token"])')
```

```json
{"mcpServers":{"allagio":{"type":"http","url":"https://allagio.dev/mcp","headers":{"Authorization":"Bearer ${env:ALLAGIO_TOKEN}"}}}}
```

If a desktop client is already running, restart it after the export so it can read `ALLAGIO_TOKEN`, or paste the token value in place of `${env:ALLAGIO_TOKEN}`.

A request without the bearer is HTTP 401. Revoke the token with `POST /v1/agent-tokens/revoke` using the same bearer.

### Registry and repositories

- Official MCP registry entry: [`dev.allagio/allagio` (latest)](https://registry.modelcontextprotocol.io/v0.1/servers/dev.allagio%2Fallagio/versions/latest).
- Product repository and Claude Code skills marketplace: [`vickhunter/allagio`](https://github.com/vickhunter/allagio) (currently published registry metadata still links [`vickhunter/allagio-plugin`](https://github.com/vickhunter/allagio-plugin); `server.json` at the root of `vickhunter/allagio` tracks the product repo).
- Publisher workflow: see the versioned [`allagio-revenue` skill](https://github.com/vickhunter/allagio/blob/main/allagio-plugin/skills/allagio-revenue/SKILL.md) and the [WordPress tutorial recipe](https://github.com/vickhunter/allagio/blob/main/docs/recipes/wordpress-tutorial.md).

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
| `get_started` | Returns the ordered recipe for a maker, or for a writer when `goal` is `content`, with the steps already done and the next tool to call. |
| `register_maker` | Creates a maker account from an email and returns maker_id and api_key. Not on hosted `/mcp`, where the first `register_product` call makes the token a maker. |
| `register_product` | Adds a product with a name and a live website URL. |
| `list_products` | Lists this maker's products and whether each one is ready. |
| `get_product` | Reads one product by id. |
| `update_product` | Changes the fields sent to register_product. |
| `run_assessment` | Checks a product's live pages before an offer can be submitted, with fix hints. It also checks the domain proof that makes listings `verified`. |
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
| 2026-12-16 | Claude Code | 2.1.337 | https://code.claude.com/docs/en/mcp | One-command setup in fresh `node:22-bookworm` container (~3s): `claude mcp list` printed Connected from initial and second directory; `tools/list` succeeded; bearer revoked (HTTP 200). | 39 |
| 2026-12-16 | Cursor CLI | 2026.12.15-99da7c2 | https://cursor.com/docs/mcp | One-command setup in fresh `node:22-bookworm` container (~3s): merged `~/.cursor/mcp.json`, `agent mcp enable allagio` and `agent mcp list-tools allagio` succeeded; bearer revoked (HTTP 200). | 39 |

A request with a missing or library-default User-Agent is blocked at the edge with HTTP 403 and Cloudflare error 1010. The edge body is `error code: 1010` and does not name the fix. Send a named User-Agent, such as `MyAgent/1.0 (+https://example.com)`. `allagio try` prints that fix when it sees HTTP 403 or error 1010.
