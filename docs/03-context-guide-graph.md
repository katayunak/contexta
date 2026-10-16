# Proposal: context guide and context graph

Status: **approved**. M4 (context guide and relationship approval) is merged and its tests pass. M5 (context graph) is implemented on `feature/context-graph` (from `main`), and its tests pass.

Final decisions: in-app guide editing comes later; merging waits until every found relationship is decided; contributors can add weak suggestions as their own relationships. During M4, two details were settled: a revision only proposes the mentions it adds (its base was already approved), and seed products get their guide file at first start, like existing products, instead of a copy in `seed/`.

Two features, built in two milestones on `feature/context-guide-graph` (from `main`, which has M1–M3):

1. **Context guide** helps contributors know what to write and lets their own coding agents write it. Contexta finds relationships in context files, and the PM or EM approves them.
2. **Context graph** shows how sections and items build the main context.

Everything stays deterministic and explainable. There is no AI inside Contexta and no new heavy dependency.

## Your decisions

| # | Question | Decision |
|---|---|---|
| 1 | Where guide content lives | Every product has its **own guide file**. A new product starts with a copy of the **base guide**, never empty. |
| 2 | Relations declared in imported files | Contexta **finds relationships in context files**, and they **wait for the PM or EM to approve them**. The PM and EM can also add their own. |
| 3 | When suggestions refresh | Automatically, about half a second after edits. |
| 4 | Approved items in agent instructions | All of them. |
| 5 | Guide page in the sidebar | Yes, its own entry, plus links from My work and Add context. |
| 6 | Ghosts in the graph | Main only, for now. |

## 1. Context guide

### Data: a base guide and one guide file per product

The **base guide** is a YAML file embedded in the Go binary (`internal/guide/base.yaml`, via `go:embed`). It has one guide per category (all 43), one per standard role template (9), and a `general` role guide that custom roles fall back to.

Each product has its own copy at `.contexta/products/<id>/guide.yaml`:

- **Creating a product** writes the base guide into the new product. It is never empty.
- **Seed products** (Bill, Rewards) get their `guide.yaml` at first start, like existing products.
- **Existing products** without the file, such as your local *recharge*, get the base guide written once at startup. Existing files are never overwritten.
- The product's file is plain YAML. Leads can change it in Git, for example to add questions or a guide for a custom role such as Rewards' *Tech Lead*. Entries missing from the file fall back to the base guide, so categories added to Contexta later still have a guide.
- **Invalid files**: a file that fails validation is not used. The product falls back to the base guide, and the Guide page lists the problems.

```yaml
categories:
  - category: database
    purpose: How the feature's data is stored, changed and kept fast.
    when: Write one per schema area a feature owns, or when a migration has rules others must follow.
    questions:                       # 4–8
      - Which tables or collections does the feature own, and which does it only read?
      - How are migrations written, reviewed and rolled back?
      - Which indexes matter, and which queries rely on them?
    template: |                      # Markdown body with headings
      ## Tables
      ## Migrations
      ## Indexes and queries
      ## Rollback
    facts: [db.engine, db.migration_tool]
    relations:                       # usual pairings, and why
      - type: depends_on
        targets: [data_model]
        why: The schema stores the entities the data model defines.
roles:
  - role: backend-developer
    categories: [api_contract, architecture, data_model, database, integration, background_jobs]   # priority order
    start:
      - Write an API contract for each endpoint you own.
  - role: general                    # custom roles without their own entry
```

**Validation rules**, applied to the base guide in Go tests and to product files when they are read:

- every category has exactly one guide, with 4–8 questions and a template that has headings;
- fact keys follow the item fact-key rule;
- pairings name real categories and relation types, and `validates` comes only from QA scenarios; and
- role entries name roles that exist (base: every template, plus `general`).

I'll write the first version of the content for all 43 categories and 9 roles, for you to review. A Go test also reads `web/src/lib/labels.ts` and fails when its category IDs, labels or groups drift from `category.go`.

### Relationships: Contexta finds them, the PM or EM approves them

**Found relationships** are the relationships a context file states itself. Contexta extracts them deterministically when files are imported, and again each time a contribution is submitted, so drafts written in the editor get the same treatment. There are two sources:

1. **Declared in the frontmatter**:

   ```yaml
   relations:
     - { type: depends_on, target: API-002 }
   ```

2. **Item IDs mentioned** in the summary or body, such as "see API-002". The proposed type comes from the guide's pairing for the two categories, otherwise `depends_on`.

