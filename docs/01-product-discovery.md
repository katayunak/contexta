# Contexta — Phase 1: Product Discovery

Status: draft for review · Date: 2026-10-14 · Phase: 1 of 5 (no code yet)

---

## TL;DR

1. **The core problem is propagation, not storage.** When a cross-role decision (a business rule, an API contract, an acceptance criterion) changes, the people and agents working on other surfaces find out late or never, and act on stale or partial context. "Knowledge is scattered" is true but not differentiating: wikis already exist and still rot.
2. **The unit of value is an addressable decision, not a document.** Impact analysis, staleness and conflict detection only work if links point at specific rules and contracts. Document-to-document links ("Backend depends on Business Rules") are always true and never useful.
3. **The smallest useful MVP is "context-as-code" for one real product.** Markdown with stable item IDs in Git, a CLI plus CI check that flags affected items and their owners when something upstream changes, and an MCP server that gives coding agents task-scoped context. No hosted service, no graph DB, no vector DB.
4. **The riskiest assumption is that people will keep it up to date.** Requirements traceability tools have had "suspect links" since the 1990s. Outside regulated industries they failed because the people who paid the maintenance cost weren't the people who got the benefit. Contexta only works if agents do most of the upkeep and contributors get value back right away.
5. **Prove it with an agent eval, not a dashboard.** Replay 15–20 real historical tasks with and without Contexta context and count violations of requirements. That gives a usable signal in weeks. Defect-rate metrics take quarters.

---

## 1. The core problem

### Restated

> When a decision that crosses team boundaries changes, the people and coding agents implementing it on other surfaces learn about it late or never. They then build against stale, partial, or unapproved context. The cost shows up as inconsistent behavior across platforms, rework, requirement-mismatch defects, and repeated "what's the actual rule here?" conversations.

There are two moments where the platform has to deliver value. Everything else exists to support them:

| Moment | Question | Who asks |
|---|---|---|
| **Moment of change** | "I'm changing X. What and who downstream is affected, and are they now out of date?" | Owner of an upstream decision (PM, tech lead, API owner) |
| **Moment of action** | "I'm about to implement or test Y. What is the current, approved context I need, and what's still undecided?" | Engineer, QA, or their coding agent |

### Why "knowledge is scattered" is the wrong framing

If the problem were scattered knowledge, the answer would be search: Glean, Confluence/Notion AI, or an LLM over everything. Those tools exist and don't fix the failures in the brief because:

- They return **whatever matches**, with no idea which version is authoritative, approved, or superseded.
- They can't tell you that **something is now stale** because something else changed.
- They give an agent **more text**, which isn't the same as correct text. An agent with a confident, outdated rule is worse off than one that knows the rule is undecided.

### Primary users for v1

- **Primary: an engineer and their coding agent at the moment of action.** This is where the value is easiest to measure (agent output quality, time spent building context).
- **Primary: the owner of upstream decisions (PM / tech lead) at the moment of change.** They need impact visibility ("who's affected?") and coverage ("has every platform implemented and tested this rule?").
- **Secondary: QA.** QA is a natural fit because test scenarios *validate* requirements, which creates the most mechanically checkable link in the system.
- **Later: design, SRE, other roles.** Their context matters, but it's less often the cause of cross-team inconsistency, and including them early widens the scope.

### The contributor ≠ beneficiary trap

PMs write requirements and engineers benefit. Engineers document constraints and PMs benefit. Any knowledge system where contributors don't benefit directly will decay. Each role needs a selfish reason to contribute:

- **PM:** "Show me which platforms have implemented and tested my rule, and tell me who's affected before I merge a change."
- **Engineer:** "My agent gets the right context with one command instead of 10 minutes of copy-paste, and it stops implementing the old rule."
- **QA:** "Show me requirements with no test coverage, and tell me when a rule I test has changed."

If v1 doesn't deliver these, adoption will fail no matter how good the architecture is.

---

## 2. How this differs from existing tools

