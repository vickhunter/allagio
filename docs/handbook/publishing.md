# Publishing and protection

Status: `Recommended`. Allagio is open source, so its documentation is open too. We protect who can **change** it, not who can **read** it.

## What is public

| Public | Private |
|---|---|
| Rules, use cases, decisions and gaps | Credentials. They stay in the hosting service, never in any repository |
| Architecture and technical decisions | Operating instructions and identifiers of the live service |
| The protocol | Security problems that are not fixed yet. They go in a private security report |
| How to run your own server | Strategy, outreach, contacts, raw conversations |

The private part belongs in a small private repository. A public page never links to it.

Reference books and other copyrighted material stay out of both. Name the book and the chapter.

## How it is rendered

1. **Now:** GitHub renders these pages, diagrams included. There is nothing to run.
2. **Once the first module is confirmed:** a static site built with [Starlight](https://starlight.astro.build) and hosted on GitHub Pages. No login, no database, no server of ours.

| Alternative | Why it lost |
|---|---|
| A site behind a login | Only needed for private documentation |
| Cloudflare Workers, as the protocol's site does | Works well, but needs one more account and a stored key. Choose it if [GitHub Pages limits on commercial sites](https://docs.github.com/en/pages/getting-started-with-github-pages/github-pages-limits) become a problem |

Comments happen in issues, and history is Git. Agents read the same Markdown. The site also gives them an index in `llms.txt`.

## Who can change a rule

| Protection | What it prevents |
|---|---|
| Changes to the main branch only by pull request, with checks passed | Silent edits |
| The owner must review changes to this folder and to the automation ([code owners](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/about-code-owners)) | An agent confirming its own rule |
| Agents open pull requests from their own account | GitHub does not let an author approve their own pull request, so the owner could not approve |
| The check in `test/` | Rules with no source, reused codes, broken links, pointers to code that has moved |

## Safe automation in an open repository

- Checks on outside contributions run with read-only access and no secrets. Never use `pull_request_target` to run a contributor's code ([GitHub's guidance](https://docs.github.com/en/actions/reference/security/securely-using-pull_request_target)).
- Someone approves the first run of every outside contributor.
- Automation steps from others are pinned to an exact version, by commit.
- The site is published only from the main branch.
- Security problems are reported in private, through GitHub's reporting form.
