# Contexta

> **Not technical?** Start with [OVERVIEW.md](OVERVIEW.md): what Contexta does, how it speeds up AI-assisted development, and what's next. Short Persian version: [OVERVIEW.fa.md](OVERVIEW.fa.md).

Contexta keeps product knowledge consistent across a team. Each **product** (for example *Bill*) has its own team and roles, capabilities (for example *Payments*), and context items contributed by any role. Every contribution is reviewed, then **merged into main by its group's supervisor**: the Product Manager for product context, the Engineering Manager for everything else, and the product's **main context is built by the rules engine from merged items only**, with links back to every source. Optionally, an AI provider drafts a readable main context from the same items: **AI drafts, people approve the main context**. A draft becomes the product's main context only when the Product Manager and the supervisor approve it. That approval then generates **role instructions** for every role with approved context, in the background: short, cited instructions for each role's coding agent, derived from the approved main context, published without a second approval and labelled "not reviewed by a person".

| Area | What it does |
|---|---|
| Product Catalog | List products; create one with its brief, Product Manager, supervisor and capabilities |
| Overview | Brief, team, status and the main context in two views: the **approved main context** (AI-written, approved by the PM and the supervisor, with its status) and the **rules-engine view** (the covered sections with their sources, conflicts, gaps and open questions, and the sections not covered yet). The PM or supervisor generates a new draft from here. Export the main context, one role's view and a manifest as Markdown |
| Team & Roles | Product-specific members and roles (templates plus custom), each in the product team (supervised by the PM) or the tech team (supervised by the Engineering Manager); designate the PM and supervisor |
| Context Explorer | Browse by capability as a list or a map; filter; inspect items and their relationships |
| Context graph | The main context at the center, its sections around it and the approved items that build each one, with their relationships; filter by platform and capability, show drafts as faded ghosts, inspect an item's content or its raw file. A list view shows the same content as text |
| My work | **Add context**: upload or paste files in Shared, Backend, Frontend, Android or iOS sections, one draft per file. Or write drafts with references, facts, relationships, assumptions and open questions; submit for review. A Guide panel shows the category's questions and template. Follow your contributions to the merge, and see reviews assigned to you and your feature branches |
| Context guide | Per role: the categories to write first, the questions each answers and its template, plus **agent instructions** to copy into your own coding agent (Claude Code, Cursor, Copilot) so it drafts context files from your code. Each product has its own guide file, started from the base guide |
| Feature branches | Separate lines of context for features in progress, started from main. Everyone adds context per platform; approved contributions join the feature's context at once. Shows changes and conflicts vs main and the feature's context. A **product feature** merges once the PM (for product context) and the Engineering Manager (for the rest) have confirmed; a **technical feature** can't change product context and is merged by the Engineering Manager |
| Review Queue | Approve, reject, request changes, reassign reviewers. The PM or supervisor accepts or rejects the **relationships Contexta finds** in submitted context. Approved contributions wait for the merge |
| Main-context drafts | One AI-written draft (`/p/:id/generated/:draft`): its text with citations and warnings, sections new, changed or unchanged against the active version (side by side), source changes, what the rules engine left unresolved, approvals with Approve and Reject, and the history of every draft |
| Supervisor panel | Supervisor only: merge approved contributions into main one by one or all at once, or send them back; merge or close feature branches; AI drafts and reviews waiting for you; context health |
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
| `CONTEXTA_SHUTDOWN_TIMEOUT` | `10s` | Grace period on SIGINT/SIGTERM. Running AI generations are canceled at once; role instructions that were interrupted are generated again after the next start |
| `CONTEXTA_AI_PROVIDER` | `off` | `off`, `gemini` or `fake`. A `GEMINI_API_KEY` alone does not turn AI on. `fake` needs no key: it repeats each item's summary, says so, and lets you try the approval workflow |
| `GEMINI_API_KEY` | | Required for `gemini`. Sent only in the `x-goog-api-key` header; never logged or returned |
| `GEMINI_MODEL` | | Required for `gemini`, e.g. a Flash model the [rate-limits page](https://ai.google.dev/gemini-api/docs/rate-limits) lists for the free tier. `gemini-flash-latest` moves to newer models; pin a version for stable output |
| `CONTEXTA_AI_TIMEOUT` | `120s` | One generation, including the size check (at most `30m`) |

The server refuses to start when `gemini` is chosen without a key or a model. It never needs the network to start.

**Local-only products.** A product lead can mark a product local-only, with `PUT /api/products/{p}/local-only` and `{"localOnly": true}`, or `local_only: true` in its `product.yaml`. Contexta then never sends it to an AI provider: generating is refused with the reason, and the rules-engine views and exports work as with AI off. The server refuses to start on a non-loopback `CONTEXTA_ADDR` while a local-only product exists. Products you create live only in `.contexta/`, which is gitignored; keep them, and real people's names, out of `seed/`, tests and docs.

## AI-written main context

With `CONTEXTA_AI_PROVIDER` set, the PM or the supervisor generates a main-context draft from the approved, merged items. Contexta checks the answer (every section, every paragraph cited, only the items it sent), saves it as a draft, and adds the rules engine's findings itself. The PM **and** the supervisor approve it; the newest approved draft is the **active** version. Its status (current or outdated, with the items that changed) updates automatically; its text never does: generate a new draft when needed. Details: [docs/04-ai-main-context.md](docs/04-ai-main-context.md).

In the app: the Overview's main-context panel shows the status (**Active · current**, **Active · outdated** with the reasons, or **None**) and the newest draft (**Waiting for approval**, **Draft outdated** or **Rejected**). **Generate main context** first shows what is sent to which provider; the new draft opens for review. Each lead approves on the draft page after a confirmation; drafts waiting for you are also listed in the Supervisor panel and My work. The API, with your `X-Contexta-Actor` header:

| Method and path | Does |
|---|---|
| `GET /api/ai` | Whether AI is on, the provider and the model |
| `POST /api/products/{p}/main-context/drafts` | Generate a draft (PM or supervisor). `201` with the draft, or an `ai_*` error such as `429 ai_rate_limited` with `Retry-After` |
| `GET /api/products/{p}/generated` | History, newest first, with each draft's status, label and freshness |
| `GET /api/products/{p}/generated/{draft}` | One draft: text with citations, warnings, approvals, changes against the active version |
| `POST /api/products/{p}/generated/{draft}/approve` | Approve as PM or supervisor |
| `POST /api/products/{p}/generated/{draft}/reject` | Reject with `{"feedback": "…"}` |

`GET /api/products/{p}/main-context` and the Overview also return the `active` version, the `openDraft` and whether you may `generate`; each history row says whether you may approve it (`canApprove`). When your approval would make a draft active, its `permissions` carry `activates` and the data notice for the role instructions it starts (`roleInstructions`: provider, model, number of roles).

### Role instructions

> Approved on 2026-10-20 and being built ([docs/05](docs/05-one-draft-teams-role-scope.md)): role instructions approved by the team's supervisor and generated only on request, and one draft per document with fixes to selected parts. Product and tech teams, and who is shown which role's instructions, are in place (M9.1). This section describes what runs today.

The approval that makes a main context active answers at once with `roleInstructions: {started, roles}` and generates, one role at a time in the background, instructions for every role whose role context is not empty. Each role's request holds only what matters to it: the relevant sections of the active main context, the role's approved items and the items one relationship away, the findings about them, the brief and their capabilities. Contexta checks each answer like a main-context draft and saves it as `RID-…`, without approval, only while that main context is still active. Role instructions are **current** while they were built from the active main context; when a newer one becomes active they are **outdated** and regenerated. Merges never regenerate them: they outdate the main context, which every role shows next to its own status. A role that failed keeps its error kind until the PM or the supervisor retries; roles left without instructions are generated again after a restart. With AI off, approving works and nothing is generated. The UI for this is the next milestone (M10); until then use the API:

| Method and path | Does |
|---|---|
| `GET /api/products/{p}/role-instructions` | For the roles you are shown (your own, and your team's as its supervisor): each role's status (`current`, `generating`, `failed`, `outdated`, `no_context` or `none`), its current `RID` and the main context it was built from, the failure kind, the batch's progress, the active main context's freshness, and whether you may retry |
| `POST /api/products/{p}/role-instructions/retry` | PM or supervisor: generate every failed or missing role in the background. `202` with the roles queued; `409` while a generation runs, without an active main context or with nothing to retry; `503 ai_disabled` with AI off |

`GET /api/products/{p}/generated/{RID}` shows one role's instructions with their recorded inputs; approving or rejecting them answers `409`.

**Privacy.** Only approved, merged items, the brief and the rules engine's findings are sent: never people's names or emails, drafts, reviews, activity or keys. Token counting sends the same content. On Gemini's unpaid tier, Google may use prompts and responses to improve its products and human reviewers may read them; in the EEA, Switzerland and the UK the paid terms apply to all use. Don't send confidential product context on the free tier until you have checked the [Gemini API terms](https://ai.google.dev/gemini-api/terms) and your company's policy.

## Exports

Product members can download these files from the Overview's **Export** section, or from the API with their `X-Contexta-Actor` header:

| File | API | Contains |
|---|---|---|
| `<product>-main-context.md` | `GET /api/products/{p}/exports/main-context.md` | The covered sections and their items, capabilities, conflicts, assumptions, open questions, missing information, the sections not covered yet, and the sources with versions and hashes |
| `<product>-<role>-instructions.md` | `GET /api/products/{p}/exports/roles/{role}.md` | The role's current instructions, or the rules-engine role view: the role's approved context (its role guide's categories, for developer roles only shared items and items for their platform, plus items the role owns), the items one relationship away or contradicting it, the findings about them, and what to do when information is missing |
| `<product>-contexta-manifest.json` | `GET /api/products/{p}/exports/manifest.json` | Every document with its status, freshness and fingerprints, so a script can check whether a committed export is still current |

Once an AI-written main context is approved, `main-context.md` is the active version exactly as approved, with `source: ai-approved`, its approvals, content and section hashes, and its freshness computed at download time (an outdated version starts with a warning). `?draft=MCD-…` downloads an earlier approved version, marked superseded. Until then, the Markdown files start with YAML frontmatter (`source: rules-engine`, `identity: simulated`, fingerprints and item versions) and are titled **Rules-engine view (not an approved AI document)**. A role with current instructions exports them exactly as generated, with `source: ai-generated`, `reviewed: false`, `generated_from` (the main context) and that main context's own freshness (an outdated one adds a warning line); `?draft=RID-…` downloads earlier instructions, marked outdated. Without current instructions (no approved main context, generating, failed, no context or AI off), the role gets the rules-engine view with a line saying why. Commit them next to your code, for example under `docs/contexta/`, and reference them from `AGENTS.md` or `CLAUDE.md` by hand. Contexta never writes to your repository.

## Known limitations

- **No authentication.** "Acting as" is a demo identity sent in the `X-Contexta-Actor` header, so approvals are recorded for a simulated identity: Contexta can't verify that two different people approved, and says `identity: simulated`. Do not expose the server beyond localhost; it logs a warning when it listens elsewhere. Before a team uses Contexta on a shared server, the [production-readiness gate](docs/04-ai-main-context.md#13-production-readiness-gate) must be met: verified sign-in, authorization and approvals on that identity, TLS, AI data terms approved for the data, and one instance per data directory.
- **No GitHub integration.** Approved content is stored as Markdown files, but no branches, commits or pull requests are created. Contributions show "no pull request". "Merge into main" is a step inside Contexta, not a Git merge, and feature branches are not Git branches.
- **No MCP or agent API.** AI is optional and off by default. When it is on, it writes main-context drafts that people approve, and role instructions derived from the approved main context, which no person reviews; the rules-engine view, conflicts, gaps, the agent instructions and the relationships Contexta finds stay deterministic. The agent instructions are text for *your* coding agent; Contexta never calls one. Role instructions have no page in the UI yet (M10); use the API and the exports.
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