| | Docs tools (Confluence, Notion) | PM tools (Jira, Linear) | AI coding assistants (Claude Code, Cursor, Copilot) | **Contexta** |
|---|---|---|---|---|
| Unit | Page | Ticket | Repo files + session | **Addressable item** (rule, contract, scenario) inside a doc |
| Time model | Snapshot that rots | Delta that gets closed | One session | **Current approved state** + full history |
| Relationships | Untyped hyperlinks | Ticket links | Nothing across repos or roles | **Typed item links, pinned to the version they were checked against** |
| Change propagation | None | Manual | None | **Affected downstream items + owners flagged automatically** |
| Trust signal | Everything looks equally authoritative | n/a | Whatever is in the prompt | **Lifecycle, provenance and certainty on every item** |
| Agent consumption | Search / dump | API | Native, but per repo, per agent, single role | **Task-scoped bundle via MCP/CLI, with warnings** |

**Tickets describe changes. Contexta holds the current state of the product.** A closed Jira ticket is a dead record of a decision. Contexta holds the decision as it stands today.

### Prior art (be honest about it)

- **Requirements traceability tools** (DOORS, Jama, Polarion) have had typed links and "suspect link" flagging for decades. They work in regulated industries where compliance pays for the upkeep, and failed almost everywhere else because the upkeep was manual.
- **Docs-as-code and ADRs** put knowledge in Git next to code. Good for engineers, but no cross-role links and no impact analysis.
- **Code-coupled documentation tools** detect when docs drift from the code they describe. That covers part of the staleness problem.
- **Per-repo agent instruction files** (CLAUDE.md, AGENTS.md, Cursor rules) give agents context, but per repo, hand-maintained, with no ownership, approval, or cross-role links.

**Contexta's bet** is that coding agents change the economics of traceability in two ways:
1. They **lower the cost of upkeep**: they draft items, propose links, and summarize diffs.
2. They **raise the cost of stale context**: an agent implements the outdated rule quickly, confidently, and at scale.

If the bet is wrong (agents don't meaningfully reduce upkeep, or curated context doesn't measurably beat "agent reads the repo"), Contexta becomes a lightweight Jama and dies the same way. **The MVP has to test this bet directly.**

---

## 3. The smallest useful MVP

### What the MVP must prove

| # | Hypothesis | How we test it |
|---|---|---|
| H1 | Task-scoped, approved context measurably improves coding agent output | Agent eval on replayed historical tasks: with vs. without Contexta |
| H2 | Item-level links + version pins flag the right downstream items when something changes, without drowning people in noise | Recall/precision of suspect flags, judged by item owners during the pilot |
| H3 | Contributors keep it up to date when it lives in their existing workflow (Git/PRs) and agents do the drafting | Unprompted weekly contributions per role after week 4 |

If H1 fails, there's no product. If H2 fails, it's a wiki. If H3 fails, it rots.

### MVP scope: "context-as-code" for one real product

**In scope**
1. **Context format.** Markdown files with YAML frontmatter, organized by product → capability/component. Each important block (rule, contract, scenario) gets a stable ID (`BR-012`, `API-PAY-SCHED`, `QA-PAY-031`). Three authored link types. Required metadata: owner, kind, lifecycle status.
2. **CLI** (one core library behind the CLI, CI and MCP):
   - `lint`: schema, broken links, missing owners, duplicate IDs, open questions.
   - `impact <id | diff>`: downstream items and their owners.
   - `stale`: suspect links (an upstream item changed after the downstream item was last checked against it).
   - `context --task … --for <component|role>`: builds a token-bounded bundle for an agent.
   - `ack <id>`: the downstream owner confirms "still correct against the new upstream version" and re-pins the link.
   - `index`: generates the product's main context page.
3. **CI check** (e.g. a GitHub Action). On any PR that touches context, it posts a comment listing affected items, their owners, new suspect links, and coverage gaps (a requirement with no `implements` or `validates`). CODEOWNERS routes the review. **The PR is the notification system.**
4. **MCP server** (local, stdio, read-only) exposing the same queries to Claude Code and other MCP-capable agents: `get_item`, `search`, `impact`, `context_for_task`. Agents contribute the same way they already change code: by editing files in a branch and opening a PR.
5. **Generated main context page** per product: an index of capabilities, items, owners, coverage and suspect links. It's never edited by hand.
6. **Agent eval harness.** It ships as part of the MVP because it's what proves the MVP works.

