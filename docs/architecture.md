# Architecture

```
React + TypeScript (web/)  ──/api (JSON, X-Contexta-Actor)──▶  Go API (cmd/contexta)
                                                                │
   internal/httpapi   handlers: parse, call service, map errors (400/401/403/404/409/415/422)
   internal/app       use cases, permissions, view models; one write lock
   internal/domain    model and rules: lifecycle, routing, catalog, stale links,
                      main-context generator, impact analysis, guide validation,
                      relationships found in content and their approval
   internal/guide     the embedded base guide and the agent-instructions builder
   internal/store     file persistence (atomic writes) ── internal/content: Markdown/YAML formats
                                                                │
                                                     .contexta/ (seeded from seed/)
```

## Storage

```
.contexta/people.yaml
.contexta/products/<id>/product.yaml              brief, leadership, roles, team, capabilities
.contexta/products/<id>/guide.yaml                the product's context guide (a copy of the base guide, edited in Git)
.contexta/products/<id>/items/<ITEM-ID>.md        official items: YAML frontmatter + Markdown
.contexta/products/<id>/contributions/<CTR>.json  drafts, reviews, decisions; `feature` when it targets a feature branch; `relationProposals` found in it
.contexta/products/<id>/features/<feature-id>.yaml feature branches: name, description, status, who merged or closed it
.contexta/products/<id>/events.jsonl              append-only activity log
.contexta/products/<id>/main-context.json         latest generation: revision, trigger, sources
```

- Official content is Git-friendly Markdown, one file per item, but Contexta does **not** commit, branch or open pull requests. Contributions have `pullRequest: null` in local mode.
- No database. A product of a few hundred items is read and indexed in memory per request, and relationship traversal is a breadth-first search. A graph or vector database is not needed at this scale.
- Every file write is atomic (temp file + rename). Multi-file operations, such as merging (item + contribution + event + generation record), run under one in-process mutex. A crash between files can leave a merge without its event, or a merge-all batch half written; acceptable locally, not for production.

## Data flow: approving and merging a contribution

1. `POST /api/products/bill/contributions/CTR-001/review` arrives with `X-Contexta-Actor: marcus-lee`.
2. `app.Service` takes the write lock, loads the product, official items and contributions, and checks the decision (`domain.Contribution.Decide`). An approval is refused if the contribution already conflicts with main.
3. The contribution is saved as `awaiting_merge` and an event is appended. Official items and the main context do not change.
4. `POST /api/products/bill/contributions/CTR-001/merge` arrives from the supervisor. `domain.Contribution.Merge` checks the actor and status; `MergedItem` checks for version conflicts and builds the official item, and archived relationship targets are checked against the catalog.
5. The store writes the item and the contribution, then appends a `contribution_merged` event. The catalog is reloaded and the main context regenerated. If the fingerprint changed, a new revision and a `main_context_generated` event are stored.

`POST /api/products/bill/contributions/merge-all` checks every contribution awaiting merge on main first, writes them only if none conflicts, and regenerates the main context once. `POST …/send-back` returns one to its contributor with feedback.

## Feature branches

A feature's content stays in its contributions until it is merged; items are never copied. `snapshot.forFeature` builds the feature's catalog on demand: main's items with, for each item the feature changed, its latest approved change (as the version it will have in main). The same catalog drives the feature's context, links and revisions (`GET …/items?feature=`, `GET …/items/{id}?feature=`). `POST /api/products/bill/features/{id}/merge` checks open work and conflicts against main, builds every item before writing any, then writes items, contributions and the feature file and regenerates the main context once.

## Context guide and found relationships

`guide.Base()` parses and validates the embedded base guide once. `app.productGuide` reads the product's `guide.yaml`, validates it against the product's roles and lays it over the base guide; an invalid file falls back to the base guide with its problems listed. `Service.Check` (at startup) and `CreateProduct` write the base guide into products without a file.

`domain.FindRelations` extracts declared and mentioned relationships; `domain.RefreshProposals` merges them with earlier decisions on import and submit; `domain.SuggestRelations` computes the weaker suggestions on request (`POST …/relation-suggestions`). `Contribution.DecideRelation` and `AddLeadRelation` enforce who may decide and when, and `prepareMerge`, `MergeAll` and the feature merge blockers refuse a merge while proposals are undecided. `guide.Instructions` renders the agent instructions from the product, role guide and approved items (`GET …/guide/roles/{role}`).

## Context graph

`GET …/context-graph` (`app.ContextGraph`) refreshes the main context like the Overview does, then returns its center (revision, health, counts), its sections with their item IDs, the approved active items with their section, and the links among them. With `drafts=true`, proposed new items on main are added as ghosts with the relationships they declare; ghosts never change sections or the center. `GET …/items/{id}/file` returns the item's Markdown file as stored on disk (`store.ItemFile`), not re-rendered.

The page lays the graph out with `radialLayout.ts`, a pure, deterministic function: sections on a ring with slices proportional to their items, items on arcs inside their slice. It renders like the Explorer map (HTML buttons over an SVG edge layer) inside one stage that pans and zooms with a CSS transform.

## Identity and security

- There is no authentication. The acting person comes from a header and must exist; the domain enforces membership, lead, reviewer and supervisor (merge) rules. Replace the header with a session identity before any shared deployment.
- The server binds to loopback by default. Mutations require a JSON content type and a custom header, which blocks simple cross-site form posts.
- Request bodies are capped at 1 MiB (4 MiB for `/imports`) and reject unknown fields. Reference links must be http(s), and Markdown is rendered without raw HTML.

## Frontend

React Router routes under `/p/:productId/…` keep every page scoped to the selected product. `ActorProvider` holds the acting person (stored in localStorage). Pages fetch with a small `useApi` hook; there is no global state library. Styling uses CSS modules and design tokens (`web/src/styles`).

## Not implemented

GitHub-backed storage and pull requests, MCP/agent access, AI summaries, an in-app guide editor, authentication, multi-instance deployment.
