# Proposal: upload, platforms, supervisor merge and feature branches

Status: **approved**. M1 (platforms and Add context) and M2 (merge gate and panels) are implemented and tested. M3 (feature branches) is implemented and tested, including the feature parts of the panels.

## Requests and decisions

| # | Request | Decision |
|---|---|---|
| 1 | A place to upload or paste context files | New **Add context** page. Each file or paste becomes **one draft**. |
| 2 | Separate panels for the supervisor and other roles, with a merge button | **Supervisor panel** (supervisor only) and **My work** (everyone). Only the supervisor can merge. |
| 3 | Separate Frontend, Backend, Android and iOS sections for uploads | Items get **platforms**. Uploads are organized in Shared, Backend, Frontend, Android and iOS sections. |
| 4 | Feature branches that the whole team can add context to | **Feature branches** inside Contexta. Contributions are reviewed in the branch, then the supervisor merges the branch into main. |
| | Should approvals on main still go live immediately? | **No. Everything waits for Merge**, on main as well as on branches. |

## 1. Platforms

- There is a fixed set of platforms: **Backend, Frontend (web), Android, iOS**. An item has zero or more of them. An item with none is **Shared**, meaning it applies to every platform, like a business rule. MOB-001, for example, would be `[ios, android]`.
- Stored in the item frontmatter as `platforms: [ios, android]` and omitted for shared items. Platforms count toward the content hash only when set, so existing items keep their hashes.
- The default comes from the upload section or from the contributor's role: iOS Developer → iOS, Backend Developer → Backend, and so on.
- Platform badges appear on items, contributions and main-context entries. The Context Explorer gets a platform filter.

## 2. Upload or paste: the Add context page

Route `/p/:productId/contribute/import`, which also accepts `?platform=` and `?feature=`. It is linked from My work, from feature pages and from empty states.

- **Sections:** Shared · Backend · Frontend · Android · iOS, shown as tabs with draft counts. Each section has a drop zone, a file picker and a paste box.
- **Files:** `.md`, `.markdown`, `.txt`, `.json`, `.yaml`, `.yml`. At most 20 per batch, and at most 50,000 characters per file, which is the existing body limit.
- **Parsing is deterministic, with no AI.** It is done on the server so that Markdown and YAML rules live in one place:
  - YAML frontmatter is used if present: `title`, `summary`, `category`, `capability`, `platforms`, `facts`, `references`, `assumptions`, `open_questions`, `epistemic`. The server sets ID, version, owner and provenance itself, so it ignores those keys and shows a warning.
  - **Title:** frontmatter, else a `# heading` on the first line (removed from the body), else the file name.
  - **Summary:** frontmatter, else the first paragraph, cut to 280 characters.
  - **`.json` and `.yaml` files** (OpenAPI specs, configs) become a fenced code block in the body.
- **Review step:** every draft shows an editable title, category, capability and summary, plus its warnings and a body preview. You can set a default category and capability for the whole batch.
- **Save:** choose **Save as drafts** or **Save and submit for review**.
  - If any draft is invalid, nothing is saved and the problems are listed under each draft.
  - The owner is you, in your role.
- **API:**
  - `POST /api/products/{p}/imports/preview` only parses the files.
  - `POST /api/products/{p}/imports` creates the drafts.
  - Import requests may be up to 4 MiB; every other endpoint keeps the 1 MiB limit.

## 3. Merge gate: everything waits for the supervisor

```
draft ──submit──▶ pending_review ──approve──▶ awaiting_merge ──merge──▶ approved (in main)
  ▲                  │ └──reject──▶ rejected        │
  └── changes_requested ◀── request changes / send back ┘
```

- **Reviewer approves:** the contribution becomes `awaiting_merge`, labeled "Approved, awaiting merge". Routing is unchanged: the PM still reviews product context and the supervisor reviews technical context. **Nothing changes in main.**
- **Supervisor merges:** the item is written to main as its next version and the main context is regenerated. The contribution becomes `approved`, labeled "Merged".
- **Supervisor sends back:** this needs feedback. The contribution returns to `changes_requested`.
- **Merge conflicts:** a merge is refused if the revision's base version is no longer current, or if one of its links points at an item that was archived. The supervisor then sends the contribution back so the contributor can rebase.
- **Merge all** merges every ready contribution on main as one batch. If any of them conflicts, nothing is merged and the conflicts are listed.
- **One revision at a time:** on main, an item can have only one revision in progress, and a revision that is `awaiting_merge` counts as in progress.
- **Existing data:** stored `approved` records keep their meaning, "in main", so no migration is needed. Approvals no longer regenerate the main context; merges do.

