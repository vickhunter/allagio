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
GitHub runs the workflows that your change affects on every pull request, free of charge while this repository is public. Its result is enough when all of this is true:

1. Your branch contains current `main`. If `main` moved in between, merge it and wait for the new result.
2. Every check on the last commit of the pull request finished and passed. A skipped or cancelled check has not passed.

Run `python3 scripts/check.py` yourself on the commit that will land, and write the result in the pull request, when:

- The repository is private. GitHub then skips the checks, and starting them by hand costs money, so do not start them.
- GitHub did not run them, for example during an outage.
- You prepare a release. Add `--all`, because GitHub runs only the checks that a change affects.

Before a push, run at least the checks for what you changed, for example `python3 scripts/check.py handbook`.

The tests of `ui/landing` are in no workflow, so run them yourself when you change that folder. [CONTRIBUTING.md](CONTRIBUTING.md#tests) has the commands.

Keep `ubuntu-latest` in the workflows. Larger GitHub runners cost money in public repositories too. `.github/workflows` is the only list of checks, so add a new check there.

## Current Gaps (see docs/internal/STATUS.md)
- Claude integration is stubbed.
- Content generation is placeholder.
- No tests or analytics endpoints.

## Notes
- The discovery queue is admin‑only; never expose admin key to public frontend.
- Use safe defaults and avoid auto‑insert beyond approved inline mentions.
