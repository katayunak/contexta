# Proposal: one draft per document, fixing selected parts, role scope and teams

Status: **approved 2026-10-20; M9.0 committed (`5e3d0f6`); M9.1 committed (`ccc6a99`); M9.2 committed (`da48731`); M9.3 committed (`c035c12`); M9.4 committed (`407829a`); M10 UI implemented and tested (section 14).** It revises [docs/04-ai-main-context.md](04-ai-main-context.md) where they differ (sections 3, 6, 7, 9, 10, 11, 12 and 14), and each of those sections points here. The constitution was amended to v3.0.0 (section 9) and clarified in v3.0.1 (section 13).

Goals, in the maintainer's words: no clutter in the context flow; each role gets the context it needs, including what reaches it through relationships, with as few tokens as possible; the AI proposes **one** draft, and when it isn't right, the supervisor selects the wrong parts and the AI fixes only those.

## 0. Current state (baseline)

**Git.** `main` is at `6b1b6ca` (M1–M8, constitution v1.1.0). `feature/role-instructions` adds `ac114c9` (M9 and constitution v2.0.0), committed, not pushed. Uncommitted: the Spec Kit integration removal under `.specify/`.

**Shipped.**

| Milestone | What exists | Code |
|---|---|---|
| M1–M3 | Items, contributions, review routing (product context → PM, technical → supervisor, own work → the other lead), supervisor-only merge, feature branches | `domain/contribution.go` (`RouteReviewer`), `domain/feature.go` |
| M4 | Base guide and per-product `guide.yaml`; role guides with `categories` (what the role writes) and `start`; agent instructions that list every approved item; relationships Contexta finds | `internal/guide`, `domain/guide.go`, `domain/proposal.go` |
| M5 | Context graph | `web/src/features/graph` |
| M6 | Coverage, rules-engine exports (`format: 1`), `domain.ScopeRole` (R, D, F) | `internal/export`, `domain/rolescope.go` |
| M7–M8 | AI provider (`gemini`, `fake`), size check, answer checks; main-context drafts `MCD-…` (`ready`, `approved`, `rejected`), PM and supervisor approval, reject with feedback, a new draft per Generate; draft page and Generate UI | `internal/ai`, `domain/generated.go`, `app/generated.go`, `web/src/features/generated` |
| M9 (`ac114c9`) | Role instructions `RID-…`: generated automatically in a background batch when a main context becomes active, no approval (`generated`), retry, restart recovery, `role-instructions.json`; `GET …/role-instructions`, `POST …/role-instructions/retry`; role exports `source: ai-generated`. No UI yet | `domain/roleinstructions.go`, `ai/roleinstructions.go`, `app/roleinstructions.go` |

**Seed today:** Bill and Rewards (demo data). Products created locally live only in `.contexta/`, which is gitignored.

**What this proposal does to each existing feature**

| Feature | Effect |
|---|---|
| Items, contributions, merge gate | **Changed:** the PM approves and merges product-group context, the EM everything else |
| Feature branches | **Changed:** a kind (product or technical) and merge confirmations per supervisor |
| Relationships Contexta finds, suggestions, impact, graph, explorer, activity | Unchanged (activity gets new event labels) |
| Context guide (M4) | **Extended:** each role guide gains `reads`. Agent instructions list the role's items in full and other items by ID and title only |
| Rules-engine view and coverage (M6) | Unchanged |
| Role scope (`ScopeRole`) | **Extended:** adds N, the items in the categories the role reads |
| AI provider, runner, size check, answer checks (M7) | Reused |
| Main-context drafts (M7–M8) | **Changed:** one open draft; Fix selected parts and Update replace Reject and new drafts. PM and EM approval unchanged |
| Role instructions (M9) | **Changed:** generated on request per role, one per role per main context, approved by the team's supervisor, fixed in place. The background batch, retry, restart recovery and `role-instructions.json` are removed |
| Exports | **Changed:** `format: 2` (revision, approval of role instructions) |
| Team & Roles | **Extended:** a team for custom roles; the supervisor must hold the Engineering Manager role |
| Seed | **Changed:** Rewards removed, Contexta added, Bill kept |

## 1. Decisions

