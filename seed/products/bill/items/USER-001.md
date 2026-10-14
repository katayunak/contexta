---
id: USER-001
title: Certainty about payment outcomes
summary: Customers need to know immediately whether a payment went through, is still processing, or failed and why.
product: bill
capability: payments
category: user_need
owner: { person: maya-chen, role: product-manager }
epistemic: decided
lifecycle: active
version: 1
provenance: { kind: human, author: maya-chen }
references:
  - label: Customer interviews, August 2026 (12 participants)
    url: https://research.example.com/bill/interviews-2026-08
updated:
  at: 2026-08-20T14:00:00Z
  by: maya-chen
  note: Summarized the August customer interviews.
approved:
  at: 2026-08-21T09:30:00Z
  by: marcus-lee
---

## Need

When customers pay a bill they want certainty. In interviews, 9 of 12 participants had paid a bill twice because they were not sure the first payment worked.

## Implications

- Every payment must end in a state the customer understands: Paid, Processing (with an expected time) or Failed (with a reason).
- "Processing" without a time estimate makes customers retry; see BR-002 and BR-003.
