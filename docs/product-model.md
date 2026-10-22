# Product model

Contexta is product-centered. A **product** is the root entity; everything else belongs to exactly one product.

```
Product (Bill)
├── Brief: problem, target users, goals, scope, non-goals   (owned by the Product Manager)
├── Leadership: Product Manager (supervises the product team) and supervisor, the Engineering Manager (supervises the tech team)
├── Roles: standard templates + custom roles, each in the product team or the tech team
├── Team: people → one or more roles in this product
├── Capabilities: Payments, Duplicate prevention, …
├── Context items: official (approved) items, each in one capability
├── Contributions: drafts and proposed changes under review or awaiting merge, on main or in a feature branch
├── Feature branches: separate lines of context for features in progress (not Git branches)
├── Context guide: what to write per category and role (guide.yaml, a copy of the base guide)
└── Main context: generated from approved (merged), active items
```

## People and roles

- **People** live in one global directory (`people.yaml`). The same person can belong to several products with different roles. In the seed, Kenji Watanabe is an iOS Developer in Bill and the QA Engineer in Contexta.
- **Roles** are defined per product. New products start with templates (Product Manager, Associate Product Manager, Engineering Manager, Backend/Frontend/iOS/Android Developer, QA Engineer, Product Designer, DevOps Engineer). A product created before a template existed can add it on Team & Roles (`POST …/roles` with `template`). Leads can add custom roles, such as a *Tech Lead*.
- **Teams.** Every template role has a fixed team. The **product team** is the Product Manager, the Associate Product Manager and the Product Designer; the **tech team** is the Engineering Manager, the Backend, Frontend, iOS and Android Developers, the QA Engineer and the DevOps Engineer. A custom role belongs to the team a lead picks when creating it (`team: product | tech` in `product.yaml`). A custom role saved before teams existed has **no team** until a lead picks one; Contexta never guesses it.
- Roles describe responsibilities. They **do not limit what someone can contribute**: any member can contribute any category.

## Leadership

