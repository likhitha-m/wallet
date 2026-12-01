package services

import (
	"cmp"
	"context"
	"math/big"
	"slices"

	"github.com/likhitha-m/wallet/internal/api/models"
	"github.com/likhitha-m/wallet/internal/api/repositories"
)

type Reconciliation struct {
	AccountsChecked int               `json:"accounts_checked"`
	Mismatches      []BalanceMismatch `json:"mismatches"`
}

type BalanceMismatch struct {
	AccountID int64  `json:"account_id"`
	Stored    *int64 `json:"stored_balance_paise"`
	Ledger    string `json:"ledger_balance_paise"`
}

func (s *Wallet) WalkLedger(ctx context.Context, visit func(models.LedgerEntry) error) error {
	return s.repo.Transact(ctx, func(tx *repositories.WalletTx) error {
		return tx.WalkLedger(ctx, visit)
	})
}

func (s *Wallet) Reconcile(ctx context.Context) (Reconciliation, error) {
	report := Reconciliation{Mismatches: []BalanceMismatch{}}
	err := s.repo.Transact(ctx, func(tx *repositories.WalletTx) error {
		accounts, err := tx.Accounts(ctx)
		if err != nil {
			return err
		}
		report.AccountsChecked = len(accounts)
		expected := make(map[int64]*big.Int, len(accounts))
		add := func(id, delta int64) {
			balance := expected[id]
			if balance == nil {
				balance = new(big.Int)
				expected[id] = balance
			}
			balance.Add(balance, big.NewInt(delta))
		}
		if err := tx.WalkLedger(ctx, func(entry models.LedgerEntry) error {
			add(entry.To, entry.Amount)
			if entry.From != nil {
				add(*entry.From, -entry.Amount)
			}
			return nil
		}); err != nil {
			return err
		}

		for _, a := range accounts {
			add(a.ID, 0)
			balance := expected[a.ID]
			if balance.Cmp(big.NewInt(a.Balance)) != 0 {
				report.Mismatches = append(report.Mismatches, BalanceMismatch{
					AccountID: a.ID, Stored: &a.Balance, Ledger: balance.String(),
				})
			}
			delete(expected, a.ID)
		}
		for id, balance := range expected {
			report.Mismatches = append(report.Mismatches, BalanceMismatch{AccountID: id, Ledger: balance.String()})
		}
		slices.SortFunc(report.Mismatches, func(a, b BalanceMismatch) int {
			return cmp.Compare(a.AccountID, b.AccountID)
		})
		return nil
	})
	return report, err
}