Only approved, non-archived items of the product count as targets (or the feature's view, in a feature branch). A declared relation with an unknown or archived target, an invalid type, or `validates` from a category other than QA scenario becomes a **warning** and is dropped. Mentions that are not items, such as ticket numbers like `INC-2291`, are ignored.

Found relationships are stored on the contribution as **proposals**, with their type, reasons and status (`proposed`, `accepted` or `rejected`). Until accepted they are not relationships: they don't appear on the item, in links, stale counts or impact.

**The PM or EM decides.** Either product lead can decide once the contribution is submitted (pending review or awaiting merge), because the content is then locked:

- **Accept** offers the types allowed for the item's category, with the proposed type first. **Accept all** accepts every proposal with its proposed type.
- Accepting adds the relationship to the contribution's item, and the server pins the target's current version, as it does today.
- **Reject** is final for that contribution, so a resubmit doesn't propose it again.
- **Adding their own relationships:** at the same stage, a lead can add a relationship to the contribution, either from the **More suggestions** list with one click or by choosing any approved item.
- Every decision records who made it and when, with an activity event.
- **Merging waits for decisions.** Merge, merge all and feature merge are refused while a proposal is undecided. The refusal lists them the same way conflicts are listed, for example "CTR-014: 2 relationships wait for a decision".

**More suggestions** are weaker hints. They are computed live and never stored, and they never block anything:

- approved items that share a fact key with the draft; and
- the guide's category pairings within the same capability.

Each suggestion says why it was made. Existing links, the item itself and archived items are never suggested. Suggestions are capped at 10 and ordered by number of reasons, then source, then ID.

**What contributors see:**

- **Add context:** each draft lists "Relationships found in this file", with their reasons and dropped-relation warnings, and the note "The PM or EM approves these after you submit".
- **Editor:** the same list, refreshed about half a second after edits, plus More suggestions. Contributors can add a suggestion as one of their own relationships with one click, which is reviewed with the content as today. Found relationships are left to the PM or EM.

### API

| Method and path | Returns |
|---|---|
| `GET /api/products/{p}/guide` | The product's category and role guides, whether they come from the product file or the base guide, and any problems with the file |
| `GET /api/products/{p}/guide/roles/{role}` | The role's guide for this product: categories in priority order with their guides, "start here", and the generated agent instructions (Markdown). Custom roles without their own entry use `general`. |
| `POST /api/products/{p}/relation-suggestions` | For draft content (`item`, optional `itemId` and `feature`): `found` (with reasons) and `suggestions` (with reasons and types) |
| `POST /api/products/{p}/contributions/{c}/relations/decide` | Lead only: accept (with a type) or reject one proposal, or accept all |
| `POST /api/products/{p}/contributions/{c}/relations` | Lead only: add their own relationship to a submitted contribution |
| `POST /api/products/{p}/imports/preview` | Unchanged, plus `foundRelations` per draft and warnings for dropped ones |

Contribution views gain `relationProposals`. The ready-to-merge and feature views list undecided proposals as merge blockers.

### Agent instructions

The agent instructions are a Markdown document built only from data. Contexta makes no AI call. The document contains:

- who it is for (product, role, person);
- the file format: every frontmatter key the importer accepts (`title`, `summary`, `category`, `capability`, `platforms`, `facts`, `references`, `assumptions`, `open_questions`, `epistemic`, `relations`) and a complete example file;
- the product's capabilities;
- the role's categories in priority order, each with its purpose, questions, template headings and suggested facts;
- all of the product's approved items (ID, title, category, platforms), so the agent declares relations to them instead of duplicating them; and
- rules: one small, specific file per item; stable fact keys; open questions instead of guesses; no invented values; references to code paths. Declared relations are proposals that the PM or EM approves.

### UI

- **Guide panel.** A collapsible panel in the contribution editor and in each Add context draft card. It shows the selected category's purpose, questions and suggested facts (click one to add the key). It has an **Insert template** button when the body is empty.
- **Relationships found and suggestions.** Shown in the editor and in each Add context draft, as described above.
- **Review page.** A **Relationships to approve** section, with Accept, Reject, Accept all, More suggestions and Add relationship. Everyone sees it, but only the PM and EM can act.
- **Where leads find them.** The Review Queue gets a **Relationships** view listing submitted contributions with undecided proposals. In the Supervisor panel, the ready-to-merge rows show "N relationships to decide".
- **Guide page** (`/p/:id/guide`). It gets its own sidebar entry, **Context guide**, and is linked from My work and Add context. It has a role picker (your roles first), "Start here", your categories with their questions and templates, and **Agent instructions** with a preview plus **Copy** and **Download (.md)**.

## 2. Context graph

This part is unchanged from the first proposal. Ghosts come from main only.

Settled while building M5:

- **Capabilities section.** No item belongs to it (items sit in their category's section), so its node shows the number of capabilities, and selecting it lists each capability with its items or "No approved context".
- **Selecting a section** also opens a small panel listing its items (and its ghosts), next to highlighting them.
- **Ghost links.** With drafts on, the relationships a proposed item declares to approved items are drawn as faded links.
- **Wheel.** Scrolling pans and Ctrl/⌘ + scroll (or a trackpad pinch) zooms, so the page never zooms by accident.
- **No overlaps.** Spacing along an arc depends on direction (boxes are wider than tall), and the section ring and first arc are the smallest radii an exact box test accepts; see `radialLayout.ts`.
- **Filters** hide items and relayout; section nodes then show "3 of 8". Turning relationships off never moves a node.

### API

`GET /api/products/{p}/context-graph?drafts=true` returns:

```
center    revision, generatedAt, item count, health (level, headline, reasons), counts of conflicts, stale links, gaps
sections  all 10 main-context sections in order: id, title, missing, itemIds
items     approved, active items (the main context's sources) with their section, as ItemSummary;
          with drafts=true, also proposed new items on main (draft, pending, changes requested, awaiting merge) marked ghost
links     relationships among the returned items, with stale state
```

Ghosts never count toward sections or the center. Deprecated, archived and feature-branch items are left out, as they are from the main context.

`GET /api/products/{p}/items/{id}/file` returns the item's file exactly as stored (`text/markdown`): frontmatter plus body, read from disk, not re-rendered. Proposed items have no file yet, so it returns 404 and the inspector says so.

The existing `GET /api/products/{p}/graph`, used by the Explorer map, stays unchanged.

### Layout: deterministic radial layout, pure TypeScript

- The **main context** is the center node, showing its revision, item count and health.
- **Ten section nodes** sit on a ring in main-context order, starting at the top and going clockwise. Each section gets an angular slice proportional to its item count, with a minimum, so crowded sections like Backend get more room. Missing sections are dashed. Spokes join each section to the center.
- **Items** fan out around their section's slice on concentric arcs. They are ordered by capability, then ID. The number per arc follows from its radius, so nodes never overlap. Each item shows its category icon, ID, title and platform badges.
- **Relationships** are curved edges styled by type, as in the Explorer map legend. Stale links are highlighted. Hovering or focusing an item highlights its neighbors (reusing `neighbourhood`), and a toggle hides relationships.
- The layout is a pure function (`radialLayout.ts`). Unit tests cover determinism and no overlaps at 150 items.

**Rendering** follows the Explorer map: HTML buttons for nodes over an SVG edge layer, inside one wrapper.

- **Pan and zoom.** Drag, wheel, and **+ / − / Fit** buttons, implemented as a CSS transform with no library.
- **Keyboard.** Tab moves through the center, the sections in order, then the items. Enter opens the focused node, and arrow keys pan when the canvas has focus.
- **Screen readers and small screens.** A **List** view, a nested list of main context → sections → items with links, is always available to screen readers. Below 760 px it is the default, with a "Show graph" toggle.

**Clicking:**

- An **item** opens an inspector with its rendered Markdown, a **Raw file** toggle, its facts, its relationships and a link to the item page.
- A **section** highlights its items and dims the rest.
- The **center** opens a main-context summary: revision, trigger, health reasons, counts, and a link to the Overview.

**Filters:** platform, capability, relationships on or off, and drafts and pending items as faded ghosts (off by default).

**Links to the page** go on the Overview's main-context panel ("View as graph") and in the Explorer, next to List and Map.

## Data and compatibility

- **Product guide file:** `guide.yaml` is new and optional. Products without one get the base guide written once at startup.
- **Contribution field:** `relationProposals` is new and optional. Existing contributions load unchanged and have no proposals until they are submitted again.
- **Activity events:** `relationship_accepted`, `relationship_rejected` and `relationship_added`.
- **Merge rules:** the existing rules are unchanged, apart from the new "decide relationships first" blocker.

## Milestones

Each milestone delivers Go and Vitest tests and updated docs (README, product model, lifecycle, architecture, testing). I'll run `go vet`, `npm run typecheck` and `npm run build`. I'll run the test suites (`go test ./...`, `npm test`) only after you approve, as before. Nothing is committed or pushed without asking.

1. **M4: Context guide and relationship approval.**
   - The base guide, product guide files (created with the product, seeded, backfilled), validation and API, plus the labels sync test.
   - Importer `relations`, extraction of found relationships, proposals on contributions, lead decisions and the merge blocker, and More suggestions.
   - Agent instructions.
   - The Guide panel, the relationships UI in the editor, Add context and the review page, the Review Queue view, and the Guide page with its sidebar entry.
2. **M5: Context graph.** The graph and raw-file endpoints, the radial layout, the graph page, the inspector, filters, keyboard and list fallback, and the entry links.

## Still open

1. **Editing the guide in Contexta.** In M4, a product's guide is edited in its file. Do you also want an in-app editor for leads (for example, adding questions to a category)? I suggest a later milestone.
2. **Merge and undecided relationships.** I propose that merging waits until every found relationship is accepted or rejected. The alternative is that merging drops undecided ones, which is less safe but never blocks the supervisor.
3. **Contributors and suggestions.** I propose that contributors can still add weak suggestions (shared fact keys, pairings) as their own relationships with one click, as your brief asked. Found relationships stay with the PM or EM. Or should every relationship a contributor adds also wait for the PM or EM?