## 4. Panels

**Supervisor panel** (`/p/:id/supervisor`). Only the supervisor sees it in the sidebar, and the server rejects merges from anyone else.

- **Ready to merge (main):** approved contributions with their reviewer, platforms and conflict state. Actions: **Merge**, **Merge all**, **Send back**.
- **Feature branches:** each open branch with its approved changes, what blocks it and any conflicts with main. Actions: **Merge feature**, **Close**.
- **Waiting for your review** and **context health**: conflicts, stale links and gaps.

**My work** (`/p/:id/contribute`). It replaces the Contribute page for everyone.

- **Add context:** five platform cards, each with Upload and Paste, all leading to the Add context page. Plus **Write manually**, which opens the existing editor.
- **My contributions:** grouped as today, with a new group, "Approved, awaiting merge".
- **My feature branches** and **reviews assigned to me** (for the PM and requested reviewers).

The PM's workflow stays the same: they review product context in the Review Queue.

## 5. Feature branches

A feature branch, such as "Scheduled payments", is a separate line of product context inside Contexta, starting from main. **It is not a Git branch.** There is still no GitHub integration, and the UI says so.

- **Lifecycle:** any member can create one with a name and a description. Status goes from `open` to `merged` or `closed`.
- **Target:** every contribution targets main or a feature.
- **Shared view:** on a feature, approved contributions (`awaiting_merge`) immediately become part of the feature's context. The whole team sees **main plus the feature's approved changes**, which is how backend, frontend, Android and iOS stay in sync while the feature is being built.
- **Revising in a feature:** a revision starts from the item's latest version in the feature. Links may target items that exist only in the feature, for example an iOS behavior that depends on the feature's new API contract. Each item can have one draft or pending revision per feature.
- **Feature page** (`/p/:id/features/:featureId`):
  - Status, creator and, for the supervisor, the **Merge feature** button.
  - A section per platform (Shared, Backend, Frontend, Android, iOS) listing the feature's contributions, each with an **Add context** link.
  - **Changes vs main:** new and revised items and fact changes.
  - **Conflicts with main.**
  - **Feature context:** generated by the existing main-context generator from main plus the feature.
- **Merging a feature** (supervisor only):
  - **Blocked by open work:** merge is refused while the feature has drafts, pending reviews or requested changes, and these are listed.
  - **Blocked by conflicts:** a conflict means main changed an item after the feature started from it. To resolve it, revise the item in the feature and rebase it onto main's version.
  - **Result:** each changed item is written to main once, as its next version. All of the feature's contributions are marked merged and the main context is regenerated once.
- **Closing a feature:** the supervisor, or the creator while the feature has no contributions, can close it. Its open contributions are archived and nothing reaches main.
- **Storage:** `products/<id>/features/<feature-id>.yaml`. Contributions get an optional `feature` field. Feature content stays in contribution records until it is merged, so items are never copied.
- **Where it shows:** the Overview, Explorer and Impact pages keep showing main only. Feature work appears on the feature page.

## Data and compatibility

- **New fields are optional:** existing `.contexta/` data and seed data load unchanged.
- **Seed data:** seed items get platforms. You only see this after resetting `.contexta/`.
- **New activity events:** merged, sent back, feature created, feature merged and feature closed.

## Not included

- Git or GitHub branches and pull requests.
- Authentication.
- A main context per platform.
- Custom platforms per product.
- Splitting files by heading.
- AI parsing or summaries.
- Automatic rebasing of a whole feature.
- Feature-aware Impact and Explorer pages.

## Implementation milestones

Each milestone delivers code, updated and new Go and Vitest tests, and docs (README, product model, lifecycle, architecture). I'll run only static checks (`go vet ./...`, `npm run typecheck`, `npm run build`) and will run the tests only when you approve. I won't commit unless you ask.

1. **M1: Platforms and Add context.** Platform field, import preview and create API, Add context page with platform sections, Explorer platform filter.
2. **M2: Merge gate and panels.** The `awaiting_merge` status, merge, merge all and send back, the Supervisor panel and My work.
3. **M3: Feature branches.** Branch entity and storage, contributions on branches, the feature view of the context, the feature page, and feature merge and close with conflict checks.

M2 changes today's workflow: approvals will no longer go live without a merge. I'll update the existing lifecycle tests to cover this.
