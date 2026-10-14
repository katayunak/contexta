# Context lifecycle

## Contributions

A contribution either creates an item or revises an approved one.

```
draft ──submit──▶ pending_review ──approve──▶ approved   (item becomes official)
  ▲                    │ ├──reject──────────▶ rejected
  └──edit── changes_requested ◀─request changes─┘
draft | changes_requested | rejected ──archive──▶ archived
```

- Only the **contributor** edits or submits, and only while the contribution is a draft or has changes requested. Each save increments `revision`; a save with an outdated revision is rejected (409).
- Submitting runs full validation and **routes a reviewer** by category: product context → PM, technical context → supervisor, other context → the requested reviewer or the supervisor. Nobody reviews their own work; the other lead reviews instead.
- Only the **assigned reviewer** decides. Rejecting or requesting changes requires feedback. Leads or the current reviewer can reassign a pending review.
- On approval the item is written to official context. New items get version 1; revisions get the next version. The approver and time are recorded.
- A revision written against an older version cannot be approved (409). The contributor must rebase onto the current version first.
- Drafts, pending, rejected and archived contributions are visible with their status, but **never** count as approved context or influence the main context.

Approved items are archived directly by a product lead, with a reason. Archived items leave the main context; items that depend on them are flagged.

## Relationships

`depends_on`, `implements` and `validates` (QA scenarios only) point from the dependent item to what it builds on. Targets must be approved, non-archived items of the same product. Each relationship pins the target **version** it was checked against; the server sets pins and ignores client values.

When the target moves past the pin, the link is **stale**. The UI explains this, for example: "BR-002 changed from v2 to v3 after QA-002 was last checked against it". A stale link is *possibly* outdated, not invalid. The item's owner or a lead can mark it as still valid, which re-pins it without changing the item's version.

## Impact analysis

For an item or a proposed revision, Contexta follows explicit relationships backwards:

- **Directly connected**: items that declare a link to the changed item.
- **Possibly affected**: items reached only through other items. A person must decide.
- Also shown: owners and roles to involve, QA scenarios, open questions, stale links today, and links that will become stale once the change is approved.

No AI is involved and no connection is guessed.

## Main context generation

`MainContextGenerator` (in `internal/domain/maincontext.go`) is deterministic:

1. Collect **approved, active** items of the product.
2. Group them into sections by category: purpose, users and needs, scope, business rules, capabilities, UX, technical contracts, quality constraints, QA and acceptance.
3. Each entry links to its item and shows its version, summary and facts.
4. Report **assumptions**, **open questions**, **conflicts** (approved items stating different values for the same fact key; both values are shown, none is chosen), **gaps** (empty sections, capabilities without context, missing or outdated QA coverage) and stale links.
5. Record the source item IDs, versions and content hashes, plus a fingerprint.

A new **revision** is stored only when the fingerprint changes. Approvals, archiving, link re-verification and new capabilities regenerate immediately, with a recorded trigger and an activity event. Edits made to files on disk are detected on the next read or at startup. Members can also request regeneration; nothing changes if the sources are the same.