| # | Topic | Decision | Replaces |
|---|---|---|---|
| 1 | Teams | **Product team:** Product Manager, Associate Product Manager (new template role), Product Designer. **Tech team:** Engineering Manager, Backend, Frontend, iOS and Android Developer, QA Engineer, DevOps Engineer. A custom role belongs to the team a lead picks when creating it | New |
| 2 | Supervisors | The PM supervises the product team and the **product group** of context; the EM supervises the tech team and every other group. The product's `supervisor` is the person holding the Engineering Manager role | One supervisor with a free title |
| 3 | Product-group context | The PM approves **and merges** it, including the PM's own, which the review history shows as "approved by its author, the Product Manager". The EM never approves, merges or sends back product-group context, and can't be assigned to review it | "The other lead reviews"; the supervisor merges everything |
| 3a | Other context | The EM approves and merges it. The EM's own technical context is still reviewed by the PM, then merged by the EM | Unchanged, except who merges |
| 4 | One draft | The main context has at most one open draft. Each role has at most one role-instructions draft per active main context | Several `ready` drafts, superseded drafts |
| 5 | Not right | The reviewer selects the wrong entries, each with a note, or marks them for removal. The AI rewrites only the selected entries; Contexta keeps every other entry exactly as it was. The result is the **same draft, next revision**; approvals given to the earlier revision are cleared. There is no Reject | Reject with feedback; "sending feedback to the model" was a non-goal |
| 6 | Outdated open draft | **Update:** the AI rewrites only the sections whose sources changed, plus "In short". Same draft, next revision | Generate a new draft |
| 7 | Next main context | Starts from the active version: sections whose sources didn't change are copied, changed sections and "In short" are rewritten. Generate is refused while the active version is current | A full regeneration |
| 8 | Main-context approval | The PM **and** the EM, two person IDs | Unchanged |
| 9 | Role-instruction approval | **One approval by the role's team supervisor.** Until then, the role export is the rules-engine role view | Decision 5 of docs/04 (no approval) |
| 10 | When role instructions are generated | **On request only.** When a main context becomes active, each role without instructions for it shows a notice and **Generate**. A main-context draft alone shows nothing | Automatic background generation |
| 11 | Who sees role instructions | A role's members; the EM for the tech team; the PM for the product team. Not access control while identities are simulated | Every product member |
| 12 | Role scope | The role guide's `reads` adds the context a role needs from other roles, sent as summaries and facts. The data notice shows the input size | R, D, S and F only, all in full |
| 13 | Notes to the AI | A fix request sends the reviewer's notes with the selected entries. Notes that name a product member are refused | Principle V |
| 14 | Private products | Products created locally stay in `.contexta/` and never reach Git; the seed, tests and docs never use their names or content | New rule |
| 15 | Local-only products | A product marked `local_only: true` is never sent to an AI provider, and the server refuses to listen on a non-loopback address while one exists | New rule |
| 16 | Feature kinds | A new feature branch is either a **product feature** (may change any group) or a **technical feature** (no product-group context). A technical feature is merged by the EM. A product feature is merged once every supervisor whose group it changed has confirmed; the last confirmation merges it in one step | The supervisor merges every feature |

## 2. Teams, supervisors and review

**Teams.** Template roles have a fixed team (decision 1). The new template role is `associate-product-manager` ("Associate Product Manager": user needs, acceptance criteria and feature-level scope, under the PM); new products get it like the other templates, and existing products can add it on Team & Roles. A custom role stores `team: product | tech` in `product.yaml`, which is required when the role is created. A custom role saved before this change has no team: it is listed under "No team", and its instructions can't be generated until a lead picks one. Contexta never guesses a team.

**Supervisor.** Validation requires the supervisor to hold the `engineering-manager` role, as the PM must hold `product-manager`. `supervisor_title` stays for display.

**Review and merge for contributions** (`RouteReviewer`, merge and send back):

| Context group | Reviewer | Reviewer when the contributor is that reviewer | Merges and sends back |
|---|---|---|---|
| Product (goal, users, scope, business rules, decisions, acceptance criteria, UI/UX) | PM | The PM: "approved by its author, the Product Manager". **Never the EM** | PM |
| Engineering practices, Backend, Frontend and mobile | EM | The PM, as today | EM |
| QA | The requested reviewer, else the EM | The other lead, as today | EM |

- A pending product contribution can be reassigned only to the PM or another product-team member, never the EM, and only by the PM or its current reviewer.
- **Category changes.** A revision is routed by its new category, except that moving product-group context into another group stays product context: the PM reviews and merges it, and a technical feature refuses it. The revision stores the category it started from (`baseCategory`; revisions saved earlier get it from their base when read). A product feature needs the PM's confirmation when it changed an item that is product context on main, even if a later change in the chain kept it technical. Moving other context into the product group is product context through its new category.
- **Merge all** merges every contribution awaiting merge that the acting supervisor may merge, as one all-or-nothing batch with one regeneration. The other supervisor's contributions are listed but left alone.
- The Supervisor panel shows each supervisor their own group; the other group is read-only.
- **Feature branches** (decision 16). Creating one asks for its kind:
  - **Product feature:** any group. Merging needs a confirmation from the PM when it changed product-group context and from the EM when it changed anything else; with only one group changed, one confirmation merges it. The last confirmation merges the whole feature at once, as today. A confirmation is cleared when the feature gets a new approved change. The PM closes it.
  - **Technical feature:** product-group contributions are refused ("a technical feature can't change product context"). The EM merges and closes it.
  - A lead can turn a technical feature into a product feature at any time, and back only while it holds no product-group contributions. Features created before this change are product features; one that changed only technical context needs only the EM's confirmation, as today. The creator can still close a feature while nobody has contributed to it.

In Bill, Maya Chen (PM) approves and merges her own product context; Marcus Lee (EM) can no longer review it.

## 3. Role scope and tokens

### What a role gets

For role `r`, from approved, active items on main:

- **R, what the role writes** (unchanged): items in the categories of `r`'s role guide; for developer roles, only shared items and items for the role's platform; plus items owned by `r`. **Sent in full.**
- **N, what the role reads** (new): items in the categories listed under `reads` in `r`'s role guide that are not in R. No platform filter, because apps read the backend's API contracts. **Sent as ID, version, title, category, platforms, summary, facts, certainty and open questions, without the body.**
- **D, what is linked** (unchanged rule): items one relationship away from R in either direction, and items that contradict one of R's facts, minus R and N. **Sent like N, with the relationship type.** Until now D was sent in full.
- **S** (unchanged): the active main context's sections mapped from `r`'s categories, plus those with a paragraph citing R, N or D. Each N and D item is accompanied by the approved paragraphs that cite it, which carry its approved meaning without its body.
- **F** (unchanged): findings involving R, N or D.

Allowed citations: R, N, D and the items cited in S. When a role needs a reads item in full, a lead adds a relationship or moves the category to what the role writes. The AI never fetches more.

### Default `reads`

Added to `internal/guide/base.yaml`; a product's `guide.yaml` can change them, and entries it leaves out come from the base guide, as today.

