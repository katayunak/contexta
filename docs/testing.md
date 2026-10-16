# Testing

> **Status:** all Go packages and the 95 Vitest tests pass, including the M5 context-graph and radial-layout tests (last run 2026-10-15, Go 1.26, Node 25). On Node 25, `src/test/setup.ts` replaces Node's built-in `localStorage`, which hides jsdom's; Node may print a harmless `--localstorage-file` warning.

All tests are deterministic. They use temporary directories, a fixed clock and mocked HTTP, and need no network or credentials.

## Go (`go test`)

| Package | Covers |
|---|---|
| `internal/domain` | Guide validation (questions, templates, fact keys, pairings, roles, completeness), the base fallback and the general role guide; relationships found in content (declared and mentioned, warnings, ignored tickets, existing links, only new mentions in revisions), refreshing proposals while keeping decisions, suggestions (shared facts, pairings in the capability, order, cap of 10), who decides and when, accepting with pins, leads adding their own; category table (unique prefixes, groups, sections, review domains); item validation (draft vs. submission, optional capability, certainty consistency, safe URLs, QA-only `validates`, platforms); product governance (PM role, distinct supervisor); reviewer routing incl. self-review; submit, decide, assign, archive state machine and permissions; approval waits for the merge; supervisor-only merge and send back (feedback required); merge conflicts and merged versions; feature branches (validation, supervisor-only merge, who may close, withdrawing work, merge conflicts against the main version a change started from); stale links, issues, derived validation; main-context generation (active approved items only, sections, missing sections, conflicts, assumptions, questions, gaps, source versions, fingerprint); impact analysis and fact diffs; search and IDs |
| `internal/guide` | The base guide covers every category and role template and pairs the items the brief names; `labels.ts` and `types.ts` stay in sync with `category.go`; agent instructions (import format, capabilities, the role's categories in order with questions, approved items, rules, deterministic output, an example file that imports without warnings) |
| `internal/content` | Guide files (strict parsing); declared `relations` in imported files; Markdown and YAML round trips incl. platforms; strict parsing (typos, missing frontmatter); importing files (frontmatter, leading heading and first paragraph, file-name titles, fenced JSON/YAML, warnings for ignored keys and invalid values, unreadable frontmatter, rejected files, long summaries) |
| `internal/store` | Item files read exactly as stored, path-safe item IDs; product guide files kept as written; relation proposals on contributions; seeding, no overwrite on restart, items, contributions (incl. merge details and feature), feature branch files, events, generation records, path-safe IDs |
| `internal/app` | The context graph matches the main context (center, sections in order with their items, only active approved items, links with stale state, capability coverage), ghosts for drafts and change-requested proposals only (never rejected work, revisions or feature work; never counted), the graph following a merge; item files as stored and a clear 404 for proposed items; new products start with the base guide, startup backfills it without overwriting, a product's own guide overrides the base and invalid files fall back with their problems, custom roles use the general guide, role guides with agent instructions; relationships found on import and submit, decided only by the other lead, merges and feature merges waiting for decisions, accepted ones reaching main pinned, rejected ones never proposed again, suggestions while writing; end-to-end workflows on a real file store: product creation, team and role governance, PM and supervisor responsibilities; draft → changes requested → approved → merged, with nothing in main before the merge; rejection; send back and re-review; merge all (one regeneration, all or nothing); merge conflicts (outdated base, archived link target) and one revision in progress per item; feature branches (creating, contributing and importing into a feature, the feature view of items, links to feature-only items, revisions built on the feature's latest change, open work and conflicts blocking the merge, rebasing to resolve a conflict, merging each item once with one regeneration, closing and archiving); drafts and pending items excluded; regeneration triggers; stale links and re-verification; rebasing outdated revisions; archiving; explorer filters incl. platform and whole-product capability; whole-product engineering context in the main context; review routing by category group; import preview (one draft per file, section platforms, owner role, cleared capabilities) and import (all-or-nothing, ID allocation, optional submit and routing, membership, limits); persistence across restarts; the seeded Bill and Rewards data (counts, conflicts, timeout-change impact, approval and merge) |
| `internal/httpapi` | Context graph with and without drafts (400 for an invalid `drafts`, 404 for an unknown product), raw item files as `text/markdown` and 404 for proposed items; guide and role-guide endpoints, relation suggestions, deciding and adding relationships (403 for others, 422 for unknown targets); status codes and error shape: 401, 403, 404, 409, 415, 400, 422 with fields; full contribution workflow incl. merge, merge all and send back; feature branches (create, contribute, list, merge refused, close, feature activity); product creation and import (preview, create, platform filter, 4 MiB limit) over HTTP |
| `internal/config` | Defaults, overrides, rejected GitHub mode |

The `internal/app` and `internal/httpapi` tests load `seed/`, so they also guard the demo data.

## Frontend (Vitest + Testing Library, jsdom)

| File | Covers |
|---|---|
| `features/graph/graph.test.tsx` | Context graph: the center, sections in order and items in keyboard order; missing sections, capabilities and stale items; the item inspector (rendered content, raw file, facts, relationships, following a link, Escape); a section highlighting its items; the main-context summary; platform and capability filters and hiding relationships; drafts as ghosts that never count, with no file; panning with the arrow keys and zooming; the list view and the narrow-screen default; load errors; links from the Overview and the Explorer |
| `features/graph/radialLayout.test.ts` | Radial layout: deterministic regardless of input order, no overlaps (with the gap) at 150 items and when one section holds nearly everything, sections clockwise from the top with items inside their slice, larger slices for crowded sections and the minimum for empty ones, capability-then-ID order with ghosts last, an empty product, relationship curves ending on node borders |
| `features/guide/guide.test.tsx` | Context guide page (the acting person's role first, start here, questions and templates, copying and downloading agent instructions, switching role, general-guide fallback, guide-file problems); the Guide panel in the editor (questions, Insert template, suggested facts, collapsing); relationships found while writing and adding a suggestion as your own |
| `components/layout/navigation.test.tsx` | Product-scoped navigation incl. Context guide, Feature branches, Supervisor panel only for the supervisor, switching product, unknown product, acting-as permissions and request header |
| `features/catalog/catalog.test.tsx` | Catalog, creating a product, client and server validation |
| `features/contribute/contribute.test.tsx` | Saving a draft, required fields, server errors, save-then-submit, reviewer feedback, member-only access; My work groups (awaiting merge, merged), reviews assigned to you, the supervisor's merge link; drafting in a feature and revising the feature's version of an item |
| `features/contribute/import.test.tsx` | Relationships found in imported files, with warnings, sent back on save; Add context: pasting and uploading per platform section, adding to a feature branch (and refusing closed ones), section-first category groups and descriptions, unusable files, default category, local and per-draft server errors, member-only access, section links; editor platform defaults and optional capability |
| `features/reviews/reviews.test.tsx` | Leads accept, reject and add relationships; others see that they wait for the leads; the Relationships to approve view; feedback required to reject or request changes, approval then merge, send back with feedback, merge conflicts, waiting-for-merge notice, revision diff, review queue views incl. awaiting merge |
| `features/supervisor/supervisor.test.tsx` | Relationships to decide block merging one and merging all; supervisor-only access; ready-to-merge list, your reviews and context health; merge one, merge all; conflicts block merging and are sent back with feedback; feature work stays out of the main queue; merging a feature, blocked features |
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
