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
├── Contributions: drafts and proposed changes under review
└── Main context: generated from approved, active items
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
| Can | Edit the brief, manage team/roles/capabilities, archive items, reassign reviews | Same, except editing the brief |

Rules: both are required, they must be different people, and the PM always holds the Product Manager role. Leads cannot be removed from the team until someone else is designated.

## Context items

Each item has a stable ID (`BR-002`), a **category**, a capability, an owner (person + role), Markdown content, references, structured **facts** (`duplicate.window_minutes = 10`), relationships, assumptions and open questions.

| Category | Reviewed by | Main-context section |
|---|---|---|
| Product goal | PM | Product purpose |
| User need | PM | Users and needs |
| Scope and priorities | PM | Scope |
| Business rule, product decision | PM | Business rules and decisions |
| Acceptance criteria | PM | QA and acceptance criteria |
| UX design | Requested reviewer, else supervisor | UX and user flows |
| Client behavior | Supervisor | UX and user flows |
| Architecture, API contract, data model, integration, technical decision | Supervisor | Technical contracts |
| Technical constraint, operations | Supervisor | Quality constraints |
| QA scenario | Requested reviewer, else supervisor | QA and acceptance criteria |

Business rules, acceptance criteria, API contracts and integrations are expected to be covered by a QA scenario. A missing or outdated QA link is reported as a gap.

## Separate status axes

These are never merged into one status:

- **Approval status**: draft, pending review, changes requested, approved, rejected, archived.
- **Lifecycle** of an approved item: active, deprecated (kept for reference) or archived (removed from official context).
- **Certainty**: decided, assumption or unresolved. It must match the item's assumptions and open questions.
- **Validation**: derived from QA `validates` links. It is validated, outdated, not validated or not applicable.
- **Provenance**: human, or an agent acting on behalf of a person.
