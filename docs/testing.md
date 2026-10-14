# Testing

> **Status:** the tests below are written but **have not been executed yet**. They compile and type-check (`go vet ./...`, `npm run typecheck`). Run them with the commands at the end and expect to fix whatever they reveal.

All tests are deterministic. They use temporary directories, a fixed clock and mocked HTTP, and need no network or credentials.

## Go (`go test`)

| Package | Covers |
|---|---|
| `internal/domain` | Item validation (draft vs. submission, certainty consistency, safe URLs, QA-only `validates`); product governance (PM role, distinct supervisor); reviewer routing incl. self-review; submit, decide, assign, archive state machine and permissions; version conflicts on approval; stale links, issues, derived validation; main-context generation (active approved items only, sections, missing sections, conflicts, assumptions, questions, gaps, source versions, fingerprint); impact analysis and fact diffs; search and IDs |
| `internal/content` | Markdown and YAML round trips; strict parsing (typos, missing frontmatter) |
| `internal/store` | Seeding, no overwrite on restart, items, contributions, events, generation records, path-safe IDs |
| `internal/app` | End-to-end workflows on a real file store: product creation, team and role governance, PM and supervisor responsibilities; draft → changes requested → approved; rejection; drafts and pending items excluded; regeneration triggers; stale links and re-verification; rebasing outdated revisions; archiving; explorer filters; persistence across restarts; the seeded Bill and Rewards data (counts, conflicts, timeout-change impact, approval) |
| `internal/httpapi` | Status codes and error shape: 401, 403, 404, 409, 415, 400, 422 with fields; full contribution workflow and product creation over HTTP |
| `internal/config` | Defaults, overrides, rejected GitHub mode |

The `internal/app` and `internal/httpapi` tests load `seed/`, so they also guard the demo data.

## Frontend (Vitest + Testing Library, jsdom)

| File | Covers |
|---|---|
| `components/layout/navigation.test.tsx` | Product-scoped navigation, switching product, unknown product, acting-as permissions and request header |
| `features/catalog/catalog.test.tsx` | Catalog, creating a product, client and server validation |
| `features/contribute/contribute.test.tsx` | Saving a draft, required fields, server errors, save-then-submit, reviewer feedback, member-only access |
| `features/reviews/reviews.test.tsx` | Feedback required to reject or request changes, approval, revision diff, review queue views |
| `features/overview/overview.test.tsx` | Main context links, conflicts, missing sections, regeneration, PM-only brief editing |
| `features/explorer/map/mapLayout.test.ts`, `lib/review.test.ts` | Map layout; reviewer-routing preview |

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
