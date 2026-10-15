# Context lifecycle

## Contributions

A contribution either creates an item or revises an approved one.

```
draft ──submit──▶ pending_review ──approve──▶ awaiting_merge ──merge──▶ approved   (item enters main)
  ▲                    │ ├──reject──────────▶ rejected      │
  └──edit── changes_requested ◀─request changes─┘ ◀──send back─┘
draft | changes_requested | rejected ──archive──▶ archived
```

- Only the **contributor** edits or submits, and only while the contribution is a draft or has changes requested. Each save increments `revision`; a save with an outdated revision is rejected (409).
- Submitting runs full validation and **routes a reviewer** by category: product context → PM, technical context → supervisor, other context → the requested reviewer or the supervisor. Nobody reviews their own work; the other lead reviews instead.
- Only the **assigned reviewer** decides. Rejecting or requesting changes requires feedback. Leads or the current reviewer can reassign a pending review.
- **Approval does not change main.** An approved contribution is `awaiting_merge` ("Approved, awaiting merge") until the product's **supervisor** merges it. This applies to every contribution, including the supervisor's own technical context reviewed by the PM.
- **Merging** (supervisor only) writes the item to main: new items get version 1, revisions the next version. The item's approval record names the reviewer; the contribution records who merged it and when (`mergedAt`, `mergedBy`). The main context is regenerated, with the trigger `CTR-007 merged`.
- **Merge all** merges every contribution awaiting merge as one batch, with one main-context regeneration. If any of them conflicts with main, nothing is merged and every conflict is listed.
- **Send back** (supervisor only, feedback required) returns an approved contribution to `changes_requested`. The feedback appears in its review history as "Sent back". The contributor edits and resubmits, and it is reviewed again.
- **Merge conflicts**: a merge is refused (409) when a revision's base version is no longer current, or when one of its relationships points at an item that was archived since. The conflict is shown on the contribution and in the Supervisor panel; the supervisor sends it back so the contributor can update or rebase it. A revision that is already outdated cannot be approved either.
- **One revision at a time**: an item can have only one revision in progress, and a revision awaiting merge counts as in progress. Items with a revision in progress cannot be archived.
- Contributions approved before the merge step existed are stored as `approved` and keep meaning "in main"; no migration is needed.
- Drafts, pending, awaiting-merge, rejected and archived contributions are visible with their status, but **never** count as approved context or influence the main context.

## Adding context from files

**Add context** (`/p/:id/contribute/import`) turns uploaded or pasted files into drafts, one draft per file, in a platform section (Shared, Backend, Frontend, Android, iOS). Parsing is deterministic and happens on the server (`internal/content/importer.go`):

- `.md`, `.markdown` and `.txt` files, and pasted text, are read as Markdown. YAML frontmatter may set `title`, `summary`, `category`, `capability`, `platforms`, `facts`, `references`, `assumptions`, `open_questions` and `epistemic`. Keys Contexta controls (`id`, `version`, `owner`, `relations`, …) are ignored with a warning.
- Without a frontmatter title, a `# heading` on the first line becomes the title (and is removed from the body), else the file name. Without a summary, the first paragraph of prose is used, shortened to 280 characters.
- `.json`, `.yaml` and `.yml` files are kept verbatim in a fenced code block.
- Files that are empty, not UTF-8, of another type or over 50,000 characters are listed as unusable and never saved. At most 20 files per batch.
- Files without platforms take the section's; the owner is the contributor in their role for that platform.

The contributor reviews each draft (title, category, capability, platforms, summary, content), then saves them as drafts or saves and submits them. Either every draft is created or none is; problems are reported per draft (`drafts[2].summary`).

Approved items are archived directly by a product lead, with a reason. Archived items leave the main context; items that depend on them are flagged.

## Relationships

`depends_on`, `implements` and `validates` (QA scenarios only) point from the dependent item to what it builds on. Targets must be approved, non-archived items of the same product. Each relationship pins the target **version** it was checked against; the server sets pins and ignores client values.

When the target moves past the pin, the link is **stale**. The UI explains this, for example: "BR-002 changed from v2 to v3 after QA-002 was last checked against it". A stale link is *possibly* outdated, not invalid. The item's owner or a lead can mark it as still valid, which re-pins it without changing the item's version.

## Impact analysis

For an item or a proposed revision, Contexta follows explicit relationships backwards:

- **Directly connected**: items that declare a link to the changed item.
- **Possibly affected**: items reached only through other items. A person must decide.
- Also shown: owners and roles to involve, QA scenarios, open questions, stale links today, and links that will become stale once the change is merged.

No AI is involved and no connection is guessed.

## Main context generation

`MainContextGenerator` (in `internal/domain/maincontext.go`) is deterministic:

1. Collect **approved, active** items of the product.
2. Group them into sections by category: purpose, users and needs, scope, business rules and decisions, capabilities, UI/UX and user flows, engineering practices, backend, frontend and mobile, QA and acceptance. Whole-product items (no capability) are listed first in each section.
3. Each entry links to its item and shows its version, summary and facts.
4. Report **assumptions**, **open questions**, **conflicts** (approved items stating different values for the same fact key; both values are shown, none is chosen), **gaps** (empty sections, capabilities without context, missing or outdated QA coverage) and stale links.
5. Record the source item IDs, versions and content hashes, plus a fingerprint.

A new **revision** is stored only when the fingerprint changes. Merges, archiving, link re-verification and new capabilities regenerate immediately, with a recorded trigger and an activity event. Approvals do not, because approved contributions are not in main until they are merged. Edits made to files on disk are detected on the next read or at startup. Members can also request regeneration; nothing changes if the sources are the same.