| Role | Reads |
|---|---|
| Product Manager | technical constraint, known issue, QA scenario |
| Associate Product Manager (writes: user need, acceptance criteria, scope, UI/UX design) | product goal, business rule, product decision, known issue |
| Engineering Manager | scope, business rule, product decision, known issue |
| Backend Developer | business rule, acceptance criteria, product decision, coding conventions, testing strategy, security, technical constraint |
| Frontend, iOS and Android Developer | business rule, acceptance criteria, UI/UX design, API contract, coding conventions, testing strategy |
| QA Engineer | business rule, API contract, testing strategy, screen and flow behavior, third-party integration |
| Product Designer | scope, business rule, acceptance criteria, screen and flow behavior |
| DevOps Engineer | architecture, third-party integration, background jobs, database, development workflow |
| General (custom roles) | scope, business rule (technical decision is already one of the general guide's categories, so it isn't read) |

### Size before sending

Requests are sent as compact JSON, without indentation. Counting tokens with the provider sends the content, so it can't happen before the person agrees. The Generate notice therefore shows what Contexta can compute locally: "6 items in full, 9 as summaries, 42 KB", and the three largest items with their share ("BR-001 is 31% of this request"). Very large items are the cheapest place to save tokens: splitting one into small items, as the guide already asks, lets each role read only the part it needs. Each draft revision records the tokens the provider reports, and the role's page shows them.

### Agent instructions (M4)

The per-role agent instructions on the Guide page list the role's R and N items with their summaries under "Link your items to these", and every other approved item as one line (ID and title). Contributors are told which items their role usually links to, so relationships get declared and reach other roles through D.

## 4. One draft, fixes and updates

### Entries

Every AI-written unit has a reference that is stable within a revision: `summary.1`, `backend.2` for main-context paragraphs, and `requirements.3` for role-instruction entries, the names warnings already use. Contexta's own parts (under "From the rules engine", and the role's conflicts, rules and sources) are never selectable; they are recomputed.

### Fix selected parts

1. The reviewer opens the draft, selects entries and picks **Fix**, with a note of 1–500 characters saying what is wrong, or **Remove**.
2. Removals need no AI. Fixes send one request: the same inputs as a fresh generation, computed now, plus the entries being kept (read-only), and the selected entries with their notes.
3. The answer holds one replacement per fixed entry. Each replacement passes the entry checks, and then the whole document passes the document checks. A failing answer is never saved; the draft stays at its revision.
4. Contexta builds the next revision itself: kept entries copied byte for byte, replacements in their place, removed entries dropped, Contexta's parts recomputed. The draft keeps its ID; `revision` goes up by one.
5. Approvals recorded for the earlier revision are cleared, because the content changed.

**Who:** for the main context, the PM or the EM; for role instructions, the role's team supervisor. Fixes are allowed only on an open (not approved), current draft at the revision the reviewer saw (409 otherwise).

### Update an outdated main-context draft

When a merge outdates the open draft, **Update** (PM or EM) rewrites only the changed sections: those whose items, versions or hashes differ from what the revision recorded, sections that became covered, and "In short". Sections that are no longer covered are dropped. Unchanged sections are copied byte for byte. Same draft, next revision; approvals cleared.

### Generate

- **Main context:** with no active version, a full generation (`MCD-001`). With an active version that is outdated, a new draft built from it, as decision 7 describes. Refused with 409 while an open draft exists ("fix or update MCD-…") or while the active version is current.
- **Role instructions:** **Generate** for one role, for the active main context. Allowed for the role's members and its team supervisor. Refused with 409 when the role already has a draft for the active main context ("fix RID-…"). A failed generation saves nothing, so Generate is offered again with the error.
- Every generation, fix and update is a request that waits for the answer, like the main context today. One generation runs per product at a time (the existing flag). The background worker is removed. *M9.4 replaces the waiting request with a run on the server (section 13).*

### Labels

**Main context:** Active · current, Active · outdated (reasons), None, plus for the open draft: Waiting for approval (n of 2), Draft outdated (Update), and the revision number. "Rejected" disappears for new drafts; drafts already rejected stay readable in the history.

**Role instructions for one role:**

| Label | When |
|---|---|
| **None** (rules-engine view) | No approved main context, or AI off |
| **No approved context** | R is empty |
| **New main context: Generate** | The active main context has no draft for this role. The notice says which main context was approved, and when |
| **Waiting for approval** (by the EM or the PM, revision n) | A draft exists for the active main context |
| **Approved · current** | Approved, built from the active main context |
| **Approved · outdated** | Built from an earlier main context. Shown with the notice and Generate for the new one |

The role export uses the approved, current draft; otherwise the rules-engine role view, with the reason ("RID-012 waits for the Engineering Manager's approval").

### History

Each document keeps every draft and every revision; nothing is deleted, so no history limit is needed. There is one main-context draft per version and one role-instructions draft per role per main context, each with its revisions (who asked, when, which entries, the notes, the earlier text, tokens).

## 5. Who sees role instructions

