# Issue tracker: GitHub

Issues and PRDs for ShootDesk live in GitHub Issues in `junboma/ShootDesk`. Use the `gh` CLI.

## Repository selection

Always pass `--repo junboma/ShootDesk` to issue and PR commands. Source is also synchronized to this repository; verify the local remote before source operations instead of inferring a target from another checkout. Committing, pushing source, and publishing releases require authorization from the active user task and are not implied by issue-tracker configuration.

## Conventions

- Create: `gh issue create --repo junboma/ShootDesk --title "..." --body-file <file>`.
- Read: `gh issue view <number> --repo junboma/ShootDesk --comments`.
- List: `gh issue list --repo junboma/ShootDesk --state open --json number,title,body,labels,comments`.
- Comment: `gh issue comment <number> --repo junboma/ShootDesk --body-file <file>`.
- Label: `gh issue edit <number> --repo junboma/ShootDesk --add-label "..."` or `--remove-label "..."`.
- Close: `gh issue close <number> --repo junboma/ShootDesk`.

Write multiline issue bodies and comments to UTF-8 files and pass `--body-file`, preserving actual line breaks. Do not include credentials, private keys, session cookies, or private NAS data in issues or attachments. Publishing issues or comments requires authorization from the active user task or an explicitly invoked skill; this configuration is not blanket permission to post.

## Pull requests as a triage surface

**PRs as a request surface: no.** Triage uses Issues only. Reviewing a PR when requested is a separate workflow.

GitHub issues and PRs share a number space. Resolve ambiguous numbers before taking action.

## Skill operations

- “Publish to the issue tracker”: create an issue in the configured repository when the active workflow authorizes publication.
- “Fetch the relevant ticket”: read the named issue and comments with the explicit repository flag.
- A PRD is an issue containing the requirements; implementation work links to its parent PRD.

## Wayfinding operations

- Map: one issue labelled `wayfinder:map`, holding Notes / Decisions-so-far / Fog.
- Child: a linked sub-issue or, if unavailable, an issue referenced in the map task list with `Part of #<map>` at the top.
- Type: `wayfinder:research`, `wayfinder:prototype`, `wayfinder:grilling`, or `wayfinder:task`; use `wayfinder:claimed` to mark a claim.
- Blocking: native relationships when available; otherwise `Blocked by: #<n>` in the child body. Every blocker must be closed before picking up the ticket.
- Frontier: open, unblocked, unclaimed children in map order.
- Claim before work; on resolution append the answer, close the child, and update the map with the decision and link.
- Wayfinding labels are not created during initial setup; configure them only when that workflow is used and authorized.
