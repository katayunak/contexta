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
.contexta/products/<id>/generated/MCD-001.json    AI-written main-context drafts: the current revision's inputs (with each section's input hash), sources (with their section), section hashes, answer and Markdown; every revision (who asked, what changed, the earlier text, the notes, the generation); approvals with their revision; never deleted
.contexta/products/<id>/generated/RID-001.json    role instructions: the same, plus the main context and sections they were built from, role, reading and dependency fingerprints and sources with scope
.contexta/products/<id>/ai-run.json               the running or latest AI run: what it does, who started it, its state, the tries it retried, the draft it saved or why it saved nothing; replaced by the next run
```

A `role-instructions.json` left by earlier versions (the background batch) is ignored, and role instructions stored as `generated` read as `ready`.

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

`GET …/exports/main-context.md`, `…/exports/roles/{role}.md` and `…/exports/manifest.json` (`app.ExportMainContext`, `ExportRole`, `ExportManifest`) require a product member. Under the lock, they refresh the main context like the Overview does, then render with `internal/export`, which depends only on its input and the export time. `domain.ScopeRole` selects a role's context (R: the role guide's categories, filtered by the developer role's platform, plus owned items), what it reads (N: the role guide's `reads` categories, every platform, minus R), its dependencies (D: one relationship away in either direction, plus items contradicting R's facts, minus R and N) and the findings about them (F), with a fingerprint for each of R, N and D. Responses carry `Content-Disposition: attachment`. Once a main-context version is approved, `main-context.md` is that version's stored Markdown with frontmatter (`source: ai-approved`, approvals, content and section hashes, freshness computed at export time) and a warning line when it is outdated or, with `?draft=`, superseded; the manifest lists its active version and open draft. Until then, the export is the rules-engine view (see [docs/04-ai-main-context.md](04-ai-main-context.md)). A role export is its approved instructions built from the active main context (`source: ai-approved`, `approved_by`, `revision`, `generated_from`, the active main context's freshness) or the rules-engine role view with the reason; the manifest lists each role's status and the draft waiting for approval. Every export has `format: 2`. Exports store nothing.

## AI-written main context

Every AI request is a **run** (`internal/app/airun.go`, docs/05 section 13) in three steps:

1. **In the request, under the lock** (`app.startRun`): check the actor, that AI is on, that the product isn't local-only and that no run is running for the product, then build the request, store the run as `running` in `ai-run.json` and answer `202` with it. Refusals answer here, and nothing runs.
2. **On the service's own context, without the lock** (`app.execute`): `ai.Runner` reads the model's token limits, counts the complete request and refuses it when it is too large (`input_too_large`; nothing is truncated), then generates with the output limit as the maximum. `CONTEXTA_AI_TIMEOUT` bounds each try. A call that fails as `unavailable` is tried again after 10 s, 30 s and 90 s, and a `rate_limited` one after its `Retry-After` when that is at most 120 s (30 s without one), three retries in all; before each wait the run stores the try and when it tries again. Every failure is an `*ai.Error` with a kind; `Kind.Code` gives the `ai_*` code that a refusal's HTTP error and a run's outcome carry.
3. **Under the lock again:** the task's `Check` validates the answer independently of the schema, the document is rendered with `internal/export` (the AI text, then Contexta's "From the rules engine" part) and written as one file. The draft being revised must still be ready and at the revision the request was built from; otherwise nothing is saved and the run fails with `conflict`. A merge during step 2 leaves the new revision outdated, not lost. The run ends `done` (with the draft and revision it saved), `failed` (with the error), `canceled` or `interrupted`; anything but `done` saves nothing and appends `generation_failed`.

`Service.runs` holds each product's run in memory: the lock for one run per product, its cancel function and its outcome. `POST …/ai-run/cancel` (`app.CancelRun`) cancels it for its starter or a lead. `Service.Close` (at shutdown) cancels running runs, which end `interrupted`, and waits for them within `CONTEXTA_SHUTDOWN_TIMEOUT`; `Service.Check` marks a run still stored as `running` after a crash as `interrupted` and starts nothing. While a fix or an update runs, its draft can't be approved (`checkNotBeingRevised`). `GET …/ai-run` and the `run` on the main context, a draft and the role-instructions list show it; `app.Await` waits for one in tests.

The requests:

- **Generate the main context** (`POST …/main-context/drafts`, `app.GenerateMainContext`, PM or EM): refused while a draft is open (fix or update it) or while the active version is current. `ai.NewMainContextTask` sends the product brief and every covered section's approved active items as one JSON document, with a JSON Schema that restricts section IDs and citations to what was sent (prompt `internal/ai/prompts/main-context-v2.md`). With an active version, `domain.PlanSections` compares the input hash it recorded for each section with today's: unchanged sections whose citations are unchanged are sent as `keep` and copied exactly (`ai.NewMainContextRevision`); the AI writes "In short" and the other sections.
- **Update** (`POST …/generated/{d}/update`, `app.UpdateDraft`, PM or EM): the same plan against the outdated open draft's current revision; the result is its next revision.
- **Fix** (`POST …/generated/{d}/fixes`, `app.FixDraft`): the main context by the PM or the EM, role instructions by the role's team supervisor, on an open, current draft at the revision the reviewer saw. `domain.DraftAnswer.CheckEntryChanges` checks the selection and `domain.MentionedPerson` refuses a note naming a member. `ai.NewMainContextFixTask` or `ai.NewRoleFixTask` sends what a generation sends now, the entries kept and to fix, and the notes (prompts `main-context-fix-v1.md`, `role-instructions-fix-v1.md`); `FixTask.Check` takes one replacement per entry to fix, builds the next revision with `ApplyEntryChanges` and runs the document checks on it. Removals alone skip the AI: Contexta builds the revision and checks it with `CheckDocument`. Role instructions are fixed only while their inputs (sources and main-context sections) are those they were written from.
- **Generate a role's instructions** (`POST …/role-instructions/{role}/drafts`, `app.GenerateRoleInstructions`): see below.

Approve (`app.ApproveDraft`) checks everything under the lock and writes one file; `store.SaveGeneratedDraft` refuses to overwrite an approved or rejected draft. Each approval records the revision it approves; `domain.GeneratedDraft.CurrentApprovals` counts only the current revision's, so a fix or an update clears them. The main context needs the PM and the EM, role instructions the team's supervisor (`domain.RequiredApprovers`). Active version, superseded, freshness and labels are derived on every read (`domain.History`, `MainContextFreshness`, `MainContextLabel`, `RoleDraftLabel`), so a crash leaves each draft fully before or after a change. Events (`generated_draft_*`, `generation_failed`, `role_instructions_generated`) carry the draft ID and are appended after the draft write; they never decide state.

## Role instructions

`app.GenerateRoleInstructions` runs for one role, on request of one of its members or its team's supervisor, like any other AI request. The role needs a team, approved context (R) and an active main context, and may not have a draft for it yet. Under the lock, it computes the role's scope with `domain.ScopeRole` and the relevant sections with `domain.RelevantSections`, and builds the request with `ai.NewRoleTask` (prompt `internal/ai/prompts/role-instructions-v3.md`). Only S, R in full, N and D as summaries without their bodies, F, the brief and the capabilities of R are sent, as compact JSON. The task also reports its size (`Size`: items in full and as summaries, bytes, the three largest items), which the role-instructions list and the main-context Generate status show for the data notice. The answer is saved as `RID-…` with status `ready` only while the main context it was built from is still active.

Role instructions are current exactly while `inputs.mainContext.draft` is the active main context (`domain.RoleInstructionsFreshness`); `domain.RoleInstructionsState` gives each role's status from its drafts. `GET …/role-instructions` (`app.RoleInstructions`) lists them for product members, limited to the roles `Product.CanSeeRoleInstructions` shows the acting person (the role's members and its team's supervisor); drafts, history, role exports and the manifest apply the same rule, and any other role answers 403.

No request waits for a provider, so the server's read and write timeouts apply to every route. The Gemini client sends the key only in `x-goog-api-key`; logs record the kind, the provider's HTTP status and status text, token counts and the duration, never keys, headers, prompts or model output.

## Identity and security

- There is no authentication. The acting person comes from a header and must exist; the domain enforces membership, lead, reviewer, group supervisor (merge), feature confirmation and approval rules, and distinct person IDs for the two approvals of a draft. Approvals are therefore recorded for simulated identities (`identity: simulated`). Replace the header with a session identity before any shared deployment; the server logs a warning when it listens on a non-loopback address.
- The server binds to loopback by default. Mutations require a JSON content type and a custom header, which blocks simple cross-site form posts.
- Request bodies are capped at 1 MiB (4 MiB for `/imports`) and reject unknown fields. Reference links must be http(s), and Markdown is rendered without raw HTML.

## Frontend

React Router routes under `/p/:productId/…` keep every page scoped to the selected product. `ActorProvider` holds the acting person (stored in localStorage). Pages fetch with a small `useApi` hook; there is no global state library. Styling uses CSS modules and design tokens (`web/src/styles`).

AI-written documents live in `web/src/features/generated`: the draft page (`/p/:productId/generated/:draftId`), `GeneratedDocument` (AI paragraphs with item links, warnings and section changes, then the stored "From the rules engine" Markdown), Generate with its data notice and error messages, the run (`AIRunStatus.tsx`: `useRun` asks for `GET …/ai-run` every 3 s while a run runs and the tab is visible, and `RunStatus` shows it, its waits, Cancel and how it ended), approvals, and "Waiting for your approval". Labels and copy are in `documentText.ts`. The draft page's body, `DraftReview`, also serves role instructions: the selection of entries (`GeneratedDocument`'s `selection`), Fix selected parts (`FixEntries.tsx`: removals answer at once, fixes start a run after the data notice), Update and the revisions with their tokens (`DraftRevisions.tsx`), and `DataNotice.tsx`, shared by Generate, Fix and Update. The Overview's main-context panel (`features/overview`) switches between the approved main context and the rules-engine view. The UI never decides whether a draft is approvable, fixable or updatable: it shows the server's `approvable`, `permissions` and reasons.

Role instructions live in `web/src/features/instructions`: the list of the roles the person is shown (`/p/:productId/instructions`, from `GET …/role-instructions`), grouped by team, with Generate, Export and Review and approve, and one role's page (`/p/:productId/instructions/:roleId`, optionally `?draft=`), which reviews the role's draft with `DraftReview`. `/p/:productId/generated/RID-…` opens the role's page. Each role's export and the manifest are downloaded there; the Overview keeps the main context's. The Supervisor panel is for both supervisors: each merges the contributions whose `merger` they are, and sees the other group's read-only.

## Not implemented

GitHub-backed storage and pull requests, MCP/agent access, providers other than Gemini, an in-app guide editor, authentication, multi-instance deployment.