| Person | Sees |
|---|---|
| Any member | The roles they hold |
| The EM | Every tech-team role |
| The PM | Every product-team role (the PM's, the Associate PM's and the Product Designer's) |

`GET …/role-instructions`, the history, drafts, exports and the manifest include only those roles; any other role answers 403. The main context stays visible to every member. The page says: "Without sign-in, anyone can act as anyone, so this only decides what each person is shown."

## 6. Privacy

- **Notes.** The fix dialog says: "Your notes are sent to <provider> <model> with the selected parts. Don't include names, emails or secrets." A note containing the name or email of a product member is refused (deterministic, from `people.yaml`). Notes are stored on the draft.
- **Data notice.** Shown on every Generate, Fix and Update: provider, model, the items in full and as summaries, and the size. The notice that was part of the approval confirmation goes away with automatic generation.
- **Private products.** `.contexta/` is gitignored, and Git history contains no locally created product. From now on the seed, tests, fixtures and docs use only Bill and Contexta. The test fixtures and doc examples that use an invented product with a local product's name are renamed to Bill (M9.0).
- **Local-only products** (decision 15): `local_only: true` in `product.yaml`, set by a lead on Team & Roles. Generate, Fix and Update are refused with the reason ("This product is local-only: it is never sent to an AI provider"), and the rules-engine views and exports work as with AI off. A provider can be allowed for such a product only by a later, approved change naming the provider and its data terms. The server refuses to start on a non-loopback address while a local-only product exists, instead of only warning.

## 7. Data model and API

**Files** (still no database):

- `product.yaml`: `roles[].team` for custom roles; `local_only: true`.
- `features/<id>.yaml`: `kind: product | technical` (missing means `product`) and `merge_confirmations: [{person, as, at}]`.
- `guide.yaml` and `base.yaml`: `roles[].reads`.
- `generated/<ID>.json`: adds `revision` and `revisions[]` (`{revision, kind: generated | fix | update, at, by, entries: [{ref, action: fix | remove, note, before}], generation, usage}`). The top-level answer, Markdown, sections, sources and hashes are those of the latest revision. `approvals[]` gain `revision`. Role instructions use `ready` and `approved`; a stored `generated` (only test data so far) is read as `ready`.
- `role-instructions.json` is no longer written and is ignored when present.

**API**

| Method and path | Does |
|---|---|
| `POST …/main-context/drafts` | Generate (section 4). 409 while an open draft exists or the active version is current |
| `POST …/role-instructions/{role}/drafts` | Generate one role for the active main context |
| `POST …/generated/{d}/fixes` | `{revision, entries: [{ref, action, note}]}` → the next revision. 403, 409 (stale revision, approved, outdated), 422 (note missing or names a person) |
| `POST …/generated/{d}/update` | Main context only: rewrite the changed sections of an outdated open draft |
| `POST …/generated/{d}/approve` | Main context: PM or EM. Role instructions: the role's team supervisor |
| `GET …/role-instructions` | The roles you may see, with their labels |
| `POST …/features` | Adds `kind` (`product` or `technical`, required) |
| `POST …/features/{f}/merge` | Records the acting supervisor's confirmation; the last one merges and answers with the merge result, otherwise `202` with the confirmations still missing |
| Removed | `POST …/generated/{d}/reject`, `POST …/role-instructions/retry` |

Errors and their HTTP codes are those of docs/04 section 11. M9.4 changes what the generating routes answer: `202` with a run, whose outcome carries the AI error (section 13).

**Exports, `format: 2`.** Main context: adds `revision`. Role instructions: `source: ai-approved`, `approved_by: {person, as: engineering_manager | product_manager, at}`, `generated_from`, `revision`; `reviewed` is removed. The manifest lists only the roles the exporting person may see.

## 8. UI (M10)

- **New:** the Role instructions page (`/p/:id/instructions`) with the roles you may see, their labels, the notice and **Generate** next to **Export**, and Approve for the supervisor; the page for one role (`/p/:id/instructions/:role`) with the rendered draft, the selection for fixes, revisions and tokens.
- **Changed:** the Overview's main-context panel (Generate disabled with the reason); the draft page (select entries, Fix or Remove with notes, Update, revisions; no Reject); "Waiting for your approval" in the Supervisor panel and My work adds role instructions for their supervisor; Team & Roles (team for custom roles, local-only); the new-feature dialog (Product feature or Technical feature) and the feature page (confirmations: "PM ✓ · EM: waiting"); the Guide page (each role's reads); the review reassign picker (no EM for product context).
- **Untouched:** Explorer, Graph, Impact, Add context, Catalog. Activity only gets labels.
- Generate, Fix and Update show their run as M9.4 does (section 13): the page never waits for the answer.

## 9. Constitution amendment, v3.0.0 (MAJOR)

Principle II is redefined incompatibly, so the version goes to 3.0.0. It is applied once this proposal is approved, before any code, together with `AGENTS.md` and the pointers in docs/04.

| Where | Change | Why |
|---|---|---|
| I | Replace "Only the product's supervisor merges into main" with: "The Product Manager approves and merges product-group context; the Engineering Manager approves and merges every other group and never approves or merges product-group context." | Decisions 2, 3, 3a |
| II | Replace the automatic role-instruction bullets with: the main context and each role's instructions are drafts until approved, the main context by the PM and the EM, a role's instructions by its team's supervisor (the PM for the product team, the EM for the tech team); one open draft per document, and one per role per main context; a draft that isn't right is fixed in place: the reviewer selects entries, the AI rewrites only those, Contexta keeps the rest unchanged; AI runs only when an allowed person asks (Generate, Fix, Update), never automatically | Decisions 4–10 |
| V | Allow the reviewer's notes in a fix request, after the notice; refuse notes naming a member; the role-instructions notice is shown on each Generate; a local-only product is never sent to an AI provider | Decisions 10, 13 and 15 |
| VI | Role instructions say "AI-written from the approved main context MCD-…; approved by the <supervisor role>" instead of "not reviewed by a person"; role-instruction visibility is not access control while identities are simulated | Decisions 9 and 11 |
| VII | The role templates add the Associate Product Manager; role scope adds the categories a role reads, as summaries; role exports use `source: ai-approved` with `approved_by`; without approved, current role instructions, the rules-engine role view is exported | Decisions 1, 9 and 12 |
| IV | A local-only product makes the server refuse a non-loopback address | Decision 15 |

