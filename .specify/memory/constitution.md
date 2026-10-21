# Contexta Constitution

Contexta exists to give each product one approved **main context** and, for every role on
the product's team, **instructions** that people and AI coding agents can rely on: backend,
frontend, iOS and Android developers, QA, design, DevOps, product and engineering
management, and custom roles. The principles below protect that output: what it is built
from (I, II, III, V), where it runs (IV), how honestly it is labelled (VI) and how agents
use it (VII).

## Core Principles

### I. Approved Context Is the Only Source of Truth

- A product's official knowledge is its approved, merged, active context items, stored as
  Markdown files with YAML frontmatter, one file per item.
- Drafts, pending reviews, changes requested, contributions awaiting merge, rejected,
  archived and feature-branch work MUST NOT influence the main context, exports, the context
  graph's counts or anything sent to an AI provider. They MAY be shown, always with their
  status.
- Approval does not change main. The Product Manager approves and merges product-group
  context. The Engineering Manager, who is the product's supervisor, approves and merges every
  other group, and never approves, merges or sends back product-group context. A technical
  feature branch, which can't hold product-group context, is merged by the Engineering
  Manager; a product feature branch is merged once every supervisor whose group it changed
  has confirmed.
- Every derived view (main context, role views, exports, the graph) MUST trace back to the
  item IDs, versions and content hashes it was built from.

Rationale: Contexta is only useful if people and AI assistants can trust that what they read
is decided and current. One leak of unapproved content breaks that trust everywhere.

### II. AI Drafts, People Approve

- Every AI-written document is a draft until approved. The main context is approved by the
  Product Manager and the Engineering Manager, as two distinct person IDs. A role's
  instructions are approved by its team's supervisor: the Product Manager for the product team,
  the Engineering Manager for the tech team. A draft never becomes active, or is exported as
  approved, by itself.
- One draft per document: at most one open main-context draft, and at most one
  role-instructions draft per role per active main context.
- A draft that isn't right is fixed in place. The reviewer selects entries, each with a note,
  or marks them for removal; the AI rewrites only the selected entries, and Contexta keeps
  every other entry byte for byte. The result is the next revision of the same draft, and
  approvals of earlier revisions are cleared. An outdated open main-context draft is updated
  the same way, rewriting only the sections whose sources changed, and the next main context
  starts from the active one.
- AI MUST NOT change an item, settle a conflict, fill a gap or state facts, numbers or names
  that its cited items do not contain. Every AI-written paragraph or entry cites its sources.
- Contexta MUST check every answer (structure, citations, only the items sent) and MUST NOT
  save a failing one. Warnings for suspect content are kept with the document.
- AI runs only when an allowed person asks for it: Generate, Fix or Update. Nothing is
  generated automatically, on approval, on merges or on any other change; freshness is
  derived on every read and shown with its reasons. A run may retry an unavailable or
  rate-limited provider; it never starts again on its own after a restart.
- Role instructions are current only while they were built from the active main context.
  When a newer main context becomes active, each role shows a notice and can generate
  instructions for it.
- Approved drafts are immutable. An outdated document is labelled outdated and is never
  silently replaced by an older version.
- Providers sit behind `ai.Provider`. Adding a provider MUST NOT require a vendor SDK when
  plain `net/http` is enough.

Rationale: AI makes writing context cheap, but only people may decide what the product is.
The people responsible for each document check it. Fixing only the parts they marked keeps
the rest exactly as they read it and keeps the number of tokens low. Citations and checks
keep every AI sentence verifiable.

### III. Deterministic, Explainable Rules Engine

- Source selection, conflicts, gaps, stale links, coverage, impact analysis, role scope,
  freshness and the relationships Contexta finds in content MUST be deterministic: the same
  files give the same result, and each finding says why it exists.
- Contradictions MUST be surfaced as conflicts that show every value. Missing information
  MUST be surfaced as gaps or open questions. Neither is ever resolved silently or invented.
- Relationships Contexta finds are proposals until a product lead decides. Suggestions are
  never added automatically.
- AI MUST NOT decide a finding. A future AI aid may only triage, and needs an amendment.

Rationale: wrong context is worse than no context. Deterministic findings can be tested,
explained to users and trusted by the AI that builds on them.

### IV. Local-First, Works Without Integrations