| | Product Manager | Supervisor (the Engineering Manager) |
|---|---|---|
| Owns | Product direction and the brief | Context governance for everything but product context |
| Supervises | The product team and the **product group** of context | The tech team and every other group |
| Reviews | Product-group context, their own included ("approved by its author, the Product Manager"); the supervisor's own technical context | Engineering, backend, frontend and mobile context; QA context by default |
| Merges and sends back | Approved product-group contributions; product features (with the supervisor's confirmation when they changed other context) | Every other approved contribution; technical features |
| Never | | Approves, merges or sends back product-group context, or is assigned to review it |
| Can | Edit the brief, manage team/roles/capabilities, archive items, reassign reviews | Same, except editing the brief |

Rules: both are required, they must be different people, the PM always holds the Product Manager role and the supervisor the Engineering Manager role. Leads cannot be removed from the team, or lose that role, until someone else is designated. The supervisor's title (`supervisor_title`) is for display.

**Role instructions** (AI-written, see docs/04 and docs/05) are shown to the role's members and to its team's supervisor: the PM for the product team's roles, the Engineering Manager for the tech team's. A custom role without a team is shown to its members only. Without sign-in this decides what each person is shown; it is not access control.

## Context items

Each item has a stable ID (`BR-002`), a **category**, an optional **capability**, optional **platforms**, an owner (person + role), Markdown content, references, structured **facts** (`duplicate.window_minutes = 10`), relationships, assumptions and open questions.

### Capabilities

A capability is a functional area of the product, such as Payments or Biller management in Bill. Leads define them when creating the product or later in Team & Roles. An item about one area belongs to its capability; the main context reports capabilities that have no approved context. Capability is **optional**: an item without one applies to the **whole product**, which fits code structure, conventions, CI or the overall architecture.

### Platforms

An item can be specific to one or more of **Backend, Frontend (web), Android and iOS**, for example MOB-001 is `[android, ios]`. An item with no platforms is **shared**: it applies to every platform, like a business rule or a QA scenario. The set is fixed; platforms are stored in the frontmatter (`platforms: [android, ios]`, omitted when shared) and count toward the content hash only when set. The explorer filters by platform, and platform badges appear on items, contributions and main-context entries.

### Categories

Categories are grouped by the part of the product they describe. The group decides the main-context section, the reviewer by default, and who merges.

| Group | Categories | Reviewed by | Merged by | Main-context section |
|---|---|---|---|---|
| **Product** | Product goal, user need, scope and priorities, business rule, product decision, acceptance criteria, UI/UX design | PM, their own included | PM | Purpose, users, scope, business rules and decisions, UI/UX and user flows (acceptance criteria: QA and acceptance) |
| **Engineering practices** | Code structure; coding conventions and naming; code style and formatting; testing strategy; development workflow; build, CI and release; dependencies and tooling; security and privacy; technical decision; technical constraint | Supervisor | Supervisor | Engineering practices |
| **Backend** | Architecture; API contract; data model; database and migrations; caching; messaging and events; background jobs and scheduling; third-party integration; authentication and authorization; performance and scaling; operations and observability | Supervisor | Supervisor | Backend |
| **Frontend and mobile** | App architecture; screen and flow behavior; UI components and design system; state management; navigation and deep links; networking and API client; local storage and offline; push notifications and background work; accessibility; localization; app release and distribution | Supervisor | Supervisor | Frontend and mobile |
| **QA** | QA scenario, test plan, test data and environments, known issue | Requested reviewer, else supervisor | Supervisor | QA and acceptance |

Frontend and mobile covers the web app and the iOS and Android apps with one set of categories, because they need the same kinds of knowledge. The item's **platforms** say which app it is about. The category list lives in `internal/domain/category.go` and is mirrored in `web/src/lib/labels.ts`.

Business rules, acceptance criteria, API contracts and integrations are expected to be covered by a QA scenario. A missing or outdated QA link is reported as a gap.

## Context guide

The guide tells contributors which context is worth writing and what a good item answers. It is plain data, with no AI.

- **Category guides**, one per category: what it is for and when to write one, 4–8 questions a good item answers, a Markdown body template with headings, suggested fact keys, and the categories it usually relates to (for example, Networking and API client *depends on* API contract; a QA scenario *validates* business rules, acceptance criteria, API contracts and integrations).
- **Role guides**, one per role template (the Associate Product Manager included): the categories the role usually owns, in priority order, and a short "start here" list. Custom roles without their own entry use the `general` guide.
- **Where it lives.** The base guide is built into Contexta (`internal/guide/base.yaml`). Every product has its own copy, `products/<id>/guide.yaml`, written when the product is created; products that predate the guide get it at the next startup, and existing files are never overwritten. A lead can edit the copy in Git, for example to add questions or a guide for a custom role. Entries the file leaves out come from the base guide. A file that fails validation is not used: the base guide applies and the Guide page lists the problems.
- **Agent instructions.** For each role, Contexta builds a Markdown prompt from the product's data: the import format (every frontmatter key, with an example file), the capabilities, the role's categories with their questions and templates, and the approved items to link to instead of duplicating: the role's own items and what it reads with their summaries, every other item on one line.
- **What a role reads.** Each role guide lists, besides the categories the role writes, the categories of other roles' context it needs (`reads`), for example business rules and acceptance criteria for a backend developer. A product's `guide.yaml` can change them; a role guide that leaves `reads` out gets the base guide's. Contributors copy or download it into their own coding agent, which writes context files they then upload on Add context.

The guide appears as a collapsible **Guide panel** in the editor and on each Add context draft (with **Insert template** while the body is empty), and on the **Context guide** page (`/p/:id/guide`).

## Separate status axes

These are never merged into one status:

- **Approval status**: draft, pending review, changes requested, approved and awaiting merge, merged (stored as `approved`), rejected, archived. Items in main show as approved.
- **Lifecycle** of an approved item: active, deprecated (kept for reference) or archived (removed from official context).
- **Certainty**: decided, assumption or unresolved. It must match the item's assumptions and open questions.
- **Validation**: derived from QA `validates` links. It is validated, outdated, not validated or not applicable.
- **Provenance**: human, or an agent acting on behalf of a person.
