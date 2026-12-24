# 0002 Protocol 0.3 is frozen

- **Status:** Accepted
- **Date:** 2026-10-23
- **Decided by:** Recorded in `briefs/offer-rails-protocol-canonical-20261023.md` as D-099
- **Rules:** none

## Context
Agents were built against the protocol while it was still changing.

## Decision
Version 0.3 does not change. New message types go into a new version. A test compares the bundled files with the frozen commit.

## Alternatives
Edit 0.3 in place. It is quicker, and breaks agents without warning.

## Consequences
Old agents keep working. The server must support more than one version.
