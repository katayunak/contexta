# Contexta

> **Not technical?** Start with [OVERVIEW.md](OVERVIEW.md): what Contexta does, how it speeds up AI-assisted development, and what's next. Short Persian version: [OVERVIEW.fa.md](OVERVIEW.fa.md).

Contexta keeps product knowledge consistent across a team. Each **product** (for example *Bill*) has its own team and roles, capabilities (for example *Payments*), and context items contributed by any role. Every contribution is reviewed, then **merged into main by its group's supervisor**: the Product Manager for product context, the Engineering Manager for everything else, and the product's **main context is built by the rules engine from merged items only**, with links back to every source. Optionally, an AI provider drafts a readable main context from the same items: **AI drafts, people approve the main context**. A draft becomes the product's main context only when the Product Manager and the supervisor approve it. Each role can then generate its **role instructions**: short, cited instructions for the role's coding agent, derived from the approved main context and approved by the role's team supervisor. A draft that isn't right is fixed in place: the reviewer selects the wrong parts and the AI rewrites only those.

| Area | What it does |
|---|---|
| Product Catalog | List products; create one with its brief, Product Manager, supervisor and capabilities |
| Overview | Brief, team, status and the main context in two views: the **approved main context** (AI-written, approved by the PM and the supervisor, with its status) and the **rules-engine view** (the covered sections with their sources, conflicts, gaps and open questions, and the sections not covered yet). The PM or supervisor generates a new draft from here, after a data notice with the request's size. Export the main context and a manifest as Markdown |
| Team & Roles | Product-specific members and roles (templates plus custom), each in the product team (supervised by the PM) or the tech team (supervised by the Engineering Manager); add a template role the product lacks; pick the team of a custom role saved without one; designate the PM and supervisor; mark the product **local-only** |
| Context Explorer | Browse by capability as a list or a map; filter; inspect items and their relationships |
| Context graph | The main context at the center, its sections around it and the approved items that build each one, with their relationships; filter by platform and capability, show drafts as faded ghosts, inspect an item's content or its raw file. A list view shows the same content as text |
| My work | **Add context**: upload or paste files in Shared, Backend, Frontend, Android or iOS sections, one draft per file. Or write drafts with references, facts, relationships, assumptions and open questions; submit for review. A Guide panel shows the category's questions and template. Follow your contributions to the merge, and see reviews assigned to you and your feature branches |
| Context guide | Per role: the categories to write first, the questions each answers and its template, what the role reads from other roles, plus **agent instructions** to copy into your own coding agent (Claude Code, Cursor, Copilot) so it drafts context files from your code. Each product has its own guide file, started from the base guide |
| Feature branches | Separate lines of context for features in progress, started from main. Everyone adds context per platform; approved contributions join the feature's context at once. Shows changes and conflicts vs main and the feature's context. A **product feature** merges once the PM (for product context) and the Engineering Manager (for the rest) have confirmed ("Product Manager ✓ · Engineering Manager: waiting"); a **technical feature** can't change product context and is merged by the Engineering Manager. A lead can change the kind |
| Review Queue | Approve, reject, request changes, reassign reviewers (never to the Engineering Manager for product context). The PM or supervisor accepts or rejects the **relationships Contexta finds** in submitted context. Approved contributions wait for the merge |
| Main-context drafts | One AI-written draft (`/p/:id/generated/:draft`): its text with citations and warnings, sections new, changed or unchanged against the active version (side by side), source changes, what the rules engine left unresolved, approvals with Approve, **Fix selected parts** (select paragraphs, then fix each with a note or remove it), **Update** for an outdated draft, the revisions with their tokens, and the history of every draft |
| Role instructions | The roles you are shown (`/p/:id/instructions`): each one's status, the notice and **Generate** when a new main context was approved, Export, and Review and approve for the team's supervisor. One role's page (`/p/:id/instructions/:role`) shows its draft with the same review, fixes and revisions as a main-context draft |
| Supervisor panel | The PM and the Engineering Manager: each merges their own group's approved contributions into main one by one or all at once, or sends them back, and sees the other group's read-only; confirm, merge or close feature branches; AI drafts and reviews waiting for you; context health |
| Changes & Impact | Direct and possible downstream impact, stale relationships, owners and QA scenarios for a change |
| Activity | Contribution, review, merge, feature branch, team and main-context generation events |

## Prerequisites

Go 1.26+ and Node.js 20+ with npm. No accounts, credentials or external services are needed; AI generation is optional.

## Run locally

Start the API from the repository root:

```bash
go run ./cmd/contexta
```

In a second terminal, start the web app:

```bash
cd web && npm install && npm run dev
```