- The API and web app MUST run locally with no external integration configured, AI included.
  AI is off by default, and the server MUST start without network access.
- An integration that is not implemented MUST NOT be faked. "Merge into main" is a step
  inside Contexta, feature branches are not Git branches, and the UI says so.
- Runtime data lives in `.contexta/` (gitignored). Data that ships lives in `seed/`, which is
  copied into an empty data directory on first start.
- One server process per data directory. Every file write is atomic.
- A product marked local-only is kept on this machine: the server MUST refuse to listen on a
  non-loopback address while one exists.

Rationale: the product must be evaluable and usable on one machine, and users must never be
misled about what is connected.

### V. Privacy and Secret Safety (NON-NEGOTIABLE)

- Secrets MUST NOT be hardcoded. GitHub and AI credentials MUST NOT reach the frontend.
- Keys, request headers, prompts and model output MUST NOT be logged. Client messages MUST
  NOT carry provider response bodies, URLs with credentials or configuration values.
- Only approved, merged, active items, the brief and the rules engine's findings MAY be sent
  to an AI provider, plus, with a fix request, the reviewer's notes on the selected entries:
  never drafts, pending, rejected or feature-branch work, reviews, activity, or people's names
  or emails. A note that names a product member MUST be refused.
- A local-only product MUST NOT be sent to any AI provider.
- Generating, fixing or updating MUST show a data notice first: the provider, the model, what
  is sent in full and as summaries, and its size, with the provider's data-use terms where
  they apply.
- Products created locally and the names of real people stay in the runtime data directory.
  They MUST NOT appear in `seed/`, tests, fixtures, docs or commit messages.

Rationale: product context is confidential. A single leaked key or prompt is a breach that no
feature can justify.

### VI. Honest Identity and Status

- Identities are simulated ("acting as", `X-Contexta-Actor`) until verified sign-in exists.
  The UI, API and exports MUST say so (`identity: simulated`) and MUST NOT claim that
  approvals are verified.
- Permissions, distinct person IDs and approvability are enforced by the server. The
  frontend shows the server's decision and never makes its own.
- Labels and copy MUST state only what is true: no wording may imply that the main context
  or role instructions are generated automatically. Role instructions MUST say that they are
  AI-written from the approved main context MCD-… and who approved them (the role's team
  supervisor), or that they are waiting for that approval.
- Who sees which role instructions decides only what each person is shown. While identities
  are simulated, the UI MUST NOT present it as access control.
- Shared deployment MUST NOT happen before the production-readiness gate
  (`docs/04-ai-main-context.md`, section 13) is met: verified sign-in, authorization and
  approvals on that identity, TLS, AI data terms approved for the data, and one instance per
  data directory. The server warns at startup when it listens on a non-loopback address.

Rationale: governance is the product. Overstating what Contexta verifies would make every
approval in it meaningless.

### VII. Agent-Ready Context for Every Role

- Every role on a product's team MUST be able to get its instructions. That means the role
  templates (Product Manager, Associate Product Manager, Engineering Manager, Backend,
  Frontend, iOS and Android Developer, QA Engineer, Product Designer, DevOps Engineer) and
  custom roles, which use the `general` guide. A feature that produces role output MUST work for every role, or its spec
  MUST name the roles it leaves out and why.
- Two kinds of instructions exist per role, and they keep distinct names: **agent
  instructions** tell an agent how to *write context* for Contexta; **role instructions**
  tell an agent how to *build with* approved context.
- Role output is scoped deterministically to what matters to the role: its role context, the
  categories its role guide reads and the items one relationship away (both sent as summaries
  and facts), the relevant main-context sections and the findings about them. Unrelated items
  and sections are left out. AI-written entries are short and
  imperative, within limits the spec sets and the answer checks enforce.
- Every export starts with YAML frontmatter that states what the file is (`contexta`,
  `format`), the product and role, its `source` (`ai-approved` for an approved main context
  or approved role instructions, which add `approved_by` and `generated_from`, or
  `rules-engine`), its freshness with reasons, and `identity`. A JSON manifest lets a script check whether a
  committed export is still current. Changing an export's structure or frontmatter MUST bump
  its `format` and update the docs that describe it.
- Every entry cites item IDs, and every cited item is listed under Sources with its version,
  hash and owner, so an agent can check a claim and knows whom to ask.
