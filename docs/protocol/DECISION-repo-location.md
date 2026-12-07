# Where the ORP spec lives

Decision, 7 December 2026. The spec stays in `docs/protocol/` inside [vickhunter/allagio](https://github.com/vickhunter/allagio) through launch. No new public repository before Tuesday 15 December 2026. This note does not create a repository.

## Extract trigger

Move the spec out only when a second independent host implements ORP. Allagio's own API is the first host and does not count. If that second host exists before 15 December 2026, record it and still wait. The move does not happen before that date, and it does not happen after that date until the second host exists.

## Redirect plan for the extract day

The repository name below is a placeholder. It is not created by this decision.

| Item | Plan |
|---|---|
| New repo | `vickhunter/orp` |
| What moves | The contents of `docs/protocol/`: the spec, schemas, examples, reference host, conformance suite, license, notice, this decision, `GOVERNANCE.md`, and `SECURITY.md` |
| What stays | The Go API, the WordPress plugin, the landing site, and the CLI remain in `vickhunter/allagio` |
| Old git paths | `docs/protocol/` in `vickhunter/allagio` becomes a short README that names the new repository and the same relative paths. GitHub does not redirect a file URL from one repository to another |
| Spec URL | `https://allagio.dev/orp/spec` and `https://allagio.dev/orp/schemas/` stay the spec URLs. The host serves them. Schema `$id` values stay on `https://allagio.dev/orp/schemas/` |
| Issues | Protocol issues can be transferred to the new repository with GitHub's issue transfer. Until that transfer, they stay on `vickhunter/allagio` |
| Pull requests | GitHub cannot transfer pull requests. Open protocol pull requests finish on `vickhunter/allagio`, or they are opened again on the new repository. This decision does not move any of them |
