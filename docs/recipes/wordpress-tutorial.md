# WordPress tutorial recipe: one article, one sponsor, approved first

This recipe walks a developer publisher through matching one existing WordPress tutorial with one relevant SaaS or devtool sponsor, reviewing the exact copy and disclosure, and inserting one tracked placement. Nothing publishes automatically and no money moves in test mode.

## Prerequisites

- An existing WordPress tutorial with steady reader traffic and admin access.
- The Allagio WordPress plugin from this repository (`allagio-wp/`). Copy `allagio-wp/` into `wp-content/plugins/affilio-wp/` (or upload the packaged plugin ZIP from a release build) and activate **Allagio** in WordPress Admin.
- Claude Code or Cursor connected to the hosted Allagio MCP server (`https://allagio.dev/mcp`) using the one-command setup in [docs/mcp.md](../mcp.md).
- Optional: the versioned `allagio-revenue` (`v0.3.0`) skill from [`allagio-plugin/skills/allagio-revenue/SKILL.md`](../../allagio-plugin/skills/allagio-revenue/SKILL.md).

## 1. Connect the WordPress plugin

1. In WordPress Admin, open **Allagio → Settings** (menu slug `affilio`).
2. Click **Connect and find opportunities**.
   - No posts are uploaded before you click this button.
   - The plugin registers the site with a local installation credential and schedules post analysis in batches of 10.
   - Manual API keys remain available in the settings accordion if you already have a site key.
3. If you also want to approve agent-prepared placements from the hosted owner workspace, link the installed site from the **Distribution** screen using the ten-minute owner confirmation link.

## 2. Preview one sponsor with your agent (test mode)

Paste this prompt into Claude Code or Cursor with the `allagio` MCP server connected:

```text
Use the allagio MCP server (skill: allagio-revenue v0.3.0) in test mode on the tutorial below.
1. Call preview_revenue with the tutorial text and return at most one relevant devtool/SaaS sponsor, or no_match if none genuinely fits.
2. If there is a strong match, draft one disclosed placement (<=140 characters, no invented claims) and list the offer's commission, attribution window, and refund hold.
3. Stop and wait for my approval. Do not call prepare_placement, commit_placement, or publish anything.

Tutorial URL: <https://your-blog.example/your-tutorial>
Tutorial text:
<paste tutorial text or point to the local draft>
```

Accept `no_match` when no offer genuinely helps the reader of that tutorial.

## 3. Review terms and approve before anything goes live

Before inserting anything into the post, confirm every item below:

- **One sponsor per post:** Allagio enforces a single placement block per post.
- **Claims:** Copy is at most 140 characters and makes only claims backed by the offer card.
- **Disclosure:** One clear sponsorship disclosure per post (the plugin skips adding a duplicate if the post already discloses).
- **Link attributes:** The tracked link uses your site's `/go/<placement_id>` redirect with `rel="nofollow sponsored"`.
- **Commercial terms:** Commission type (`percentage` or `flat` on first paid checkout), attribution window, and refund hold match what you expect.

If your agent prepared a proposal via `prepare_placement`, approve it from the returned `/owner/placements/{id}` URL. Once approved, the agent calls `commit_placement` once to get the tracked link and approved text.

## 4. Insert in WordPress and record the receipt

1. Open the tutorial in the WordPress block editor (Gutenberg) and open the **Allagio** sidebar.
2. Run **Analyze** (or open the approved recommendation from the Dashboard / Distribution screen).
3. Review the preview, choose the insertion position, and click **Approve & Insert**.
   - The plugin inserts a Gutenberg paragraph block (`affilio-placement-<placement_id>`) with `rel="nofollow sponsored"` and one disclosure block (`affilio-disclosure-<placement_id>`).
4. If you are tracking the deal through the agent MCP flow, have your agent call `record_placement_receipt` with the live HTTPS tutorial URL, exact published text, and evidence reference.

## 5. Verify the live post — and roll back cleanly if needed

1. Open the published tutorial in a private browser window and check:
   - The copy matches what you approved.
   - The disclosure appears once.
   - The link points to `/go/<placement_id>` with `rel="nofollow sponsored"`.
2. To remove an insertion at any time:
   - **WordPress Admin:** open the placement list, click **Remove insertion** (`Rimuovi inserimento`), and confirm.
   - **WP-CLI:** preview first with `--dry-run`, then revert:

```sh
wp affilio revert <post_id> --dry-run
wp affilio revert <post_id>
```

Reverting edits the post first and notifies the API (retrying automatically if the API is temporarily unreachable). Revoking a placement stops new attribution; already accepted clicks remain recorded.

## Optional `AGENTS.md` snippet

If you draft or maintain WordPress tutorials in a Git repository, paste this snippet into `AGENTS.md` so every agent session enforces the same rules:

```markdown
## Sponsored placements (Allagio)

- Use the `allagio` MCP server (`https://allagio.dev/mcp`, skill `allagio-revenue` v0.3.0).
- Default to test mode (`preview_revenue`) unless the owner explicitly asks to prepare a live placement.
- At most one sponsor per tutorial; accept `no_match` when relevance is weak.
- Never invent product claims, pricing, or discounts beyond the offer card.
- Every placement must include a clear sponsorship disclosure and `rel="nofollow sponsored"` on the tracked link.
- Never publish, commit a placement, or modify live posts without explicit human approval of the exact copy, link, and terms.
```
