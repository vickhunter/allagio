# Agent Instructions (Allagio)

## Project Goal
Build Allagio: a WordPress plugin + Go backend that scans posts, detects affiliate links, recommends curated + user‑specific programs, and enables one‑click insertion with a Yoast‑style score.

## Core Rules
- Keep the MVP tight: scan → detect → recommend → insert → track.
- Prioritize user‑specific affiliate links first; then curated catalog.
- Any insert must include FTC disclosure once per post.
- Recommendations must include a reason and relevance score; max 5 per article.

## Repository Layout
- `affilio-api/` (Go backend)
- `affilio-wp/` (WordPress plugin)

## Implementation Conventions
- Backend endpoints use `X-API-Key` for sites and `X-Admin-Key` for discovery queue.
- Use PostgreSQL migrations in `affilio-api/internal/migrations/`.
- Keep all new UI changes in `affilio-wp/admin/build/` (compiled JS for now).

## Work Style
- Do not remove existing functionality unless explicitly requested.
- Keep changes minimal and additive.
- If you add a new endpoint, add a matching UI change or document it in docs/internal/STATUS.md.
- Always update `docs/internal/STATUS.md` when adding features or changing behavior.

## Checks before a merge
GitHub does not run the checks while this repository is private. Run them yourself on the commit that will land:

1. Merge current `main` into your branch and commit.
2. Run `python3 scripts/check.py`. It runs every step of the workflows that your change affects. Add `--all` for a release.
3. Write the result in the pull request: the commit, each job, and anything listed as "not checked".
4. Merge only when every job passed. If `main` moved in between, start again.

[CONTRIBUTING.md](CONTRIBUTING.md#every-check) explains what the command needs. `.github/workflows` is the only list of checks, so add a new check there.

## Current Gaps (see docs/internal/STATUS.md)
- Claude integration is stubbed.
- Content generation is placeholder.
- No tests or analytics endpoints.

## Notes
- The discovery queue is admin‑only; never expose admin key to public frontend.
- Use safe defaults and avoid auto‑insert beyond approved inline mentions.