Open http://localhost:5173. The first start copies `seed/` into `.contexta/`: the Bill demo product, and Contexta itself, whose context (written by Claude Code from this repository's docs) waits for review. All changes are saved there. To reset the demo, stop the server and delete `.contexta/`.

There is no sign-in yet. Choose who you are acting as in the top bar; the server enforces what that person may do.

## Key commands

| Command | Purpose |
|---|---|
| `go run ./cmd/contexta` | API on `127.0.0.1:8080` |
| `cd web && npm run dev` | Web app on `5173`, proxying `/api` to the API |
| `go test ./...` | Go tests (see [docs/testing.md](docs/testing.md)) |
| `cd web && npm test` | Frontend tests |
| `cd web && npm run typecheck` | TypeScript checks |
| `cd web && npm run build` | Production build into `web/dist` |

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `CONTEXTA_ADDR` | `127.0.0.1:8080` | Listen address. Loopback because there is no authentication. |
| `CONTEXTA_DATA_DIR` | `.contexta` | Persistent data directory |
| `CONTEXTA_SEED_DIR` | `seed` | Copied into an empty data directory on first start; `off` disables it |
| `CONTEXTA_STORAGE_MODE` | `local` | Only `local` exists; `github` refuses to start |
| `CONTEXTA_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `CONTEXTA_SHUTDOWN_TIMEOUT` | `10s` | Grace period on SIGINT/SIGTERM. Running AI generations are stopped at once, save nothing and are recorded as interrupted |
| `CONTEXTA_AI_PROVIDER` | `off` | `off`, `gemini` or `fake`. A `GEMINI_API_KEY` alone does not turn AI on. `fake` needs no key: it repeats each item's summary, says so, and lets you try the approval workflow |
| `GEMINI_API_KEY` | | Required for `gemini`. Sent only in the `x-goog-api-key` header; never logged or returned |
| `GEMINI_MODEL` | | Required for `gemini`, e.g. a Flash model the [rate-limits page](https://ai.google.dev/gemini-api/docs/rate-limits) lists for the free tier. `gemini-flash-latest` moves to newer models; pin a version for stable output |
| `CONTEXTA_AI_TIMEOUT` | `300s` | One try of a generation: the size check and the answer (at most `30m`). A try that times out isn't retried |

The server refuses to start when `gemini` is chosen without a key or a model. It never needs the network to start.

**Local-only products.** A product lead can mark a product local-only, with `PUT /api/products/{p}/local-only` and `{"localOnly": true}`, or `local_only: true` in its `product.yaml`. Contexta then never sends it to an AI provider: generating is refused with the reason, and the rules-engine views and exports work as with AI off. The server refuses to start on a non-loopback `CONTEXTA_ADDR` while a local-only product exists. Products you create live only in `.contexta/`, which is gitignored; keep them, and real people's names, out of `seed/`, tests and docs.

## AI-written main context

With `CONTEXTA_AI_PROVIDER` set, the PM or the supervisor generates a main-context draft from the approved, merged items. Contexta checks the answer (every section, every paragraph cited, only the items it sent), saves it as a draft, and adds the rules engine's findings itself. The PM **and** the supervisor approve it; the newest approved draft is the **active** version. Its status (current or outdated, with the items that changed) updates automatically; its text never does. Details: [docs/04-ai-main-context.md](docs/04-ai-main-context.md), revised by [docs/05](docs/05-one-draft-teams-role-scope.md).

There is **one open draft at a time**. A draft that isn't right is fixed in place: the PM or the supervisor selects entries (`summary.1`, `backend.2`, …) and either asks the AI to fix each one, with a note saying what is wrong, or removes it; every other entry is kept exactly. A draft outdated by a merge is **updated**: the AI rewrites only the sections whose items changed, and "In short". Each fix or update is the draft's next revision, and approvals of earlier revisions no longer count. When the active version is outdated, Generate starts the next main context from it, copying the sections whose items didn't change. Generate is refused while a draft is open or while the active version is current.

**Generations run on the server.** Generate, Fix with AI and Update answer at once with a **run**, and the page that started it can be closed. One run per product at a time; anyone on the Overview sees it, with how long it has run and who started it. When the provider is unavailable (a network error or a 5xx), the run tries again up to three more times, after 10 s, 30 s and 90 s; a rate limit is waited out when the provider asks for 2 minutes or less. The person who started a run, the PM and the supervisor can cancel it. A run that fails, is canceled or is stopped by a server shutdown saves nothing; one interrupted by a crash is marked interrupted at the next start, and nothing starts again on its own. While a fix or an update runs, its draft can't be approved. Details: [docs/05](docs/05-one-draft-teams-role-scope.md), section 13.

In the app: the Overview's main-context panel shows the status (**Active · current**, **Active · outdated** with the reasons, or **None**) and the open draft (**Waiting for approval** or **Draft outdated**). **Generate main context** first shows what is sent to which provider, then the run; when it is done, its draft opens for review, and the latest run that saved nothing says why. Each lead approves on the draft page after a confirmation; drafts waiting for you are also listed in the Supervisor panel and My work. The API, with your `X-Contexta-Actor` header:

| Method and path | Does |
|---|---|
| `GET /api/ai` | Whether AI is on, the provider and the model |
| `POST /api/products/{p}/main-context/drafts` | Generate a draft (PM or supervisor). `202` with the run, `Location: …/ai-run`; refusals answer at once (`403`, `409`, `503 ai_disabled`) |
| `GET /api/products/{p}/ai-run` | `{"run": …}`: the product's running or latest run (`null` when none), with its state (`running`, `done`, `failed`, `canceled` or `interrupted`), its tries and waits, the draft it saved, or its `error` with the `ai_*` code, message, checks and `retryAfterSeconds` an HTTP error would carry. Members only |
| `POST /api/products/{p}/ai-run/cancel` | `{"id": "RUN-…"}`: cancel the running run (who started it, the PM or the supervisor) and answer once it has stopped. `409` when it isn't running |
| `GET /api/products/{p}/generated` | History, newest first, with each draft's status, label and freshness |
| `GET /api/products/{p}/generated/{draft}` | One draft: text with citations, warnings, approvals, changes against the active version |
| `POST /api/products/{p}/generated/{draft}/approve` | Approve the current revision: the PM or the supervisor for the main context, the team's supervisor for role instructions. Optional `{"revision": n}`: `409` if the draft changed since you read it |
| `POST /api/products/{p}/generated/{draft}/fixes` | `{"revision": n, "entries": [{"ref": "backend.2", "action": "fix", "note": "…"}, {"ref": "qa_acceptance.1", "action": "remove"}]}`: the next revision. `422` for a missing note or one that names a member of the product, `409` for an earlier revision, an approved or an outdated draft. Removals alone need no AI and answer `200` with the next revision; fixes answer `202` with their run |
| `POST /api/products/{p}/generated/{draft}/update` | Main context: rewrite the sections of an outdated open draft whose items changed. `202` with the run |

`GET /api/products/{p}/main-context` and the Overview also return the `active` version, the `openDraft` with its revision, the latest main-context `run` unless it is done, and whether you may `generate` (and, for the next main context, which sections it keeps and rewrites); each history row says whether you may approve it (`canApprove`). A draft's `permissions` say whether you may approve, fix or update it; its `notice` gives the provider and the model, and `running` says whether a run blocks fixing it now. `GET …/generated/{d}/notice` measures the size of a fix or an update for the data notice; it builds the whole request, so the page asks only when the notice opens. Notes on entries to fix are sent to the provider: leave names and emails out.

### Role instructions

When a main context becomes active, each role with approved context shows a notice and **Generate**. A member of the role or its team's supervisor (the PM for the product team, the EM for the tech team) generates the role's instructions for the active main context: one draft per role per main context. Each role's request holds only what matters to it: the relevant sections of the active main context, the role's approved items in full, what it reads from other roles and the items one relationship away as summaries, the findings about them, the brief and their capabilities. The team's supervisor fixes the draft like a main-context draft and approves it. Approved role instructions are **current** while they were built from the active main context; when a newer one becomes active they are outdated, and the role can generate instructions for it. Merges never change them: they outdate the main context, which every role shows next to its own status. Nothing is generated automatically; a requested generation runs on the server like the main context's. The Role instructions page does this; the API is:

| Method and path | Does |
|---|---|
| `GET /api/products/{p}/role-instructions` | For the roles you are shown (your own, and your team's as its supervisor): each role's status (`none`, `no_context`, `new_main_context`, `waiting_for_approval`, `approved_current` or `approved_outdated`), its draft for the active main context and its revision, its newest approved instructions and the main context they were built from, who approves them, whether you may generate (with the request's size) or approve, and the active main context's freshness |
| `POST /api/products/{p}/role-instructions/{role}/drafts` | Generate the role's instructions for the active main context. `202` with the run; `409` without an active main context or approved context, without a team, or when the role already has a draft for it; `503 ai_disabled` with AI off |

`GET /api/products/{p}/generated/{RID}` shows one role's instructions with their recorded inputs and revisions. A role's instructions can be fixed only while its approved context is the one they were written from.

**Privacy.** Only approved, merged items, the brief and the rules engine's findings are sent, plus, with a fix, the reviewer's notes on the selected entries: never people's names or emails, drafts, reviews, activity or keys. A note that names a member of the product is refused. Token counting sends the same content. On Gemini's unpaid tier, Google may use prompts and responses to improve its products and human reviewers may read them; in the EEA, Switzerland and the UK the paid terms apply to all use. Don't send confidential product context on the free tier until you have checked the [Gemini API terms](https://ai.google.dev/gemini-api/terms) and your company's policy.

## Exports

Product members can download these files from the Overview's **Export** section, or from the API with their `X-Contexta-Actor` header:

| File | API | Contains |
|---|---|---|
| `<product>-main-context.md` | `GET /api/products/{p}/exports/main-context.md` | The covered sections and their items, capabilities, conflicts, assumptions, open questions, missing information, the sections not covered yet, and the sources with versions and hashes |
| `<product>-<role>-instructions.md` | `GET /api/products/{p}/exports/roles/{role}.md` | The role's current instructions, or the rules-engine role view: the role's approved context (its role guide's categories, for developer roles only shared items and items for their platform, plus items the role owns), the items one relationship away or contradicting it, the findings about them, and what to do when information is missing |
| `<product>-contexta-manifest.json` | `GET /api/products/{p}/exports/manifest.json` | Every document with its status, freshness and fingerprints, so a script can check whether a committed export is still current |

Every file states `format: 2`. Once an AI-written main context is approved, `main-context.md` is the active version exactly as approved, with `source: ai-approved`, its `revision`, its approvals, content and section hashes, and its freshness computed at download time (an outdated version starts with a warning). `?draft=MCD-…` downloads an earlier approved version, marked superseded. Until then, the Markdown files start with YAML frontmatter (`source: rules-engine`, `identity: simulated`, `source_revision`, fingerprints and item versions) and are titled **Rules-engine view (not an approved AI document)**. A role with approved, current instructions exports them exactly as approved, with `source: ai-approved`, `approved_by: {person, as, at}` (the team's supervisor, as `engineering_manager` or `product_manager`), `revision`, `generated_from` (the main context) and that main context's own freshness (an outdated one adds a warning line); `?draft=RID-…` downloads earlier approved instructions, marked outdated. Without approved, current instructions (no approved main context, not generated or not approved yet, no context, a local-only product or AI off), the role gets the rules-engine view with a line saying why. Commit them next to your code, for example under `docs/contexta/`, and reference them from `AGENTS.md` or `CLAUDE.md` by hand. Contexta never writes to your repository.

## Known limitations

- **No authentication.** "Acting as" is a demo identity sent in the `X-Contexta-Actor` header, so approvals are recorded for a simulated identity: Contexta can't verify that two different people approved, and says `identity: simulated`. Do not expose the server beyond localhost; it logs a warning when it listens elsewhere. Before a team uses Contexta on a shared server, the [production-readiness gate](docs/04-ai-main-context.md#13-production-readiness-gate) must be met: verified sign-in, authorization and approvals on that identity, TLS, AI data terms approved for the data, and one instance per data directory.
- **No GitHub integration.** Approved content is stored as Markdown files, but no branches, commits or pull requests are created. Contributions show "no pull request". "Merge into main" is a step inside Contexta, not a Git merge, and feature branches are not Git branches.
- **No MCP or agent API.** AI is optional and off by default. When it is on, it writes main-context drafts that the PM and the Engineering Manager approve, and role instructions derived from the approved main context that the role's team supervisor approves; the rules-engine view, conflicts, gaps, the agent instructions and the relationships Contexta finds stay deterministic. The agent instructions are text for *your* coding agent; Contexta never calls one. Role instructions are exported as Markdown for you to commit; Contexta doesn't serve them to agents.
- Single-process file storage. Writes are serialized in memory, so do not run several servers on one data directory.
- The web bundle is about 700 kB (mostly Markdown rendering), so Vite warns about chunk size.
- A product's guide is edited in its `guide.yaml` file (in Git); there is no in-app guide editor yet.

## Documentation

- [Product model](docs/product-model.md): products, roles, capabilities, ownership
- [Context lifecycle](docs/context-lifecycle.md): review, relationships, main-context generation
- [Architecture](docs/architecture.md): components, storage, data flow
- [Testing](docs/testing.md): coverage and commands
- [Product discovery](docs/01-product-discovery.md): the original Phase 1 analysis
- [Upload, merge gate and feature branches](docs/02-branches-merge-upload.md), [context guide and graph](docs/03-context-guide-graph.md) and [AI main context and role instructions](docs/04-ai-main-context.md): design proposals
