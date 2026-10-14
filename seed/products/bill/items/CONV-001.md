---
id: CONV-001
title: Backend code structure and conventions
summary: How the Go payment services are laid out, named, formatted and tested, so every change reads like the code around it.
product: bill
category: coding_conventions
platforms: [backend]
owner: { person: daniel-okafor, role: backend-developer }
epistemic: decided
lifecycle: active
version: 1
provenance: { kind: human, author: daniel-okafor }
references:
  - label: payments service repository
    url: https://git.example.com/payments
updated:
  at: 2026-09-08T10:00:00Z
  by: daniel-okafor
  note: Wrote down the conventions the team already follows.
approved:
  at: 2026-09-09T09:15:00Z
  by: marcus-lee
---

## Layout

- `cmd/<service>/main.go` wires configuration and dependencies; no business logic.
- `internal/<domain>/` holds one bounded context each (`payments`, `billers`, `reconciliation`). Packages never import a sibling's internals; they talk through the interfaces declared by the consumer.
- `internal/platform/` holds shared infrastructure: database, HTTP server, BillerHub client, logging.

## Naming

- Packages are short, singular nouns (`payment`, not `payments_utils`).
- Exported types are named for what they are (`Payment`, `Biller`), not what they contain (`PaymentData`).
- Errors are `ErrX` sentinels or `XError` types; wrap with `fmt.Errorf("submit %s: %w", id, err)`.
- Database tables are plural snake_case (`bill_payments`); columns are snake_case.

## Style and formatting

- `gofmt` and `golangci-lint` (config in the repository root) must pass in CI.
- Log with `slog`, one structured event per decision, never with personal data.

## Tests

- Table-driven unit tests next to the code; integration tests in `internal/<domain>/integrationtest` against a disposable Postgres.
- Every bug fix starts with a failing test.
