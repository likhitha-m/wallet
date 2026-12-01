# Wallet service

A Go HTTP API for accounts that hold integer balances in paise. SQLite stores balances and idempotency records across restarts.

## Run

With Go 1.24 or newer, run `go run .` from the repository root. The server listens on `127.0.0.1:8080` and creates `wallet.db` on startup. Set `WALLET_ADDR` or `WALLET_DB` to override those defaults.

## Try it

These examples use a fresh database, where the first two accounts will have IDs 1 and 2.

```sh
curl -sS -X POST http://127.0.0.1:8080/accounts
curl -sS -X POST http://127.0.0.1:8080/accounts

curl -sS http://127.0.0.1:8080/accounts/1/deposits \
  -H 'Content-Type: application/json' \
  -d '{"amount_paise":500}'

curl -sS http://127.0.0.1:8080/transfers \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: transfer-1' \
  -d '{"from_account_id":1,"to_account_id":2,"amount_paise":125}'

curl -sS http://127.0.0.1:8080/accounts/1/balance
# {"id":1,"balance_paise":375}
```

| Method and path | Result |
| --- | --- |
| `POST /accounts` | `201` with the new account and zero balance. Send an empty body. |
| `POST /accounts/{id}/deposits` | `200` with the updated account. |
| `POST /transfers` | `200` with the updated accounts under `from` and `to`. |
| `GET /accounts/{id}/balance` | `200` with the account and its current balance. |

Invalid input returns `400`, missing accounts return `404`, and insufficient funds or balance overflow returns `409`. A refused transfer leaves both balances unchanged. Amounts must be positive integers, and a transfer requires distinct accounts.

All three POST endpoints accept an optional `Idempotency-Key` of up to 128 bytes. A matching retry returns the original response. Reusing a key for a different endpoint or different inputs returns `409`. Keys are shared across the write endpoints and persist with the database. The service stores both successful outcomes and business refusals such as insufficient funds. Validation failures and server errors leave the key available for retry.

## Audit and reconcile

Run `go run . ledger` to export the ledger in entry order, with one JSON object per line. Each successful deposit records one credit, and each successful transfer records a debit and a credit in one entry. Account creation starts at zero. Replays and refused requests add no entries.

Run `go run . reconcile` to recompute each account balance from the ledger and compare it with the stored balance. The command prints a JSON report and exits with a nonzero status if it finds a discrepancy. Use the same `WALLET_DB` path as the server for either command.

The upgrade records each existing nonzero balance as a one-time opening entry. The ledger starts at those balances because earlier transactions were never recorded.

## Test

Run `go test -race ./...`. The integration tests cover successful, refused, and concurrent transfers, idempotency and persistence, and the ledger’s immutability, rollback, migration, and reconciliation.

## How it works

Routes and handlers live under `internal/api`. The service enforces balance rules, and the repository applies changes in an SQLite transaction. The transaction acquires the writer lock before it reads balances. Each transfer commits both balance updates, its ledger entry, and its idempotency result together.

## One thing I’d change

I’d give audit exports their own read-only snapshot so exporting a large ledger doesn’t hold the wallet’s writer lock.
