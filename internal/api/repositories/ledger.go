package repositories

import (
	"context"

	"github.com/likhitha-m/wallet/internal/api/models"
)

func (t *WalletTx) RecordDeposit(ctx context.Context, id, amount int64) error {
	_, err := t.tx.ExecContext(ctx, "INSERT INTO ledger (kind, to_account_id, amount_paise) VALUES ('deposit', ?, ?)", id, amount)
	return err
}

func (t *WalletTx) RecordTransfer(ctx context.Context, from, to, amount int64) error {
	_, err := t.tx.ExecContext(ctx, "INSERT INTO ledger (kind, from_account_id, to_account_id, amount_paise) VALUES ('transfer', ?, ?, ?)", from, to, amount)
	return err
}

func (t *WalletTx) Accounts(ctx context.Context) ([]models.Account, error) {
	rows, err := t.tx.QueryContext(ctx, "SELECT id, balance_paise FROM accounts ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var accounts []models.Account
	for rows.Next() {
		var a models.Account
		if err := rows.Scan(&a.ID, &a.Balance); err != nil {
			return nil, err
		}
		accounts = append(accounts, a)
	}
	return accounts, rows.Err()
}

func (t *WalletTx) WalkLedger(ctx context.Context, visit func(models.LedgerEntry) error) error {
	rows, err := t.tx.QueryContext(ctx, "SELECT id, kind, from_account_id, to_account_id, amount_paise, recorded_at FROM ledger ORDER BY id")
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var entry models.LedgerEntry
		if err := rows.Scan(&entry.ID, &entry.Kind, &entry.From, &entry.To, &entry.Amount, &entry.RecordedAt); err != nil {
			return err
		}
		if err := visit(entry); err != nil {
			return err
		}
	}
	return rows.Err()
}
