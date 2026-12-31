# Domain docs

## Layout: single-context

ShootDesk is one photography studio application. Its Go backend, SQLite storage, native JavaScript frontend, and fnOS package share one business context.

Before investigating or changing a domain area:

1. Read root `CONTEXT.md` if present.
2. Read relevant existing decisions in `docs/adr/`.
3. If `CONTEXT-MAP.md` is introduced later, follow its pointers for relevant contexts and update this layout configuration accordingly.

If these documents do not exist, proceed silently. Do not create empty context documents or speculative ADRs as a setup requirement. Domain modeling creates documents when terms or decisions are actually resolved.

## Vocabulary and architectural decisions

Use terms defined in `CONTEXT.md` in issue titles, diagnosis, proposals, and tests. Record real gaps for domain modeling rather than silently inventing synonyms.

If a proposal conflicts with an ADR, identify the ADR and explain why it may need reopening; do not silently override it.

## Existing project information

Use `README.md`, the current code, and relevant documents under `docs/` for existing behavior. Versioned review reports describe their stated version and validation limits; verify against current implementation before treating historical findings as current behavior. Local mock and browser tests are not proof of actual NAS behavior.

The `.context/` directory is local, ignored working material. It is not a replacement for root `CONTEXT.md` or committed architectural decisions.
