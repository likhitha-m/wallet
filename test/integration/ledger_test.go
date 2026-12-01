package integration

import (
	"context"
	"database/sql"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/likhitha-m/wallet/internal/api/handlers"
	"github.com/likhitha-m/wallet/internal/api/models"
	"github.com/likhitha-m/wallet/internal/api/repositories"
	"github.com/likhitha-m/wallet/internal/api/routes"
	"github.com/likhitha-m/wallet/internal/api/services"
	"github.com/likhitha-m/wallet/internal/storage"
)

func TestLedgerAuditsAndReconciles(t *testing.T) {
	ctx := context.Background()
	db, err := storage.Open(filepath.Join(t.TempDir(), "wallet.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	wallet := services.NewWallet(repositories.NewWallet(db))
	h := routes.New(handlers.NewWallet(wallet))
	from, to := create(t, h), create(t, h)

	deposited := depositRequest(h, from, 100, "deposit")
	expectStatus(t, deposited, http.StatusOK)
	expectReplay(t, deposited, depositRequest(h, from, 100, "deposit"))
	expectStatus(t, transferRequest(h, from, to, 101, "refused"), http.StatusConflict)

	execSQL(t, db, `CREATE TRIGGER fail_ledger BEFORE INSERT ON ledger
		BEGIN SELECT RAISE(ABORT, 'injected ledger failure'); END`)
	expectStatus(t, transferRequest(h, from, to, 40, "transfer"), http.StatusInternalServerError)
	expectBalances(t, h, from, to, 100, 0)
	execSQL(t, db, "DROP TRIGGER fail_ledger")
	moved := transferRequest(h, from, to, 40, "transfer")
	expectStatus(t, moved, http.StatusOK)
	expectReplay(t, moved, transferRequest(h, from, to, 40, "transfer"))

	entries := ledgerEntries(t, wallet)
	if len(entries) != 2 {
		t.Fatalf("got %d entries, want exactly one deposit and one transfer", len(entries))
	}
	if d := entries[0]; d.Kind != "deposit" || d.From != nil || d.To != from || d.Amount != 100 || d.RecordedAt == "" {
		t.Fatalf("unexpected deposit: %+v", d)
	}
	if m := entries[1]; m.Kind != "transfer" || m.From == nil || *m.From != from || m.To != to || m.Amount != 40 || m.ID <= entries[0].ID {
		t.Fatalf("unexpected transfer: %+v", m)
	}
	for _, statement := range []string{
		"UPDATE ledger SET amount_paise = 1 WHERE id = 1",
		"DELETE FROM ledger WHERE id = 1",
		"INSERT OR REPLACE INTO ledger (id, kind, to_account_id, amount_paise) VALUES (1, 'deposit', 1, 1)",
	} {
		if _, err := db.Exec(statement); err == nil {
			t.Fatalf("ledger accepted mutation: %s", statement)
		}
	}

	report, err := wallet.Reconcile(ctx)
	if err != nil || report.AccountsChecked != 2 || len(report.Mismatches) != 0 {
		t.Fatalf("expected clean reconciliation, got %+v, err %v", report, err)
	}
	execSQL(t, db, "UPDATE accounts SET balance_paise = 41 WHERE id = ?", to)
	report, err = wallet.Reconcile(ctx)
	if err != nil || len(report.Mismatches) != 1 {
		t.Fatalf("expected one mismatch, got %+v, err %v", report, err)
	}
	mismatch := report.Mismatches[0]
	if mismatch.AccountID != to || mismatch.Stored == nil || *mismatch.Stored != 41 || mismatch.Ledger != "40" {
		t.Fatalf("unexpected mismatch: %+v", mismatch)
	}
}

func TestLedgerBackfillsExistingBalancesOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	execSQL(t, legacy, `CREATE TABLE accounts (
		id INTEGER PRIMARY KEY,
		balance_paise INTEGER NOT NULL DEFAULT 0 CHECK (balance_paise >= 0)
	) STRICT;
	INSERT INTO accounts (id, balance_paise) VALUES (1, 0), (2, 250)`)
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		db, err := storage.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		wallet := services.NewWallet(repositories.NewWallet(db))
		entries := ledgerEntries(t, wallet)
		report, err := wallet.Reconcile(context.Background())
		db.Close()
		if err != nil || report.AccountsChecked != 2 || len(report.Mismatches) != 0 {
			t.Fatalf("expected two reconciled accounts, got %+v, err %v", report, err)
		}
		if len(entries) != 1 || entries[0].Kind != "opening" || entries[0].To != 2 || entries[0].Amount != 250 {
			t.Fatalf("expected one opening balance of 250 for account 2, got %+v", entries)
		}
	}
}

func ledgerEntries(t *testing.T, wallet *services.Wallet) []models.LedgerEntry {
	t.Helper()
	var entries []models.LedgerEntry
	if err := wallet.WalkLedger(context.Background(), func(entry models.LedgerEntry) error {
		entries = append(entries, entry)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return entries
}

func execSQL(t *testing.T, db *sql.DB, statement string, args ...any) {
	t.Helper()
	if _, err := db.Exec(statement, args...); err != nil {
		t.Fatal(err)
	}
}
