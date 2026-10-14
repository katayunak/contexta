---
id: ARCH-002
title: Reconciliation worker
summary: Background worker that resolves Processing payments by polling BillerHub status until they are Paid or Failed.
product: bill
capability: provider-integration
category: architecture
platforms: [backend]
owner: { person: daniel-okafor, role: backend-developer }
epistemic: decided
lifecycle: active
version: 1
provenance: { kind: agent, author: claude-code, on_behalf_of: daniel-okafor }
references:
  - label: reconciler package
    url: https://git.example.com/payments/tree/main/internal/reconciler
  - label: "PAY-512: Document reconciliation behavior"
    url: https://tracker.example.com/browse/PAY-512
facts:
  - { key: reconciliation.give_up_hours, value: "24" }
relations:
  - { type: implements, target: BR-001, pinned_version: 3 }
  - { type: depends_on, target: INT-001, pinned_version: 4 }
  - { type: depends_on, target: INT-002, pinned_version: 1 }
updated:
  at: 2026-09-25T15:45:00Z
  by: daniel-okafor
  note: Documented reconciliation schedule and failure handling from the reconciler package.
approved:
  at: 2026-09-26T09:20:00Z
  by: marcus-lee
---

> Drafted by Claude Code from the `reconciler` package during PAY-512, on behalf of Daniel Okafor. Reviewed and approved by Marcus Lee.

## Schedule

| Attempt | When |
|---|---|
| First status check | 30 s after the submit timeout |
| Following checks | Exponential backoff: 1, 2, 4, 8, then every 15 min |
| Give up | 24 h after submission |

Each check calls `GET /bh/v3/payments/{ref}` with the 3 s status timeout from INT-001.

## Outcomes

- Provider reports paid or failed → transition the payment and send a push notification.
- Provider has no record after 24 h → `failed` with reason `provider_unconfirmed` (BR-001).
- Provider unreachable → keep the payment `processing` and retry on schedule.

## Notes

- Jobs are keyed by payment ID, so enqueueing twice is harmless.
- Relies on `X-BH-Request-Id` lookups behaving as described in INT-002.
