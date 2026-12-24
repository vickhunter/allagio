# Status

Add a dated note at the top for each behavior change.

## 2026-12-24: WordPress plugin 0.2.0

- **Improve posts** (`affilio/v1/improve`): finds unmarked paid links, missing disclosures, prices older than 90 days, and partners mentioned without the blogger's link. It runs on the site and sends nothing out. A person sees each change first, and undo returns the earlier text. If that text was edited since, undo refuses instead of guessing.
- **Partners** (`affiliate`, `ambassador`, `free_product`, `own`, `other`) are stored in the `affilio_relationships` option. Existing links are never replaced.
- **Write** (`affilio/v1/write/questions|outline|draft`): uses the WordPress AI Client, so text goes to the provider the site chose. A review or comparison needs first-hand notes, or it says it was not tested and lists sources. Claims are compared with the sources. The result is a draft, and at most five can wait.
- **Agents** use the Abilities API: `allagio/list-posts-to-improve`, `allagio/check-post`, `allagio/propose-change`. Each kind of change is on ask, alone, or never, and starts on ask. Requests with an application password, or without a browser session, cannot approve, apply, undo, or change permissions, and cannot publish a post Allagio drafted.
- **Links after removal**: deactivation points local `/go/<id>` links at the service, and activation restores them.
- **Connecting** needs no address. Connect uses `AFFILIO_DEFAULT_API_URL` (allagio.dev) when no address is set, saves it only if the connection succeeds, and sends nothing before that. A download from another service connects to that service, and one from localhost has no default. Defining `AFFILIO_API_URL`, even as blank, turns the default off.
- **Generated copy**: the prompt no longer imitates the author. Text that claims the author used, tested, or prefers a product is refused, including copies saved earlier (`services.ClaimsAuthorExperience`).
- The plugin is named Allagio on every screen. The readme lists the outside services it uses, and setup shows how many posts it will send.
