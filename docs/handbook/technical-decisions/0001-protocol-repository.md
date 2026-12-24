# 0001 The protocol has its own repository

- **Status:** Accepted
- **Date:** 2026-12-10
- **Decided by:** Victor
- **Rules:** PR01

## Context
The protocol grew inside Allagio's repository. A second host could not adopt it without adopting Allagio.

## Decision
The protocol lives in [vickhunter/orp](https://github.com/vickhunter/orp). `docs/protocol/` here is a temporary copy. The full record is in [DECISION-repo-location](../../protocol/DECISION-repo-location.md).

## Alternatives
Keep it here and publish only the schemas. It keeps one place to edit, and keeps the two products mixed.

## Consequences
The two products can change at their own pace. Until Allagio uses a published version, the copy can drift. The remaining step is to depend on that version and delete the copy.