**Out of scope (with the reason)**
- Hosted service, web UI, user accounts, multi-tenancy. Git hosting already provides auth, review and history. *Exception: see question 4.*
- Graph database. A few hundred to a few thousand items is a breadth-first search in memory, or a recursive CTE.
- Vector database / embeddings. Explicit scoping, link traversal and full-text search come first. Add embeddings only if the eval shows recall gaps.
- General LLM conflict detection. It's a research problem with a high false-positive risk. Structural checks come first.
- Two-way sync with Confluence/Jira. That's a sinkhole. At most a one-time import, plus ticket IDs referenced from items.
- Push notifications, Slack bots, agent orchestration.
- Cross-product search, dashboards, analytics UI.

### Capability triage (your list of 12)

| # | Capability | MVP? | How |
|---|---|---|---|
| 1 | Product management | Yes, trivial | A product is a directory + manifest |
| 2 | Role-based contributions | Yes, borrowed | Ownership in frontmatter + CODEOWNERS. No custom RBAC |
| 3 | Central product context | Yes | Generated index, never authored |
| 4 | Context graph | Yes, core | Item-level typed links in a derived in-memory/SQLite index |
| 5 | AI agent integration | Yes, core | MCP (read) + CLI. Writes go through PRs |
| 6 | Change impact analysis | Yes, core | Link traversal from changed items, run in CI |
| 7 | Conflict detection | Partial | Structural only: broken links, coverage gaps, suspect links, unresolved questions. LLM checks later |
| 8 | Context freshness | Yes, core | Version-pinned links → deterministic suspect flags |
| 9 | Review & approval | Yes, borrowed | PR = proposal, merge by owner = approval |
| 10 | Search & retrieval | Basic | Scoped full-text search within a product. Cross-product later |
| 11 | Audit history | Yes, free | Git history + commit trailers for provenance |
| 12 | Integrations | Minimal | Git + CI only. Issue tracker referenced by ID, not synced |

### How your example workflow runs in the MVP

