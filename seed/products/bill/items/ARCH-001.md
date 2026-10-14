---
id: ARCH-001
title: Payment orchestration service
summary: The payments service persists each payment, calls BillerHub within the provider timeout and hands timeouts to reconciliation.
product: bill
capability: payments
category: architecture
platforms: [backend]
owner: { person: daniel-okafor, role: backend-developer }
epistemic: decided
lifecycle: active
version: 3
provenance: { kind: human, author: daniel-okafor }
references:
  - label: payments service orchestrator
    url: https://git.example.com/payments/tree/main/internal/orchestrator
  - label: ADR-031 Asynchronous payment outcomes
    url: https://git.example.com/payments/blob/main/docs/adr/031-async-outcomes.md
facts:
  - { key: api.payments.response_budget_seconds, value: "6" }
  - { key: server.write_timeout_seconds, value: "7" }
relations:
  - { type: implements, target: API-002, pinned_version: 4 }
  - { type: implements, target: BR-001, pinned_version: 3 }
  - { type: depends_on, target: INT-001, pinned_version: 4 }
updated:
  at: 2026-09-20T14:30:00Z
  by: daniel-okafor
  note: Documented the end-to-end request budget.
approved:
  at: 2026-09-22T10:00:00Z
  by: marcus-lee
---

## Request flow

1. Validate the request and look up the `Idempotency-Key` (API-003). Return the stored response if the key was already seen.
2. Persist the payment as `created`, then move it to `submitted`.
3. Call BillerHub submit through the provider client, using the timeouts and retry policy from INT-001.
4. Final result → `paid` or `failed`, and respond `201`.
5. Timeout → `processing`, enqueue a reconciliation job (ARCH-002), and respond `202` with `expectedResolutionAt = now + 15 min`.

## Request budget

| Segment | Budget |
|---|---|
| Validation, idempotency lookup, persistence | ≤ 400 ms |
| BillerHub submit (INT-001) | ≤ 5 s |
| Response | ≤ 100 ms |
| **Total (API-002 guarantee)** | **≤ 6 s** |

## Constraints

- The HTTP server **write timeout is 7 s**. The load balancer idle timeout is 10 s.
- Payments are stored in the `payments` table (Postgres). Transitions are enforced by a database check that matches BR-001.