## 10. Milestones

Each stops for review. Tests run only with approval; nothing is committed or pushed without asking.

| Milestone | Delivers | Accepted when |
|---|---|---|
| **M9.0 Seed and privacy** | Rewards removed from the seed, docs and tests (custom-role tests create their own role); Bill kept with its demo people; the Contexta product added, its context as contributions waiting for review, written by Claude Code on behalf of its demo PM from this repository's docs, and copied once into the existing `.contexta/`; real team members' names only in local data, never in `seed/`, tests or docs; invented fixtures and examples renamed to Bill; `local_only` (decision 15); `git grep` finds no locally created product or real team member | The seed loads Bill and Contexta; a local-only product can't be generated and blocks a non-loopback address; every test passes |
| **M9.1 Teams, review and merge** (backend) | Role teams and the Associate Product Manager template; the supervisor holds the EM role; the PM approves and merges product-group context, the EM everything else; Merge all per supervisor; feature kinds and merge confirmations (decision 16); reassign filter; role-instruction visibility | Routing, merge, feature and visibility tests pass; Bill's seed still loads cleanly |
| **M9.2 Role scope and tokens** (backend) | `reads`, N, summaries for N and D, the size in the notice, shorter agent instructions | Scope tests show N and D without bodies and no text from unrelated sections |
| **M9.3 One draft and fixes** (backend) | One open draft, Fix, Remove, Update, next main context from the active one, role approval by the supervisor, Generate per role; background batch removed; exports `format: 2` | Tests with `fake`: kept entries byte-identical, approvals cleared per revision, 409 on stale revisions and second drafts, notes naming a member refused |
| **M9.4 Background generation** (backend, minimal web) | Section 13: Generate, Fix with AI and Update answer `202` and run on the server; `ai-run.json`; retries for an unavailable or rate-limited provider; Cancel; interrupted runs after a restart; the run on the Overview's main-context panel and the draft page | Tests with `fake`: ending the request changes nothing; one draft or revision per successful run; retries on schedule; nothing saved on failure, cancel or interruption; 409 for a second run and for approving a draft being revised; the web shows the run after a reload |
| **M10 UI** | Section 8 | Every label in section 4 reachable; no Reject; only visible roles listed |
| **M11** | Reference trees in the app and the exported Markdown; a higher limit than 10 cited items per entry | As specified then |
| **M12** | "No approved context found" with Add context for the roles that write it | As specified then |

## 11. Decisions taken on 2026-10-20

- The PM approves and merges product-group context, the PM's own included (decision 3); the PM keeps reviewing the EM's own technical context (3a).
- Local-only products (decision 15).
- The PM sees the product team's role instructions, the Associate PM's included (section 5).
- The next main context starts from the active one (decision 7).
- Feature kinds: product features need the confirmations of the supervisors whose groups they changed; technical features are the EM's (decision 16).
- The Contexta product ships its context as contributions waiting for review (M9.0).
- Real team members' names stay in local data only (M9.0). The local copy of Rewards was moved to the Trash.
- Only the PM or the current reviewer reassigns product context (section 2), as M9.1 built it.
- A revision moving product-group context into another group stays with the PM, and a technical feature refuses it (section 2).

No questions are open.

## 12. M9.3 implementation choices

Where this proposal left a detail open, M9.3 decided as follows. Each can be revisited in review.

