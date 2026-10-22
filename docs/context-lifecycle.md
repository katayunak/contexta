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
- Submitting runs full validation and **routes a reviewer** by category: product-group context → the PM, **the PM's own included** (the review history shows it as "approved by its author, the Product Manager"); technical context → the supervisor (the Engineering Manager); other context → the requested reviewer or the supervisor. Apart from the PM's own product context, nobody reviews their own work: the other lead reviews instead, so the PM still reviews the supervisor's own technical context.
- Only the **assigned reviewer** decides. Rejecting or requesting changes requires feedback. Leads or the current reviewer can reassign a pending review. **Product-group context** is reviewed only by the PM or another product-team member, never by the Engineering Manager: it can't be assigned to them, only the PM or its current reviewer reassigns it, and an EM who was assigned it by an older routing can only hand it to the PM.
- **A revision that changes the category** is routed by its new category, except that moving product-group context into another group stays product context: the PM reviews and merges it, and a technical feature refuses it. The revision records the category it started from (`baseCategory`). A product feature needs the PM's confirmation when it changed an item that is product context on main, even if a later change in the feature kept it technical.
- **Approval does not change main.** An approved contribution is `awaiting_merge` ("Approved, awaiting merge") until its **group's supervisor** merges it: the PM for product-group context, the Engineering Manager for every other group (`merger` on the contribution). This applies to every contribution, including the supervisor's own technical context reviewed by the PM.
- **Merging** (the group's supervisor only) writes the item to main: new items get version 1, revisions the next version. The item's approval record names the reviewer; the contribution records who merged it and when (`mergedAt`, `mergedBy`). The main context is regenerated, with the trigger `CTR-007 merged`.
- **Merge all** merges every contribution awaiting merge that the acting supervisor may merge, as one batch, with one main-context regeneration. The other supervisor's contributions are listed (`leftAlone`) and not touched. If any of the batch conflicts with main, nothing is merged and every conflict is listed.
- **Send back** (the group's supervisor only, feedback required) returns an approved contribution to `changes_requested`. The feedback appears in its review history as "Sent back". The contributor edits and resubmits, and it is reviewed again.
- **Merge conflicts**: a merge is refused (409) when a revision's base version is no longer current, or when one of its relationships points at an item that was archived since. The conflict is shown on the contribution and in the Supervisor panel; the group's supervisor sends it back so the contributor can update or rebase it. A revision that is already outdated cannot be approved either.
- **Relationships to decide**: a merge is also refused (409) while relationships Contexta found in the contribution wait for the Product Manager or the supervisor (see [Relationships Contexta finds](#relationships-contexta-finds)).
- **One revision at a time**: an item can have only one revision in progress, and a revision awaiting merge counts as in progress. Items with a revision in progress cannot be archived.
- Contributions approved before the merge step existed are stored as `approved` and keep meaning "in main"; no migration is needed.
- Drafts, pending, awaiting-merge, rejected and archived contributions are visible with their status, but **never** count as approved context or influence the main context.

## Feature branches

A feature branch, such as "Scheduled payments", is a separate line of product context inside Contexta, started from main while a feature is built. It is **not a Git branch**.

```
open ──merge (the last confirmation needed)──▶ merged     every changed item enters main once, as its next version
  └───close (PM for a product feature, EM for a technical one, or the creator while empty)──▶ closed     open work is archived; nothing reaches main
```

- **Any member** starts one with a name, an optional description and a **kind**, which Contexta never guesses:
  - a **product feature** may change any group of context;
  - a **technical feature** never changes product-group context: such contributions are refused when created, edited, imported or submitted ("a technical feature can't change product context").
  A product lead can turn a technical feature into a product feature at any time (`PUT …/features/{f}/kind`), and back only while it holds no open product-group contributions. Feature files written before kinds existed are product features.
- Contributions target main or one open feature (`feature` on the contribution; set on creation, from the editor or Add context with `?feature=`).
- **Shared view:** a feature's approved contributions (`awaiting_merge`) are part of the feature's context at once. The feature's context is main plus, for every item the feature changed, its latest approved change, generated by the same main-context generator. Backend, frontend and mobile see each other's approved work while the feature is built.
- **Revising in a feature** starts from the item's latest version in the feature: main's, or the feature's last approved change (`baseContributionId`). Links may target items that exist only in the feature. Each item can have one draft or pending revision per feature; main and features are revised independently.
- **Approval** in a feature runs the same checks and routing as on main. Feature contributions are never merged one by one, and they are not sent back: the feature is merged as a whole.
- **Merge confirmations.** `POST …/features/{f}/merge` records the acting supervisor's confirmation. A technical feature needs the Engineering Manager's. A product feature needs the PM's when its approved changes include product-group context and the Engineering Manager's when they include anything else; with only one group changed, one confirmation is enough, and a product feature that changed only technical context needs only the EM's, as before kinds existed. The **last confirmation merges the feature** (200); an earlier one answers 202 with the confirmations still missing ("PM: waiting · EM ✓") and is recorded as `feature_merge_confirmed`. A confirmation counts only while its person holds the position, and every confirmation is **cleared when the feature gets a new approved change**.
- **Merge** is refused, with the reasons listed, while the feature has drafts, pending reviews or requested changes, while it has no approved changes, or while it **conflicts with main**: main changed an item after the feature started from it, or an item the feature links to was archived. A confirmation is refused for the same reasons. To resolve a conflict, revise the item in the feature and rebase it onto main's version. Merging writes each changed item once, marks all the feature's approved contributions merged by the supervisor whose confirmation merged it, records one `contribution_merged` event per item and a `feature_merged` event, and regenerates the main context once.
- **Close** archives the feature's contributions that are still in progress, including approved ones. The PM closes a product feature and the Engineering Manager a technical one; its creator can close any feature while nobody has contributed to it.
- Items with work in progress in an open feature cannot be archived in main. The Overview, Explorer and Impact pages show main only; feature work appears on the feature page.

## Adding context from files

**Add context** (`/p/:id/contribute/import`) turns uploaded or pasted files into drafts, one draft per file, in a platform section (Shared, Backend, Frontend, Android, iOS). Parsing is deterministic and happens on the server (`internal/content/importer.go`):

- `.md`, `.markdown` and `.txt` files, and pasted text, are read as Markdown. YAML frontmatter may set `title`, `summary`, `category`, `capability`, `platforms`, `facts`, `references`, `assumptions`, `open_questions`, `epistemic` and `relations` (`- { type: depends_on, target: API-002 }`). Declared relations become proposals for the product leads (see below). Keys Contexta controls (`id`, `version`, `owner`, …) are ignored with a warning.
- Without a frontmatter title, a `# heading` on the first line becomes the title (and is removed from the body), else the file name. Without a summary, the first paragraph of prose is used, shortened to 280 characters.
- `.json`, `.yaml` and `.yml` files are kept verbatim in a fenced code block.
- Files that are empty, not UTF-8, of another type or over 50,000 characters are listed as unusable and never saved. At most 20 files per batch.
- Files without platforms take the section's; the owner is the contributor in their role for that platform.

The contributor reviews each draft (title, category, capability, platforms, summary, content), then saves them as drafts or saves and submits them. Either every draft is created or none is; problems are reported per draft (`drafts[2].summary`).

Approved items are archived directly by a product lead, with a reason. Archived items leave the main context; items that depend on them are flagged.

## Relationships

`depends_on`, `implements` and `validates` (QA scenarios only) point from the dependent item to what it builds on. Targets must be approved, non-archived items of the same product. Each relationship pins the target **version** it was checked against; the server sets pins and ignores client values.

### Relationships Contexta finds

Contributors don't have to declare every relationship by hand. Contexta finds the ones a context file states itself, deterministically, when files are imported and each time a contribution is submitted:

1. relations **declared** in the file's frontmatter; and
2. IDs of approved items **mentioned** in the summary or body, such as "see API-002". The proposed type comes from the guide's pairing for the two categories, else `depends_on`. A revision only proposes the mentions it adds, because its base version was approved as it was.

Only approved, non-archived items of the product (or of the feature's view) count. A declared relation with an unknown or archived target, an invalid type, or `validates` from a category other than QA scenario is dropped with a warning; mentions of things that are not items, such as ticket numbers, are ignored.

Found relationships are stored on the contribution as **proposals** with their reasons. They are not relationships until a product lead decides:

- The **Product Manager or the supervisor**, but not the contributor, accepts or rejects each one once the contribution is submitted (pending review or awaiting merge). Accepting adds the relationship with the chosen type, pinned by the server; **Accept all** uses the proposed types. A rejection is final for that contribution, so resubmitting never proposes it again.
- Leads can **add their own** relationships at the same stage, from the suggestions or by picking any approved item.
- **Merging waits.** Merge, merge all and feature merge are refused while a proposal is undecided, and say why.
- Decisions appear in the activity log (`relationship_accepted`, `relationship_rejected`, `relationship_added`).

**Suggestions** are weaker hints, computed as the contributor types (about half a second after the last change) and never stored: approved items that share a fact key with the draft, and the guide's usual pairings within the same capability. Each says why; at most 10 are listed. Contributors can add a suggestion as one of their own relationships with one click, which is reviewed with the content as before.

### Stale links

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
4. Report **assumptions**, **open questions**, **conflicts** (approved items stating different values for the same fact key; both values are shown, none is chosen), **gaps** (empty sections, capabilities without context, missing or outdated QA coverage) and stale links. Empty sections are reported as **coverage** ("2 of 10 sections covered"), not as problems: the Overview shows only covered sections and lists the others as "Not covered yet", and they do not make a product "Needs attention".
5. Record the source item IDs, versions and content hashes, plus a fingerprint.

A new **revision** is stored only when the fingerprint changes. Merges, archiving, link re-verification and new capabilities regenerate immediately, with a recorded trigger and an activity event. Approvals do not, because approved contributions are not in main until they are merged. Edits made to files on disk are detected on the next read or at startup. The Overview says so ("Rules engine · recalculated automatically from merged items. No AI.") and has no Regenerate button; `POST …/main-context/regenerate` remains for compatibility, and nothing changes if the sources are the same.

Members can export the main context, one role's view and a manifest as Markdown and JSON (see the README). Until an AI-written version is approved, every export is labelled as the rules-engine view, not an approved AI document.

## AI-written main context

AI drafts, people approve ([docs/04-ai-main-context.md](04-ai-main-context.md), revised by [docs/05](05-one-draft-teams-role-scope.md)). The rules engine above stays the source of every finding; an AI provider only writes readable text on top of it.

1. The PM or the supervisor generates a draft (`POST …/main-context/drafts`). There is at most one open draft, and Generate is refused while the active version is current. With an active version that is outdated, the new draft starts from it: sections whose items didn't change are copied exactly. Only approved, merged, active items of the covered sections are sent, with the product brief and the rules engine's findings. No people, drafts, reviews or activity.
2. The answer is checked: every section once, every paragraph cited, only items that were sent, nothing too long. A failing answer is never saved. Warnings (an uncited item, a number or code span no cited item contains, one side of a conflict, citations from other sections only) are kept with the draft.
3. The draft (`MCD-001`, …) is saved as **ready** with its sources, the rules engine's fingerprint, a hash per AI-written section and of its Markdown. Contexta adds the deterministic parts itself under **From the rules engine**: capabilities, key facts, conflicts, assumptions, open questions, missing information, uncovered sections and sources.
4. A draft that isn't right is **fixed in place**: the PM or the supervisor selects entries and asks the AI to fix each one, with a note, or removes it; every other entry is kept exactly. A draft outdated by a merge is **updated**: only the sections whose items changed, and "In short", are rewritten. Each fix or update is the draft's next revision.
5. The **Product Manager and the supervisor** approve its current revision: two different people, each once. A new revision clears the approvals of the earlier one. Only a draft that is ready and **current** can be approved. There is no Reject; drafts rejected before stay readable in the history.
6. The newest approved draft is the **active** version. Older approved versions are **superseded** and stay readable and exportable.

**Freshness** is computed on every read, never stored. A draft or version is current while the rules engine's fingerprint equals the one it recorded; otherwise it is outdated, with reasons such as "DB-001 v1 → v2", "API-007 added" or "BR-002 archived". Merging never regenerates AI text: the status changes at once, and a lead updates the open draft or generates the next main context when needed. An outdated active version stays the active version and says so; Contexta never falls back to an older one.

Approvals are recorded for the "acting as" person. Without sign-in, Contexta can't verify that two different people approved; drafts, exports and the manifest say `identity: simulated`.

The **Context graph** (`/p/:id/graph`, linked from the Overview and the Explorer) draws the same main context: the main context at the center, its ten sections around it (dashed when missing) and the approved items that build each section, with their relationships. Drafts and other proposed new items on main can be shown as faded ghosts; they never count toward a section or the main context. Feature-branch work is not shown.
