CREATE TABLE IF NOT EXISTS accounts (
    id INTEGER PRIMARY KEY,
    balance_paise INTEGER NOT NULL DEFAULT 0 CHECK (balance_paise >= 0)
) STRICT;

CREATE TABLE IF NOT EXISTS idempotency (
    key TEXT PRIMARY KEY,
    fingerprint TEXT NOT NULL,
    outcome BLOB NOT NULL
) STRICT;
