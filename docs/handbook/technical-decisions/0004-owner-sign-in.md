# 0004 How owners sign in

- **Status:** Accepted
- **Date:** 2026-12-27
- **Decided by:** Victor
- **Rules:** SI01, SI02

## Context
Owners sign in through Pocket ID, a separate service that asks each person for a passkey. Most owners are bloggers, influencers and people who build software with AI tools, and many are not technical. Accounts are tied to the sign-in service, so changing it gets harder with every new owner.

## Decision
Replace Pocket ID with Google sign-in, plus a code sent by email for people who do not use Google. Allagio sends and checks the codes itself. Any standard OpenID Connect service still works for people who run their own copy.

## Alternatives

| Option | Why it lost |
|---|---|
| Keep Pocket ID and change its settings | It is open source and small, but it is built around passkeys and has no Google sign-in |
| Auth0 | Closed source, and one more company between owners and their accounts |
| WorkOS | The same |
| Google only | It leaves out people without a Google account |

## Consequences
Signing in takes one step that people already know, and there is one service less to run. Allagio now depends on sending email reliably, and must protect the codes against guessing. Existing accounts have to be matched to the new sign-in. If many people ask for a code and never finish signing in, this was the wrong choice.