- Every role export carries Contexta's fixed rule for missing, ambiguous or contradictory
  information: don't guess, stop and ask, never pick between sources that disagree, treat
  assumptions as unconfirmed, and ask for a current export when the file is outdated.
- Every role always has usable output. Without approved, current role instructions (no
  approved main context yet, not generated or not approved for the active main context, a
  local-only product, or AI off), the deterministic rules-engine role view is exported,
  labelled as such, with the reason.
- Output is plain Markdown that any coding agent can read. It MUST NOT depend on one agent
  vendor's file format or features.
- Exports are files people download or copy, commit next to their code and reference from
  `AGENTS.md` or `CLAUDE.md` by hand. Contexta MUST NOT write to a repository or overwrite
  agent files. Doing either, or serving context through an MCP or agent API, needs an
  approved proposal first.

Rationale: Contexta's output is read by AI coding agents and the people who direct them. An
agent can only follow context that is scoped to its job, structured, cited and honest about
its status. Anything less and it guesses, and a guess built on product context looks like a
decision.

## Technology and Data Constraints

- Stack: a Go API (`cmd/contexta` and the packages under `internal/`) and a React +
  TypeScript web app (Vite, Vitest) in `web/`. Changing the stack requires an amendment.
- Storage: Markdown and YAML files, JSON records and an append-only `events.jsonl`. No
  database, graph database or vector database at the current scale; changing this requires an
  approved proposal.
- Go dependencies are vendored (`GOFLAGS=-mod=vendor`); after changing `go.mod`, run
  `go mod vendor`. New heavy dependencies on either side need the maintainer's approval first.
- The model is product-centered: the product is the root, categories are not roles, and the
  status axes (approval, lifecycle, certainty, validation, provenance) are never merged into
  one status.
- The category list is kept in sync between `internal/domain/category.go` and
  `web/src/lib/labels.ts`, and a Go test enforces it.
- The API binds to loopback by default.
- Not built until an approved proposal adds them: a CLI, an MCP or agent API, GitHub-backed
  storage and pull requests, and integrations such as Jira.

## Development Workflow and Quality Gates

- Each feature starts with a written proposal: a `docs/0N-*.md` phase spec, or a Spec Kit
  spec and plan. It covers the data model, API, UI and open questions, and it MUST be approved
  before any code is written. Scope MUST NOT expand silently.
- Before editing, read `docs/product-model.md`, `docs/context-lifecycle.md`,
  `docs/architecture.md`, `docs/testing.md` and the feature's spec.
- Work proceeds one approved milestone at a time. After implementing a step, stop for review
  before running further tests or going beyond that step.
- Test suites and the app run only with the maintainer's approval. Static checks (`go vet`,
  `npm run typecheck`, `npm run build`) may run at any time.
- Work happens on feature branches. Never push to `main`, and never commit or push without
  being asked. The maintainer merges pull requests.
- Every milestone ships with deterministic Go and Vitest tests for its rules: temporary
  directories, a fixed clock, mocked HTTP, and no network or credentials.
- Merge gate: `go test ./...`, `cd web && npm test`, `npm run typecheck` and `npm run build`
  pass. README, the docs, `docs/testing.md` and `AGENTS.md` are updated where behavior or
  rules changed, and `OVERVIEW.md` and `OVERVIEW.fa.md` stay true.
- Contradictory or missing requirements are raised with the maintainer as open questions,
  never resolved by assumption.

## Governance

- This constitution supersedes other project practices. `AGENTS.md` is the runtime guidance
  file for coding agents and MUST stay consistent with it. When they conflict, this
  constitution wins, and `AGENTS.md` is corrected in the same change.
- Amendments are proposed as a change to this file with the reason for each change, and take
  effect when the maintainer approves them. Affected docs and `AGENTS.md` are updated in the
  same change.
- Versioning follows semantic versioning. MAJOR: a principle is removed or redefined
  incompatibly. MINOR: a principle or section is added or materially expanded. PATCH:
  clarifications and wording.
- Compliance: every Spec Kit plan passes the Constitution Check before research and again
  after design. Every review checks the change against these principles. A deviation needs a
  written justification in the plan's Complexity Tracking, or an amendment first.

**Version**: 3.0.1 | **Ratified**: 2026-10-19 | **Last Amended**: 2026-10-21
