# Testing

> **Status:** all Go packages and the 66 Vitest tests pass, including the M3 feature-branch tests (last run 2026-10-15, Go 1.26, Node 25). On Node 25, `src/test/setup.ts` replaces Node's built-in `localStorage`, which hides jsdom's; Node may print a harmless `--localstorage-file` warning.

All tests are deterministic. They use temporary directories, a fixed clock and mocked HTTP, and need no network or credentials.

## Go (`go test`)

| Package | Covers |
|---|---|
| `internal/domain` | Category table (unique prefixes, groups, sections, review domains); item validation (draft vs. submission, optional capability, certainty consistency, safe URLs, QA-only `validates`, platforms); product governance (PM role, distinct supervisor); reviewer routing incl. self-review; submit, decide, assign, archive state machine and permissions; approval waits for the merge; supervisor-only merge and send back (feedback required); merge conflicts and merged versions; feature branches (validation, supervisor-only merge, who may close, withdrawing work, merge conflicts against the main version a change started from); stale links, issues, derived validation; main-context generation (active approved items only, sections, missing sections, conflicts, assumptions, questions, gaps, source versions, fingerprint); impact analysis and fact diffs; search and IDs |
| `internal/content` | Markdown and YAML round trips incl. platforms; strict parsing (typos, missing frontmatter); importing files (frontmatter, leading heading and first paragraph, file-name titles, fenced JSON/YAML, warnings for ignored keys and invalid values, unreadable frontmatter, rejected files, long summaries) |
| `internal/store` | Seeding, no overwrite on restart, items, contributions (incl. merge details and feature), feature branch files, events, generation records, path-safe IDs |
| `internal/app` | End-to-end workflows on a real file store: product creation, team and role governance, PM and supervisor responsibilities; draft → changes requested → approved → merged, with nothing in main before the merge; rejection; send back and re-review; merge all (one regeneration, all or nothing); merge conflicts (outdated base, archived link target) and one revision in progress per item; feature branches (creating, contributing and importing into a feature, the feature view of items, links to feature-only items, revisions built on the feature's latest change, open work and conflicts blocking the merge, rebasing to resolve a conflict, merging each item once with one regeneration, closing and archiving); drafts and pending items excluded; regeneration triggers; stale links and re-verification; rebasing outdated revisions; archiving; explorer filters incl. platform and whole-product capability; whole-product engineering context in the main context; review routing by category group; import preview (one draft per file, section platforms, owner role, cleared capabilities) and import (all-or-nothing, ID allocation, optional submit and routing, membership, limits); persistence across restarts; the seeded Bill and Rewards data (counts, conflicts, timeout-change impact, approval and merge) |
| `internal/httpapi` | Status codes and error shape: 401, 403, 404, 409, 415, 400, 422 with fields; full contribution workflow incl. merge, merge all and send back; feature branches (create, contribute, list, merge refused, close, feature activity); product creation and import (preview, create, platform filter, 4 MiB limit) over HTTP |
| `internal/config` | Defaults, overrides, rejected GitHub mode |

The `internal/app` and `internal/httpapi` tests load `seed/`, so they also guard the demo data.

## Frontend (Vitest + Testing Library, jsdom)

| File | Covers |
|---|---|
| `components/layout/navigation.test.tsx` | Product-scoped navigation incl. Feature branches, Supervisor panel only for the supervisor, switching product, unknown product, acting-as permissions and request header |
| `features/catalog/catalog.test.tsx` | Catalog, creating a product, client and server validation |
| `features/contribute/contribute.test.tsx` | Saving a draft, required fields, server errors, save-then-submit, reviewer feedback, member-only access; My work groups (awaiting merge, merged), reviews assigned to you, the supervisor's merge link; drafting in a feature and revising the feature's version of an item |
| `features/contribute/import.test.tsx` | Add context: pasting and uploading per platform section, adding to a feature branch (and refusing closed ones), section-first category groups and descriptions, unusable files, default category, local and per-draft server errors, member-only access, section links; editor platform defaults and optional capability |
| `features/reviews/reviews.test.tsx` | Feedback required to reject or request changes, approval then merge, send back with feedback, merge conflicts, waiting-for-merge notice, revision diff, review queue views incl. awaiting merge |
| `features/supervisor/supervisor.test.tsx` | Supervisor-only access; ready-to-merge list, your reviews and context health; merge one, merge all; conflicts block merging and are sent back with feedback; feature work stays out of the main queue; merging a feature, blocked features |
| `features/branches/branches.test.tsx` | Feature branch list and creation; feature page: contributions by platform with Add context links, changes vs main, conflicts and merge blockers, merge and close with confirmation, the supervisor-only merge |
| `features/overview/overview.test.tsx` | Main context links, conflicts, missing sections, regeneration, PM-only brief editing |
| `features/explorer/map/mapLayout.test.ts`, `lib/review.test.ts` | Map layout; reviewer-routing preview by category group |

## Commands

From the repository root (this repo vendors Go modules; `-mod=vendor` is the default here):

```bash
go test ./...
```

```bash
go test ./internal/app -run TestSeeded -v
```

Frontend, from `web/`:

```bash
npm test
```

```bash
npm run typecheck
```
