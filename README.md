# Contexta

Contexta keeps product knowledge consistent across a team. Each **product** (for example *Bill*) has its own team and roles, capabilities (for example *Payments*), and context items contributed by any role. Every contribution is reviewed, then **merged into main by the product's supervisor**, and the product's **main context is generated from merged items only**, with links back to every source.

| Area | What it does |
|---|---|
| Product Catalog | List products; create one with its brief, Product Manager, supervisor and capabilities |
| Overview | Brief, team, status and the generated main context: sources, conflicts, gaps, open questions |
| Team & Roles | Product-specific members and roles (templates plus custom); designate the PM and supervisor |
| Context Explorer | Browse by capability as a list or a map; filter; inspect items and their relationships |
| Context graph | The main context at the center, its sections around it and the approved items that build each one, with their relationships; filter by platform and capability, show drafts as faded ghosts, inspect an item's content or its raw file. A list view shows the same content as text |
| My work | **Add context**: upload or paste files in Shared, Backend, Frontend, Android or iOS sections, one draft per file. Or write drafts with references, facts, relationships, assumptions and open questions; submit for review. A Guide panel shows the category's questions and template. Follow your contributions to the merge, and see reviews assigned to you and your feature branches |
| Context guide | Per role: the categories to write first, the questions each answers and its template, plus **agent instructions** to copy into your own coding agent (Claude Code, Cursor, Copilot) so it drafts context files from your code. Each product has its own guide file, started from the base guide |
| Feature branches | Separate lines of context for features in progress, started from main. Everyone adds context per platform; approved contributions join the feature's context at once. Shows changes and conflicts vs main and the feature's context. The supervisor merges or closes a feature |
| Review Queue | Approve, reject, request changes, reassign reviewers. The PM or supervisor accepts or rejects the **relationships Contexta finds** in submitted context. Approved contributions wait for the merge |
| Supervisor panel | Supervisor only: merge approved contributions into main one by one or all at once, or send them back; merge or close feature branches; reviews waiting for you; context health |
| Changes & Impact | Direct and possible downstream impact, stale relationships, owners and QA scenarios for a change |
| Activity | Contribution, review, merge, feature branch, team and main-context generation events |

## Prerequisites

Go 1.26+ and Node.js 20+ with npm. No accounts, credentials or external services are needed.

## Run locally

Start the API from the repository root:

```bash
go run ./cmd/contexta
```

In a second terminal, start the web app:

```bash
cd web && npm install && npm run dev
```

Open http://localhost:5173. The first start copies `seed/` (the Bill and Rewards demo products) into `.contexta/`. All changes are saved there. To reset the demo, stop the server and delete `.contexta/`.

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
| `CONTEXTA_SHUTDOWN_TIMEOUT` | `10s` | Grace period on SIGINT/SIGTERM |

## Known limitations

- **No authentication.** "Acting as" is a demo identity sent in the `X-Contexta-Actor` header. Do not expose the server beyond localhost.
- **No GitHub integration.** Approved content is stored as Markdown files, but no branches, commits or pull requests are created. Contributions show "no pull request". "Merge into main" is a step inside Contexta, not a Git merge, and feature branches are not Git branches.
- **No MCP or agent API**, and **no AI inside Contexta**: the main context, the agent instructions and the relationships Contexta finds are all built deterministically from data. The agent instructions are text for *your* coding agent; Contexta never calls one.
- Single-process file storage. Writes are serialized in memory, so do not run several servers on one data directory.
- The web bundle is about 700 kB (mostly Markdown rendering), so Vite warns about chunk size.
- A product's guide is edited in its `guide.yaml` file (in Git); there is no in-app guide editor yet.

## Documentation

- [Product model](docs/product-model.md): products, roles, capabilities, ownership
- [Context lifecycle](docs/context-lifecycle.md): review, relationships, main-context generation
- [Architecture](docs/architecture.md): components, storage, data flow
- [Testing](docs/testing.md): coverage and commands
- [Product discovery](docs/01-product-discovery.md): the original Phase 1 analysis
- [Upload, merge gate and feature branches](docs/02-branches-merge-upload.md) and [context guide and graph](docs/03-context-guide-graph.md): design proposals
