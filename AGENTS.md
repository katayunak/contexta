# Contexta

Keeps product knowledge consistent across a team: contributions are reviewed, merged
by the product's supervisor, and each product's main context is generated from merged
items only. Overview, config and limitations: README.md.

## Stack
- Go API: `cmd/contexta`, `internal/{domain,app,httpapi,store,content,guide,config}`.
- React + TypeScript (Vite, Vitest) in `web/`.
- Markdown files are the source of truth. No database. No AI inside the product:
  everything is deterministic and explainable.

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
- Never hardcode secrets; never expose GitHub credentials to the frontend.
- The app must keep working locally with no external integration configured.
