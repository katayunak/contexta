# Contexta

Keeps product knowledge consistent across a team: contributions are reviewed and merged
(product context by the Product Manager, everything else by the Engineering Manager, who is
the product's supervisor), and each product's main context is generated from merged items
only. Overview, config and limitations: README.md.

## Stack
- Go API: `cmd/contexta`, `internal/{domain,app,httpapi,store,content,guide,export,ai,config}`.
- React + TypeScript (Vite, Vitest) in `web/`.
- Markdown files are the source of truth. No database.
- AI drafts, people approve the main context. The rules engine (sources, conflicts, gaps,
  stale links) stays deterministic and explainable. AI-written documents (`internal/ai`,
  `docs/04-ai-main-context.md`, revised by `docs/05-one-draft-teams-role-scope.md`) cite
  their sources and never change an item. Every AI document is a draft until approved: the
  main context by the PM and the EM, a role's instructions by its team's supervisor (PM for
  the product team, EM for the tech team). One draft per document; a draft that isn't right
  is fixed in place (the reviewer selects entries, the AI rewrites only those). AI runs only
  when a person asks. AI is off by default; providers sit behind `ai.Provider` (Gemini over
  plain `net/http`, and a fake).

## Read before editing
- Product and review rules: `docs/product-model.md`, `docs/context-lifecycle.md`
- Storage, data flow, frontend: `docs/architecture.md`
- Tests: `docs/testing.md`
- Phase specs: `docs/0N-*.md` — read the one for the feature you're working on.

## Commands
- `go run ./cmd/contexta` (API on 127.0.0.1:8080) · `cd web && npm run dev` (5173, proxies `/api`)
- `go test ./...` · `cd web && npm test && npm run typecheck` · `cd web && npm run build`
- `GOFLAGS` is `-mod=vendor`: after changing go.mod, run `go mod vendor`.

## Data
- `.contexta/` is runtime data (gitignored). `seed/` is copied into an empty data dir
  on first start — change `seed/` for data that should ship.

## Rules
- Never push to main. Don't commit or push without asking.
- After implementing a step, stop for review before running further tests or going beyond that step.
- Never silently resolve contradictory context or invent missing facts; surface them
  as conflicts or open questions.
- Pending, rejected and draft items never influence the generated main context.
- Never hardcode secrets; never expose GitHub or AI credentials to the frontend. Never log
  keys, request headers, prompts or model output; client messages never carry provider
  response bodies.
- Only approved, merged, active items are sent to an AI provider (plus a reviewer's notes
  with a fix request): never drafts, pending, rejected or feature-branch work, people's names
  or emails. A local-only product is never sent to any provider.
- Products created locally (`.contexta/`) and real people's names never go into `seed/`,
  tests, fixtures, docs or commit messages. Examples use Bill or Contexta.
- The app must keep working locally with no external integration configured, AI included.
- Identities are simulated ("acting as", no sign-in): never claim approvals are verified.
  Shared deployment needs the production-readiness gate (`docs/04-ai-main-context.md`,
  section 13): verified sign-in, TLS, AI data terms, one instance per data directory.
