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
   internal/export    Markdown exports (main context, role views, AI drafts and approved versions) and the manifest
   internal/ai        provider interface, Gemini REST client, fake provider, runner (size check,
                      timeout, one retry), main-context task: prompt, schema, answer checks
   internal/store     file persistence (atomic writes) ── internal/content: Markdown/YAML formats
                                                                │
                                                     .contexta/ (seeded from seed/)
```

## Storage

```
.contexta/people.yaml
.contexta/products/<id>/product.yaml              brief, leadership, roles (custom roles with their team), team, capabilities, local_only
.contexta/products/<id>/guide.yaml                the product's context guide (a copy of the base guide, edited in Git)
.contexta/products/<id>/items/<ITEM-ID>.md        official items: YAML frontmatter + Markdown
.contexta/products/<id>/contributions/<CTR>.json  drafts, reviews, decisions; `feature` when it targets a feature branch; `relationProposals` found in it
.contexta/products/<id>/features/<feature-id>.yaml feature branches: name, description, kind (product or technical), status, merge confirmations, who merged or closed it
.contexta/products/<id>/events.jsonl              append-only activity log
.contexta/products/<id>/main-context.json         latest generation: revision, trigger, sources
.contexta/products/<id>/generated/MCD-001.json    AI-written main-context drafts: inputs, sources, section hashes, answer, Markdown, approvals; never deleted
.contexta/products/<id>/generated/RID-001.json    role instructions: the main context and sections they were built from, role and dependency fingerprints, sources with scope, answer, Markdown, the activation that started them; written once
.contexta/products/<id>/role-instructions.json    the latest role-instruction batch: the main context it builds from and each role's state (pending, generated, failed with its kind)
```

- Official content is Git-friendly Markdown, one file per item, but Contexta does **not** commit, branch or open pull requests. Contributions have `pullRequest: null` in local mode.
- No database. A product of a few hundred items is read and indexed in memory per request, and relationship traversal is a breadth-first search. A graph or vector database is not needed at this scale.
- Every file write is atomic (temp file + rename). Multi-file operations, such as merging (item + contribution + event + generation record), run under one in-process mutex. A crash between files can leave a merge without its event, or a merge-all batch half written; acceptable locally, not for production.

## Data flow: approving and merging a contribution

1. `POST /api/products/bill/contributions/CTR-001/review` arrives with `X-Contexta-Actor: marcus-lee`.
2. `app.Service` takes the write lock, loads the product, official items and contributions, and checks the decision (`domain.Contribution.Decide`). An approval is refused if the contribution already conflicts with main.
3. The contribution is saved as `awaiting_merge` and an event is appended. Official items and the main context do not change.
4. `POST /api/products/bill/contributions/CTR-001/merge` arrives from the group's supervisor (`Product.GroupSupervisor`: the PM for product-group context, the Engineering Manager otherwise). `domain.Contribution.Merge` checks the actor and status; `MergedItem` checks for version conflicts and builds the official item, and archived relationship targets are checked against the catalog.
5. The store writes the item and the contribution, then appends a `contribution_merged` event. The catalog is reloaded and the main context regenerated. If the fingerprint changed, a new revision and a `main_context_generated` event are stored.

`POST /api/products/bill/contributions/merge-all` takes the contributions awaiting merge on main that the acting supervisor may merge, checks them all first, writes them only if none conflicts, and regenerates the main context once; the other supervisor's are returned as `leftAlone`. `POST …/send-back` returns one to its contributor with feedback. Routing, self-review (only the PM's own product context) and who may review product context are `domain.RouteReviewer`, `SelfReviewAllowed` and `CheckReviewer`.

## Feature branches

A feature's content stays in its contributions until it is merged; items are never copied. `snapshot.forFeature` builds the feature's catalog on demand: main's items with, for each item the feature changed, its latest approved change (as the version it will have in main). The same catalog drives the feature's context, links and revisions (`GET …/items?feature=`, `GET …/items/{id}?feature=`). `POST /api/products/bill/features/{id}/merge` records the acting supervisor's confirmation (`Feature.Confirm`, with the confirmations `RequiredConfirmers` derives from the groups the approved changes touch); it checks open work and conflicts against main first. Until the last confirmation it saves the feature and answers 202. The last one builds every item before writing any, then writes items, contributions and the feature file and regenerates the main context once. Approving a change in the feature clears its confirmations; `Feature.Allows` keeps product-group contributions out of a technical feature.

## Context guide and found relationships

`guide.Base()` parses and validates the embedded base guide once. `app.productGuide` reads the product's `guide.yaml`, validates it against the product's roles and lays it over the base guide; an invalid file falls back to the base guide with its problems listed. `Service.Check` (at startup) and `CreateProduct` write the base guide into products without a file.

`domain.FindRelations` extracts declared and mentioned relationships; `domain.RefreshProposals` merges them with earlier decisions on import and submit; `domain.SuggestRelations` computes the weaker suggestions on request (`POST …/relation-suggestions`). `Contribution.DecideRelation` and `AddLeadRelation` enforce who may decide and when, and `prepareMerge`, `MergeAll` and the feature merge blockers refuse a merge while proposals are undecided. `guide.Instructions` renders the agent instructions from the product, role guide and approved items (`GET …/guide/roles/{role}`).

## Context graph

`GET …/context-graph` (`app.ContextGraph`) refreshes the main context like the Overview does, then returns its center (revision, health, counts), its sections with their item IDs, the approved active items with their section, and the links among them. With `drafts=true`, proposed new items on main are added as ghosts with the relationships they declare; ghosts never change sections or the center. `GET …/items/{id}/file` returns the item's Markdown file as stored on disk (`store.ItemFile`), not re-rendered.

The page lays the graph out with `radialLayout.ts`, a pure, deterministic function: sections on a ring with slices proportional to their items, items on arcs inside their slice. It renders like the Explorer map (HTML buttons over an SVG edge layer) inside one stage that pans and zooms with a CSS transform.

## Exports

`GET …/exports/main-context.md`, `…/exports/roles/{role}.md` and `…/exports/manifest.json` (`app.ExportMainContext`, `ExportRole`, `ExportManifest`) require a product member. Under the lock, they refresh the main context like the Overview does, then render with `internal/export`, which depends only on its input and the export time. `domain.ScopeRole` selects a role's context (R: the role guide's categories, filtered by the developer role's platform, plus owned items), what it reads (N: the role guide's `reads` categories, every platform, minus R), its dependencies (D: one relationship away in either direction, plus items contradicting R's facts, minus R and N) and the findings about them (F), with a fingerprint for each of R, N and D. Responses carry `Content-Disposition: attachment`. Once a main-context version is approved, `main-context.md` is that version's stored Markdown with frontmatter (`source: ai-approved`, approvals, content and section hashes, freshness computed at export time) and a warning line when it is outdated or, with `?draft=`, superseded; the manifest lists its active version and open draft. Until then, the export is the rules-engine view (see [docs/04-ai-main-context.md](04-ai-main-context.md)). A role export is its current role instructions (`source: ai-generated`, `reviewed: false`, `generated_from`, the active main context's freshness) or the rules-engine role view with the reason; the manifest lists each role's status. Exports store nothing.

## AI-written main context

`POST …/main-context/drafts` (`app.GenerateMainContext`) runs in three steps:

1. **Under the lock:** check the actor (PM or supervisor), that AI is on and that no generation runs for the product (an in-memory flag, always cleared on return). The rules engine runs on main, and `ai.NewMainContextTask` builds the request: the embedded prompt `internal/ai/prompts/main-context-v1.md`, the product brief and every covered section's approved active items as one JSON document, and a JSON Schema that restricts section IDs and citations to what was sent.
2. **Without the lock:** `ai.Runner` reads the model's token limits, counts the complete request and refuses it when it is too large (`input_too_large`; nothing is truncated), then generates with the output limit as the maximum, bounded by `CONTEXTA_AI_TIMEOUT`. Only an `unavailable` failure is retried, once, after 2 s. Every failure is an `*ai.Error` with a kind that `httpapi` maps to a status and an `ai_*` code.
3. **Under the lock again:** `MainContextTask.Check` validates the answer independently of the schema, `export.MainContextDraft` renders the Markdown (the AI text, then Contexta's "From the rules engine" part), and the draft is written as one file with an ID from `domain.NextID`. A merge during step 2 leaves the draft outdated, not lost.

Approve and reject (`app.ApproveDraft`, `RejectDraft`) check everything under the lock and write one file; `store.SaveGeneratedDraft` refuses to overwrite an approved draft. Active version, superseded, freshness and labels are derived on every read (`domain.History`, `MainContextFreshness`, `MainContextLabel`), so a crash leaves each draft fully before or after a change. Events (`generated_draft_*`, `generation_failed`) carry the draft ID and are appended after the draft write; they never decide state.

## Role instructions

The approval that makes a main context active (`app.ApproveDraft`) calls `startRoleBatchLocked` under the same lock: with AI on, it writes `role-instructions.json` with every role whose context (R) is not empty as pending, appends `role_instructions_started`, and wakes the product's background worker. The approval answers at once.

The worker (`roleWorker`, one goroutine per product at most, tracked by `Service.roleWorkers`) runs on the service's background context, not the request's. Per pending role, in the product's role order:

1. **Under the lock** (`nextRoleJob`): wait while a main-context generation runs, re-read the batch, check that its main context is still the active version, compute the role's scope with `domain.ScopeRole` and the relevant sections with `domain.RelevantSections`, and build the request with `ai.NewRoleTask` (prompt `internal/ai/prompts/role-instructions-v2.md`). Only S, R in full, N and D as summaries without their bodies, F, the brief and the capabilities of R are sent, as compact JSON. The task also reports its size (`Size`: items in full and as summaries, bytes, the three largest items), which the role-instructions list and the main-context Generate status show for the data notice.
2. **Without the lock:** the same `ai.Runner`. A `rate_limited` role waits for the provider's delay (30 s without one, at most 120 s) and is tried once more.
3. **Under the lock again** (`saveRoleResult`): the result is discarded unless the batch still belongs to the main context it was built from, that main context is still active and the role is still pending. Otherwise `RoleTask.Check` validates it, `export.RoleInstructionsDraft` renders it, and it is saved as `RID-…` with status `generated` (`store.SaveGeneratedDraft` never rewrites it), then the batch entry and a `role_instructions_generated` event. A failure marks the role failed with its kind and appends `generation_failed` with the role; `disabled`, `misconfigured` and `quota_exhausted` fail every remaining role at once.

A newer activation rewrites the batch and cancels the generation in flight; the worker carries on with the new batch. While the worker runs, a main-context generation gets 409. `POST …/role-instructions/retry` (`RetryRoleInstructions`, PM or supervisor) and `ResumeRoleInstructions` (called by `main` after the server starts) queue the roles with context that have no instructions for the active main context. `Service.Close` cancels the background context and waits for the worker: nothing partial is saved, and the interrupted roles stay pending for the next start.

Role instructions are current exactly while `inputs.mainContext.draft` is the active main context (`domain.RoleInstructionsFreshness`); `domain.RoleInstructionsState` combines that with the batch into each role's status. `GET …/role-instructions` (`app.RoleInstructions`) lists them for product members, limited to the roles `Product.CanSeeRoleInstructions` shows the acting person (the role's members and its team's supervisor); drafts, history, role exports and the manifest apply the same rule, and any other role answers 403.

The handler extends the connection's read and write deadlines for the generate route only (`http.ResponseController`), and the server's base context is canceled when shutdown starts, which cancels running generations. The Gemini client sends the key only in `x-goog-api-key`; logs record the kind, the provider's HTTP status and status text, token counts and the duration, never keys, headers, prompts or model output.

## Identity and security

- There is no authentication. The acting person comes from a header and must exist; the domain enforces membership, lead, reviewer, group supervisor (merge), feature confirmation and approval rules, and distinct person IDs for the two approvals of a draft. Approvals are therefore recorded for simulated identities (`identity: simulated`). Replace the header with a session identity before any shared deployment; the server logs a warning when it listens on a non-loopback address.
- The server binds to loopback by default. Mutations require a JSON content type and a custom header, which blocks simple cross-site form posts.
- Request bodies are capped at 1 MiB (4 MiB for `/imports`) and reject unknown fields. Reference links must be http(s), and Markdown is rendered without raw HTML.

## Frontend

React Router routes under `/p/:productId/…` keep every page scoped to the selected product. `ActorProvider` holds the acting person (stored in localStorage). Pages fetch with a small `useApi` hook; there is no global state library. Styling uses CSS modules and design tokens (`web/src/styles`).

AI-written documents live in `web/src/features/generated`: the draft page (`/p/:productId/generated/:draftId`), `GeneratedDocument` (AI paragraphs with item links, warnings and section changes, then the stored "From the rules engine" Markdown), Generate with its data notice and error messages, approvals, and "Waiting for your approval". Labels and copy are in `documentText.ts`. The Overview's main-context panel (`features/overview`) switches between the approved main context and the rules-engine view. The UI never decides whether a draft is approvable: it shows the server's `approvable`, `permissions` and reasons.

## Not implemented

GitHub-backed storage and pull requests, MCP/agent access, the role-instructions UI (M10 of docs/04), providers other than Gemini, an in-app guide editor, authentication, multi-instance deployment.
