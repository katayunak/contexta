# Product model

Contexta is product-centered. A **product** is the root entity; everything else belongs to exactly one product.

```
Product (Bill)
├── Brief: problem, target users, goals, scope, non-goals   (owned by the Product Manager)
├── Leadership: Product Manager, supervisor (+ title, e.g. Engineering Manager)
├── Roles: standard templates + custom roles
├── Team: people → one or more roles in this product
├── Capabilities: Payments, Duplicate prevention, …
├── Context items: official (approved) items, each in one capability
├── Contributions: drafts and proposed changes under review or awaiting merge, on main or in a feature branch
├── Feature branches: separate lines of context for features in progress (not Git branches)
├── Context guide: what to write per category and role (guide.yaml, a copy of the base guide)
└── Main context: generated from approved (merged), active items
```

## People and roles

- **People** live in one global directory (`people.yaml`). The same person can belong to several products with different roles. In the seed, Daniel is a Backend Developer in Bill and the Tech Lead (supervisor) in Rewards.
- **Roles** are defined per product. New products start with templates (Product Manager, Engineering Manager, Backend/Frontend/iOS/Android Developer, QA Engineer, Product Designer, DevOps Engineer). Leads can add custom roles, such as Rewards' *Tech Lead*.
- Roles describe responsibilities. They **do not limit what someone can contribute**: any member can contribute any category.

## Leadership

| | Product Manager | Supervisor |
|---|---|---|
| Owns | Product direction and the brief | Context governance |
| Reviews | Product and business context | Technical and architectural context, and other context by default |
| Merges | Nothing | Every approved contribution into main, or sends it back; feature branches as a whole, or closes them (Supervisor panel) |
| Can | Edit the brief, manage team/roles/capabilities, archive items, reassign reviews | Same, except editing the brief, plus merging |

Rules: both are required, they must be different people, and the PM always holds the Product Manager role. Leads cannot be removed from the team until someone else is designated.

## Context items

Each item has a stable ID (`BR-002`), a **category**, an optional **capability**, optional **platforms**, an owner (person + role), Markdown content, references, structured **facts** (`duplicate.window_minutes = 10`), relationships, assumptions and open questions.

### Capabilities

A capability is a functional area of the product, such as Payments or Biller management in Bill. Leads define them when creating the product or later in Team & Roles. An item about one area belongs to its capability; the main context reports capabilities that have no approved context. Capability is **optional**: an item without one applies to the **whole product**, which fits code structure, conventions, CI or the overall architecture.

### Platforms

An item can be specific to one or more of **Backend, Frontend (web), Android and iOS**, for example MOB-001 is `[android, ios]`. An item with no platforms is **shared**: it applies to every platform, like a business rule or a QA scenario. The set is fixed; platforms are stored in the frontmatter (`platforms: [android, ios]`, omitted when shared) and count toward the content hash only when set. The explorer filters by platform, and platform badges appear on items, contributions and main-context entries.

### Categories

Categories are grouped by the part of the product they describe. The group decides the main-context section and, by default, the reviewer.

| Group | Categories | Reviewed by | Main-context section |
|---|---|---|---|
| **Product** | Product goal, user need, scope and priorities, business rule, product decision, acceptance criteria, UI/UX design | PM | Purpose, users, scope, business rules and decisions, UI/UX and user flows (acceptance criteria: QA and acceptance) |
| **Engineering practices** | Code structure; coding conventions and naming; code style and formatting; testing strategy; development workflow; build, CI and release; dependencies and tooling; security and privacy; technical decision; technical constraint | Supervisor | Engineering practices |
| **Backend** | Architecture; API contract; data model; database and migrations; caching; messaging and events; background jobs and scheduling; third-party integration; authentication and authorization; performance and scaling; operations and observability | Supervisor | Backend |
| **Frontend and mobile** | App architecture; screen and flow behavior; UI components and design system; state management; navigation and deep links; networking and API client; local storage and offline; push notifications and background work; accessibility; localization; app release and distribution | Supervisor | Frontend and mobile |
| **QA** | QA scenario, test plan, test data and environments, known issue | Requested reviewer, else supervisor | QA and acceptance |

Frontend and mobile covers the web app and the iOS and Android apps with one set of categories, because they need the same kinds of knowledge. The item's **platforms** say which app it is about. The category list lives in `internal/domain/category.go` and is mirrored in `web/src/lib/labels.ts`.

Business rules, acceptance criteria, API contracts and integrations are expected to be covered by a QA scenario. A missing or outdated QA link is reported as a gap.

## Context guide

The guide tells contributors which context is worth writing and what a good item answers. It is plain data, with no AI.

- **Category guides**, one per category: what it is for and when to write one, 4–8 questions a good item answers, a Markdown body template with headings, suggested fact keys, and the categories it usually relates to (for example, Networking and API client *depends on* API contract; a QA scenario *validates* business rules, acceptance criteria, API contracts and integrations).
- **Role guides**, one per role template: the categories the role usually owns, in priority order, and a short "start here" list. Custom roles without their own entry use the `general` guide.
- **Where it lives.** The base guide is built into Contexta (`internal/guide/base.yaml`). Every product has its own copy, `products/<id>/guide.yaml`, written when the product is created; products that predate the guide get it at the next startup, and existing files are never overwritten. A lead can edit the copy in Git, for example to add questions or a guide for a custom role. Entries the file leaves out come from the base guide. A file that fails validation is not used: the base guide applies and the Guide page lists the problems.
- **Agent instructions.** For each role, Contexta builds a Markdown prompt from the product's data: the import format (every frontmatter key, with an example file), the capabilities, the role's categories with their questions and templates, and every approved item to link to instead of duplicating. Contributors copy or download it into their own coding agent, which writes context files they then upload on Add context.

The guide appears as a collapsible **Guide panel** in the editor and on each Add context draft (with **Insert template** while the body is empty), and on the **Context guide** page (`/p/:id/guide`).

## Separate status axes

These are never merged into one status:

- **Approval status**: draft, pending review, changes requested, approved and awaiting merge, merged (stored as `approved`), rejected, archived. Items in main show as approved.
- **Lifecycle** of an approved item: active, deprecated (kept for reference) or archived (removed from official context).
- **Certainty**: decided, assumption or unresolved. It must match the item's assumptions and open questions.
- **Validation**: derived from QA `validates` links. It is validated, outdated, not validated or not applicable.
- **Provenance**: human, or an agent acting on behalf of a person.
