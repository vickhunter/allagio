# Signing in

A person signs in to take over an agent's account, answer its questions and change its limits. Agents do not sign in here: see [Permissions](permissions.md).

## Rules

- **SI01** `Confirmed` A person signs in with Google, or with a code sent to their email address. No password or passkey is needed.
- **SI02** `From code` Someone who runs their own copy of Allagio can use any standard sign-in service instead of Google.
- **SI03** `From code` Only an address that the sign-in service has verified opens an account.
- **SI04** `Confirmed` Google and an email code for the same address open the same account. If Google cannot vouch for the address, because it is neither Gmail nor Google Workspace, the person confirms it once with a code.
- **SI05** `Confirmed` An account made with the earlier sign-in opens with Google or a code for the same verified address.
- **SI06** `Confirmed` A code has 6 digits, works once, lasts 10 minutes and allows 5 tries.
- **SI07** `Confirmed` Asking for a code gives the same answer whether or not the address has an account, so nobody can find out who uses Allagio.