- **Entry references** use a dot (`backend.2`), as warnings and the draft page already did, instead of the slash written in section 4.
- **What Update and the next main context send.** The same inputs as a full generation (every covered section's items in full), with the sections kept sent read-only as `keep`. Only the answer is smaller. "In short" is therefore written with the whole product in view. A section is kept when the hash of its items as sent (content, versions, relationships and capability names) is unchanged and every item its paragraphs cite is unchanged; a section citing a changed item from another section is rewritten too. A draft generated before revisions recorded no section inputs, so the next main context built from it rewrites every section.
- **Prompts.** `main-context-v2` (sections to keep), `role-instructions-v3` (the team's supervisor reviews the instructions; v2 said nobody did), and two fix prompts, `main-context-fix-v1` and `role-instructions-fix-v1`. Each revision records the prompt it used.
- **Fixing role instructions** needs the inputs they were written from: the same sources (IDs, versions, hashes) and main-context sections. When the role's approved context changed while the main context stayed active, the draft can still be approved, but not fixed (409 saying what changed): kept entries would no longer match their sources. A new main context then allows a new draft.
- **Removals without AI** also work with AI off and for a local-only product, since nothing is sent. They are refused when the document would fail its checks (an empty In short, Role and scope or main-context section): 422, fix one of them instead.
- **Notes.** The name check matches a member's full name, email or person ID (ignoring case) and each part of the name of at least three letters written as in the team list, so "park the request" passes and "ask Park" doesn't. Agents are not checked. Notes on removals are never sent, so they are not checked.
- **Approve with a revision.** `POST …/approve` accepts an optional `{"revision": n}`; a draft fixed or updated since is refused with 409. The UI sends it.
- **Who generates role instructions:** the role's members and its team's supervisor, as section 4 says; a role without a team is refused with the reason.
- **Exports, `format: 2`.** The rules engine's revision is renamed `source_revision` everywhere (frontmatter and manifest), so `revision` always means the AI document's revision. Main-context `approved_by` keeps its list of "person (capacity)" for the current revision; role instructions have `approved_by: {person, as, at}`. The manifest gives each role's open draft with its revision, approvals and who is missing.
- **Legacy data.** Drafts without revisions read as revision 1, approvals without one approve revision 1, role instructions stored as `generated` read as `ready` (so their team's supervisor can approve them), and `role-instructions.json` is ignored.
- **Web.** M9.3 is a backend milestone. The web app only follows the API: Reject is gone from the draft page, approvals send the revision, outdated drafts say to update them, and the activity log names fixes and updates. Fixing, updating and role instructions get their UI in M10; until then they work through the API.

## 13. Background generation (M9.4)

Status: **approved, implemented and tested 2026-10-21.** Decided by the maintainer: M9.4 comes before M10, and a run retries an unavailable or rate-limited provider on its own. The choices made while implementing it are at the end of this section.

### Why

A generation is an HTTP request today. The page waits for up to `CONTEXTA_AI_TIMEOUT` (120 s) and says "Keep this page open". Closing the tab cancels the generation, and an unavailable provider gets one retry after 2 s. On 2026-10-21, generating Contexta's main context (22 items) failed four times within two and a half minutes as `unavailable`, each time with the page held open. Slow or flaky generations belong on the server, with their progress and outcome stored, not held by a browser tab.

### Current state (baseline)

Before M9.4 (M9.3, `c035c12`), generating worked like this:

- **Flow.** `app.runGeneration` (`internal/app/generated.go`) has three steps:
  1. Prepare under the lock: checks, snapshot, request.
  2. Call the provider without the lock, on the **request's context**.
  3. Save under the lock, re-checking that nothing changed meanwhile (`unchangedDraftLocked`, "was created while generating").

  Generate, Fix with AI, Update and role-instruction Generate all use it.
- **One generation per product.** The in-memory `Service.generating` flag allows one at a time. `GenerateStatusView.Running` and `RoleInstructionsView.Running` expose it, and a second request gets 409.
- **Runner.** `ai.Runner` (`internal/ai/run.go`) bounds the model limits, the token count and the answer together with `CONTEXTA_AI_TIMEOUT`. `retryOnce` retries an `unavailable` call once after 2 s. When the request's context ends, the result is `canceled`.
- **HTTP.** The four routes answer 201 or 200 with the draft only once the answer is saved, and `extendDeadlines` lifts the 30 s write timeout for them. Failures use the codes in docs/04 section 11.
- **Failures.** Nothing is saved. A `generation_failed` event records the kind, and the server log line records the kind, HTTP status, status text, detail, tokens and duration. A result discarded because the draft changed meanwhile is only logged, and answered with 409.
- **Web.** `GenerateMainContext.tsx` waits for the POST, counts the seconds, shows each error kind and waits for `Retry-After`. Fix, Update and role instructions have no UI yet (M10).
- **Shutdown** cancels running generations at once (`CONTEXTA_SHUTDOWN_TIMEOUT`). M9 ran role instructions on the server's base context with restart recovery; M9.3 removed that worker.

**What M9.4 does to each existing feature**

| Feature | Effect |
|---|---|
| Generate (main context, one role), Fix with AI, Update | **Changed:** answer `202` with the run once the request is prepared; the provider is called on the server |
| Fix with removals only, exports, freshness, history | Unchanged: removals still answer `200` at once |
| Approve | **Changed:** refused with 409 while a run revises that draft |
| One generation per product; re-check before saving; nothing saved on failure; data notice; privacy; local-only | Reused |
| `ai.Runner` | **Changed:** a retry schedule replaces `retryOnce`; the time limit bounds each try |
| Activity | **Extended:** `generation_failed` also records canceled and interrupted runs and discarded results |
| Overview's main-context panel | **Changed:** shows the run as stored on the server, with Cancel |
| Draft page | **Changed:** shows a run revising the draft; Approve disabled while it runs |
| Fix, Update and role-instruction UI | Not in M9.4: M10 builds them on the run |
| Configuration | **Changed:** `CONTEXTA_AI_TIMEOUT` bounds one try; its default goes from 120 s to 300 s |

### The run

A **run** is one generation a person asked for: Generate (the main context or one role), Fix with AI, or Update.

- **Start.** The POST checks everything that needs no provider under the lock, as today: who may ask, AI off, local-only, one open draft, the revision, the notes, and whether there is anything to write about. It then builds the request, saves the run as `running`, and answers `202` with it. A request refused at this step answers as today (403, 404, 409, 422 or 503 `ai_disabled`), and nothing runs.
- **On the server.** The provider is called on the server's context, not the request's. Closing or reloading the page, or opening another one, changes nothing. Saving is M9.3's step: re-check under the lock, and save nothing on failure.
- **One per product.** A second POST while a run is running answers 409 and says what is running ("Updating MCD-002, started 13:36 by Maya Chen"). Reads, reviews and merges go on.
- **Outcome:**
  - `done`, with the draft and its revision.
  - `failed`, with what the HTTP error carried until now: the kind, its message, the failed checks and `Retry-After`.
  - `canceled`, with who canceled it and when.
  - `interrupted`: the server stopped.

  Every outcome other than `done` saves nothing and records a `generation_failed` event. A result discarded because the draft changed meanwhile is `failed` with `conflict` and the reason ("MCD-002 was approved while it was being updated"), instead of only a log line.
- **Approving during a run.** Approving a draft that a running Fix or Update revises is refused with 409 ("MCD-002 is being updated; approve its next revision"), because the next revision clears approvals anyway.

### Retries and time limits

| Kind | Within the run |
|---|---|
| `unavailable` (network error, 5xx, 408) | Up to three more tries, after 10 s, 30 s and 90 s |
| `rate_limited` | Wait `Retry-After` when it is at most 120 s (30 s without one), then try again. These tries count toward the same three |
| Every other kind | No retry: the run fails with that kind |

- A retry repeats the call that failed (model limits, token count or the answer) with the request the person agreed to send. Calls that succeeded aren't repeated. A run saves at most one draft or revision.
- While it waits, the run says so: "Gemini is unavailable. Trying again at 13:39 (try 2 of 4)." The server log records every failed try with the kind, HTTP status, status text, detail and duration.
- `CONTEXTA_AI_TIMEOUT` bounds one try. Its default rises from 120 s to 300 s; the maximum stays 30 min. A try that times out isn't retried.

### Cancel, shutdown and restart

- **Cancel** stops a running run. The person who started it, the PM and the EM may cancel. Nothing is saved, and the event names who canceled.
- **Shutdown** cancels running runs, records them as `interrupted`, and waits for that record within `CONTEXTA_SHUTDOWN_TIMEOUT`.
- **Restart.** `Service.Check` marks a run still stored as `running` (after a crash) as `interrupted`. Nothing starts again on its own: the panel says "The server stopped while generating. Nothing was saved." and offers Generate again.

### Files and API

**`products/<p>/ai-run.json`** holds the product's running or latest run, and the next run replaces it. Its fields, named like the other JSON files: `id` (`RUN-…`), `document` (`main_context` or `role_instructions`), `action` (`generate`, `fix` or `update`), `draft`, `role`, `revision`, `provider`, `model`, `by`, `startedAt`, `state`, `tries` (`[{at, kind, httpStatus}]`), `nextTryAt`, `endedAt`, `endedBy`, `result` (`{draft, revision}`) and `error` (`{code, message, checks, retryAfterSeconds}`). It is written atomically when the run starts, before each wait and when it ends. It never holds the prompt, the answer, a reviewer's notes or a provider's message; notes are stored on the draft's revision once it is saved, as today. The in-memory flag stays the lock, and the file is what people see and what survives a restart.

| Method and path | Does |
|---|---|
| `POST …/main-context/drafts`, `POST …/role-instructions/{role}/drafts`, `POST …/generated/{d}/update`, `POST …/generated/{d}/fixes` with at least one `fix` | `202` with the run, and `Location: …/ai-run` |
| `POST …/generated/{d}/fixes` with removals only | `200` with the next revision, as today |
| `GET …/ai-run` | `{"run": …}`: the running or latest run, `null` when there was none. Members only. A role's run names the role only to those shown its instructions (section 5) |
| `POST …/ai-run/cancel` | `{"id": "RUN-…"}` → the canceled run. 403 for others; 409 when that run isn't running |
| `GET …/main-context`, `GET …/role-instructions`, `GET …/generated/{d}` | Add `run` when it concerns them, so a page shows it without another request |

`extendDeadlines` is removed from these routes, since none of them waits for the provider any more.

### Web in M9.4

The minimal UI for using the main context with runs. M10 adds the rest.

- **Overview's main-context panel.** After **Send and generate**, the panel shows the run as stored on the server, for example "Generating with gemini (gemini-3.8-flash) · 1 min 12 s · started by Maya Chen". It also shows any wait between tries, and **Cancel** for those allowed. The page can be left or closed, and anyone who opens the Overview sees the same state. When the run ends:
  - `done` links to the draft ("MCD-003 is ready for review"), and opens it for the person who started it if they are still on the page.
  - `failed` shows the error as today, with Generate offered again (after `Retry-After`).
  - `canceled` and `interrupted` say so, and that nothing was saved.

  The panel asks `GET …/ai-run` every 3 s while a run is running and the tab is visible, and reloads itself when the run ends.
- **Draft page.** A running Fix or Update of this draft shows the same line, and Approve is disabled with the reason.
- **No notifications** by email, push or the browser. A finished draft appears where drafts already appear: "Waiting for your approval" in the Supervisor panel and My work, and Activity.

### Constitution

The principles don't change. A run is the request a person asked for, its retries repeat that request, and nothing starts again after a restart. PATCH v3.0.1 adds the clarification to Principle II: "A run may retry an unavailable or rate-limited provider; it never starts again on its own after a restart."

### Not in M9.4

- **A queue.** One run per product, as today: a second request is refused with 409 while one runs.
- **Server-sent events or WebSockets.** With one run per product, polling every 3 s is enough.
- **Fix, Update and role-instruction UI** (M10).

### Implementation choices

Where this section left a detail open, M9.4 decided as follows. Each can be revisited in review.

- **Run IDs** are `RUN-` and 16 random hex digits, like event IDs; a run is found by its product, so it needs no sequence.
- **Where runs are shown.** `GET …/ai-run` returns the latest run, `done` included, and the page following a run reads it there. The main context, a draft and the role-instructions list show a run only when it concerns them and isn't `done`, since the draft then shows what it saved: the main context its latest main-context run, a draft a fix or update of itself, the list the latest role run of a role the person is shown. A failed, canceled or interrupted run stays shown until the next run replaces it.
- **The run's view** adds `what` ("Updating MCD-002"), `try` (the current or last try), `maxTries`, `retries` (the tries retried, with their kind and HTTP status) and `canCancel`. For a role the person isn't shown, `what` says "Generating role instructions" and the role, draft and result are left out.
- **Cancel** answers once the run has stopped, with the ended run. Canceling a run already being canceled waits for the same end. An answer that arrives after Cancel isn't saved.
- **After shutdown starts**, a new run is refused with 409. Shutdown waits for the HTTP server, then for the runs to record `interrupted`; the event for an interrupted run is recorded by Contexta, and one for a canceled run by the person who canceled it. A result discarded because the draft changed meanwhile is now recorded as `generation_failed` too.
- **The 409 while a run runs** says what runs, for which product and who started it ("Generating the main context is running for Bill, started by Maya Chen; wait for it to finish or cancel it"). Removing entries without AI is still refused while any run is running for the product.
- **Logs.** Each failed try that is retried logs `ai generation try failed` with the kind, HTTP status, status text, detail and `retry_in`; a successful generation logs its `tries`. Never the key, prompt or answer.
- **Error codes** come from one place, `ai.Kind.Code`, for HTTP refusals and run outcomes alike. Refusals keep their HTTP statuses; the canceled request's 499 is gone, since no request waits for a provider.
- **Tests** don't wait: `app.WithAIRetryDelay(d)` replaces every wait with d (the run still records the scheduled time), and `app.Service.Await` waits for a run in the same process.
- **Web.** The panel shows the run as stored on the server (`AIRunStatus.tsx`) and counts down a failed run's `retryAfterSeconds` before offering Generate again. The draft page shows a fix or update of that draft. The role-instructions UI follows in M10.

## 14. M10 UI: implementation choices

Status: **implemented and tested 2026-10-22.** Section 8 is the spec. Each choice below can be revisited in review.

### Current state (baseline)

Before M10 (`407829a`, M9.4), the backend of sections 2 to 7 and 13 was complete and the web app followed it only as far as the main context needed: the Overview's Generate with its run, the draft page with Approve (no Reject), and "Waiting for your approval". Fix, Update, role instructions, the team picker for old custom roles, local-only, feature kinds after creation, the guide's `reads` and the reassign filter worked only through the API. The Supervisor panel was the Engineering Manager's alone, although M9.1 made the PM merge product context.

### Pages

| Page | Effect |
|---|---|
| Role instructions (`/p/:id/instructions`) | **New.** The roles you are shown, grouped by team ("No team" for old custom roles), each with its label (every label of section 4), the notice and Generate, Export, and Review and approve; the active main context and its freshness; the visibility note; the manifest |
| One role (`/p/:id/instructions/:role`, `?draft=`) | **New.** Label, notice and Generate, Export, the role's scope counts, and the draft reviewed like a main-context draft |
| Draft page | **Changed.** Select entries, Fix (note 1–500 characters) or Remove; Update for an outdated main-context draft; revisions with what they changed, the notes, the earlier text and the tokens. A role-instructions draft opens on its role's page |
| Overview, main-context panel | **Changed.** The data notice shows the request's size, the largest items and, for a draft based on the active version, what it keeps and rewrites. The role export moved to the Role instructions page |
| Supervisor panel | **Changed.** Open to the PM and the EM. Each merges their own group (Merge all counts only theirs) and sees the other group read-only; features show their kind and confirmations, and the button confirms or merges |
| Team & Roles | **Changed.** Local-only, adding a template role the product lacks, picking the team of a custom role saved without one |
| Feature branches, feature page | **Changed.** Kind and confirmations ("Product Manager ✓ · Engineering Manager: waiting"); a lead changes the kind |
| Context guide | **Changed.** "What the role reads" |
| Review page | **Changed.** The reassign picker lists the server's candidates; copy names the group's supervisor as merger |
| My work, Review Queue, contribution editor | Copy only: the group's supervisor merges |
| Explorer, Graph, Impact, Add context, Catalog | Unchanged. Activity gets one label (`role_team_set`) |

### Choices

- **After an approval or a removal** the page reloads the draft, so the header, the role's status and the draft's export follow at once.
- **Approval happens on the role's page.** The list offers "Review and approve" (a link to the draft), not an Approve button, so the supervisor approves the text they read, as with the main context.
- **Role drafts have one review place.** `/p/:id/generated/RID-…` (activity, history, "Waiting for your approval") opens `/p/:id/instructions/:role?draft=RID-…`, which reuses the draft page's body (`DraftReview`).
- **Exports.** Each role's export moved from the Overview to the Role instructions page, which lists only the roles the person is shown (the Overview's selector listed every role, and others answer 403 since M9.1). The Overview keeps the main context and the manifest.
- **Selection.** Each AI paragraph gets a checkbox labeled with its reference while the person may fix the draft and no fix or update of it runs. A selected entry defaults to Fix, or to Remove when AI can't be used (`aiReason`). Notes are kept per entry until sent; a removal's note is optional and not sent. Errors from the server (`entries[i].note`) are shown on the entry.
- **One button for a mixed selection** ("Fix 1 entry, remove 1"). With any fix the data notice comes first; removals alone are sent at once, since nothing leaves the machine.
- **Update** sits in the "Outdated" banner of an open main-context draft, with its own data notice.
- **Small backend additions the UI needed:**
  - `PUT /api/products/{p}/roles/{role}/team` picks the team of a custom role saved without one, once. Leads only; 409 for template roles and roles that already have a team; activity `role_team_set`.
  - `ProductDetail.missingTemplates`: template roles the product lacks, for Team & Roles.
  - `ContributionDetail.reviewerCandidates`: the members a review may be reassigned to (`domain.CheckReviewer`), for those who may reassign it.
  - `FeatureSummary.permissions`: the acting person's feature permissions, so the Supervisor panel shows each supervisor their own confirmation (`GET …/features` now reads the actor).
  - `ContributionSummary.merger` is also set while a contribution to main is pending review, so the review page names who will merge it.
  - After review (PR #6): `GET …/generated/{d}/notice` measures a fix or an update when the data notice opens, instead of on every read of a draft, which now carries only the provider and model, plus `running`; `ProductSummary.awaitingMergeProduct` lets each supervisor's badge count only their own group; a role's Generate notice comes only with Generate (not when AI is off or the product is local-only).
- **The Supervisor panel stays one page for both supervisors**, titled as before; the nav shows it to the PM and the EM.
- **Not in M10:** notifications, a per-role history page beyond the draft's History card, and the M11 reference trees.