1. The PM opens a PR adding `BR-031`, or asks an agent to draft it from a ticket and then edits it.
2. The CI comment lists the capability's downstream items (API contract, web/mobile behavior, QA scenarios) and their owners, and flags that `BR-031` has **no** `implements`/`validates` links yet.
3. CODEOWNERS requests reviews from those owners. That's the notification, with no new infrastructure.
4–5. The backend engineer runs their agent with `contexta context BR-031 --for backend`. The agent proposes an update to `API-PAY-SCHED` that links to `BR-031`.
6. QA (or QA's agent) adds scenarios with `validates: BR-031`.
7. Lint blocks or warns on open questions, unresolved assumptions, broken links and remaining coverage gaps. *(Semantic contradiction detection is post-MVP.)*
8. Owners approve and merge. AI-authored content can't reach `main` without a human owner's approval.
9. The generated index updates.
10. During implementation, the agent pulls a bundle over MCP: approved items only, with open questions and suspect links shown as explicit warnings.

**Steps 3–5 change from "the platform pushes to agents" to "the platform flags owners, who pull."** Orchestrating agents across teams is a separate, much harder product.

### Pilot success criteria (proposed targets, to be calibrated against a baseline)

| Metric | Target | Type |
|---|---|---|
| Requirement/acceptance-criteria violations by an agent on 15–20 replayed historical tasks, with vs. without Contexta | ≥ 40% fewer, with no more tokens | Gate (H1) |
| Recall of genuinely affected downstream items when an upstream item changes | ≥ 90% | Gate (H2) |
| Precision of suspect flags (owner agrees the flag needed attention) | ≥ 70% | Gate (H2) |
| Unprompted contributions per pilot role per week, weeks 4–8 | ≥ 1 | Gate (H3) |
| Time to assemble agent context for a task | From baseline (measured) to < 1 min | Track |
| Requirement-mismatch defects per release | Down vs. baseline | Track (lagging, noisy) |
| New engineer time to first merged PR on the product | Down vs. baseline | Track (lagging) |

**Start now, before building anything:** tag defects whose root cause is a requirement mismatch or cross-team inconsistency. Without a baseline, the lagging metrics can't be measured.

---

## 4. Key architectural decisions and risks

### Decisions (recommendation first; detailed in Phase 3)

**D1. Source of truth: Git-backed Markdown, with a derived index.**
- *Why:* versioning, branching (proposals), review (PRs), concurrent edits (merge), audit (log) and provenance (commit author + trailers) all come with Git. Agents already read and write files natively. No lock-in.
- *Cost:* non-engineers find Git workflows hard. Aggregating across repos needs work. The schema is enforced by lint, not by a database.
- *Alternative:* a database-first platform with a web editor is easier for PMs, but means rebuilding review, history and merge, and agents become API clients instead of file readers.
- *Reversibility:* moving from files to a DB later is a straightforward import. Moving from a DB to files is not. **This decision depends on question 4.**

**D2. Item-level granularity.** Documents are for humans. IDs are for links. Links target items (`BR-012`), not documents. Agents can assign IDs, and lint enforces uniqueness. Without this, impact analysis turns into an LLM guessing over prose.

**D3. Staleness = version-pinned "suspect links", computed deterministically.** Each link records the content hash of its target as of the downstream owner's last check, in a lockfile maintained by the tool (similar to `go.sum`). If the target's hash changes, the link becomes suspect until the downstream owner runs `ack` or updates the item.
- This is cheap, explainable and testable.
- An LLM may later *triage* suspect links (is this change material?), but it never decides alone.

**D4. Governance through Git, with status split into separate axes.** Your list (human / AI / verified / assumption / proposed) mixes four independent dimensions:
- **Provenance:** human or agent (which agent, which session). Taken from commit metadata.
- **Lifecycle:** proposed (on a branch/PR) → approved (merged by owner) → deprecated / superseded.
- **Certainty:** decided, assumption, or open question. Marked inline; agents are told to surface these, never guess.
- **Evidence:** approved only, or also verified (linked to an executable check that passes in CI). *Approved ≠ true in production.* "Verified" needs an operational definition; it shouldn't be a label people apply.

"AI content is never automatically authoritative" then follows from branch protection: only an owner's merge makes something approved.

**D5. No graph database.** At pilot scale (hundreds to low thousands of items), impact traversal is a breadth-first search in memory. When a hosted service exists, Postgres with an edges table and recursive CTEs is enough. A graph DB is justified only by traversal complexity or scale we don't have.

**D6. Retrieval = scope → seed → traverse → budget, with warnings.**
- *Scope:* product, capability/component, role.
- *Seed items:* from an explicit ID (ticket/branch/task), from code paths mapped to items, or from full-text search.
- *Traverse:* 1–2 hops along typed links.
- *Budget:* fit the bundle to a token budget, approved items first.
- *Warnings:* always include open questions and suspect links.
- Embeddings only if the eval shows explicit structure misses relevant items.
- **Wrong context is worse than no context**, so the bundle must make its uncertainty visible.

**D7. Agent integration: MCP for reading; normal file edits + PRs for writing; CLI for everything else.** Behind all three sits one core library, so CI, CLI and MCP never disagree. No custom write API or agent orchestration in v1.

**D8. Code ↔ context linkage via path globs on items** (`code: services/billing/schedule/**`). This enables the highest-value drift check later: "this PR changes code under `API-PAY-SCHED` but doesn't touch or ack its context." It's a warning in the MVP, never a blocker.

**D9. Repo topology: a dedicated context repo, or `/context` in a monorepo.** A dedicated repo is easier for cross-role ownership. Co-locating with code is better for drift detection. A hybrid (context repo + per-code-repo mapping file) is likely, but **this depends on question 3.**

**D10. Security.**
- In the MVP, Git permissions are the authorization model.
- The real concerns are (a) secrets and PII ending up in context (lint for them), and (b) data leaving the company through LLM APIs, both in the eval and in agent use.
- Tenant isolation only matters if this becomes SaaS (question 1).

### Risks (ranked)

| # | Risk | Why it's serious | Mitigation |
|---|---|---|---|
| R1 | **Upkeep decay.** Context rots like every wiki | This kills most knowledge tools | Live in the Git/PR workflow; agents draft; CI catches drift; each role gets value back (see §1) |
| R2 | **Alert fatigue.** Too many suspect/conflict flags | One week of noise and people ignore all flags | Item-level links, cheap `ack`, measure precision, no LLM-only blocking |
| R3 | **Confidently wrong agents.** Bad retrieval is worse than none | Agents act fast on whatever they get | Approved-only by default; explicit uncertainty; eval harness in the MVP |
| R4 | **Over-modeling.** A rich ontology nobody fills in | Every required field adds friction | Three link types, five required fields, everything else optional |
| R5 | **Value is hard to prove** | Defect metrics are slow and noisy | Agent eval gives a signal in weeks; start defect tagging now |
| R6 | **Non-engineer friction with Git** | PMs are the most important upstream authors | Agents draft from tickets, PM reviews in the GitHub UI; thin web editor only if needed (question 4) |
| R7 | **Scope creep** into a Confluence + Jira + Backstage replacement | The vision invites it | Stay focused on the two moments (change, action) |
| R8 | **Incumbents bundling AI knowledge features** (if commercial) | Distribution beats features | Differentiate on governance + propagation, not storage or search (question 1) |

---

## 5. What I'd remove, simplify, or change in the proposal

1. **Reframe the product.** Go from "connected documents" to "authoritative cross-role decisions that propagate to every human and agent who depends on them." Documents are the interface, not the product.
2. **Organize by capability/component, not by role.** Separate iOS and Android documents invite duplication and divergence. Use "Mobile behavior" with explicit platform differences. Role becomes *owner metadata*, not a folder.
3. **Link items, not documents.** See D2.
4. **Cut the relationship types from six to three authored types:** `implements`, `validates`, `depends_on`.
   - *Conflicts with* is a **finding** the system produces, not something people author.
   - *Supersedes* is lifecycle/history.
   - *Defines the contract for* is `implements` pointing at a contract item.
   - Add types only when something treats them differently.
5. **Split the status list into four axes:** provenance, lifecycle, certainty, evidence (D4).
6. **Generate the main context document.** It's a generated view, never hand-written. Hand-maintained index pages are the first thing to rot.
7. **Replace push and agent orchestration (workflow steps 3–5)** with "flag the owners on the PR; owners and their agents pull."
8. **Narrow conflict detection** to structural checks in the MVP. Later, add *one* narrow LLM check where the ground truth is structured (e.g., business rule vs. OpenAPI schema constraints), and measure its precision before expanding.
9. **Borrow approval, audit and versioning from Git** instead of building them.
10. **No sync integrations in v1.** Reference ticket IDs; at most a one-time import.
11. **Add what's missing:**
    - The **agent eval harness** and **baseline metrics**: proof is part of the product.
    - A **coverage view** (requirement → implemented on web/iOS/Android/backend → validated by QA). This is the PM's selfish reason to contribute.
    - An **"open question" channel** that agents must surface rather than resolve by guessing.
    - A **deprecation path** for items, so old rules stop showing up in retrieval.

---

## 6. Questions before we design the MVP

These are the only open questions that change the direction. Everything else I'll propose defaults for in Phase 2.

1. **Internal tool or commercial product?** Is this first for your own org/team, or something you intend to sell? *This decides multi-tenancy, auth, how polished the UX needs to be, and whether R8 matters.*
2. **Is there a real pilot product and team?** Is Bill Payment real or illustrative? Which roles would actually take part for 6–8 weeks, and who is the internal champion? *Without a real pilot, H1–H3 can't be tested.*
3. **Where does product knowledge and code live today?** Confluence / Notion / Google Docs / Jira / GitHub? Monorepo or many repos? GitHub or GitLab? *This decides D1 and D9, and what the CI check plugs into.*
4. **Will PMs, QA and designers work through PRs (the GitHub web UI is enough), or is a web editor a v1 must-have?** *This is the biggest fork: MVP-A (no server) vs. MVP-B (a thin web editor that writes PRs, roughly +40% scope).*
5. **Which coding agents does the team use today** (Claude Code, Cursor, Copilot, Codex, others), and are MCP servers allowed by policy? *This decides whether MCP is enough as the agent interface.*
6. **Give me 2–3 recent, concrete incidents** where cross-role context failure caused a defect or rework (what changed, who didn't know, what broke). *They test whether the problem is real, set the MVP's priorities, and become the first eval cases.*
7. **Constraints:** Can product context be sent to third-party LLM APIs? Is self-hosting required? Who is building this, and on what timeline? The repo path suggests Go. Is that the intended stack? *These set the security posture and how much scope fits.*
