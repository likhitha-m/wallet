package repositories

import (
	"context"
	"database/sql"

	"github.com/likhitha-m/wallet/internal/api/models"
)

type Wallet struct {
	db *sql.DB
}

func NewWallet(db *sql.DB) *Wallet {
	return &Wallet{db: db}
}

type WalletTx struct {
	tx *sql.Tx
}

func (r *Wallet) Transact(ctx context.Context, run func(*WalletTx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := run(&WalletTx{tx: tx}); err != nil {
		return err
	}
	return tx.Commit()
}

type rowQuerier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readAccount(ctx context.Context, q rowQuerier, id int64) (models.Account, error) {
	a := models.Account{ID: id}
	err := q.QueryRowContext(ctx, "SELECT balance_paise FROM accounts WHERE id = ?", id).Scan(&a.Balance)
	return a, err
}

func (r *Wallet) Account(ctx context.Context, id int64) (models.Account, error) {
	return readAccount(ctx, r.db, id)
}

func (t *WalletTx) Account(ctx context.Context, id int64) (models.Account, error) {
	return readAccount(ctx, t.tx, id)
}

func (t *WalletTx) CreateAccount(ctx context.Context) (models.Account, error) {
	var a models.Account
	err := t.tx.QueryRowContext(ctx, "INSERT INTO accounts DEFAULT VALUES RETURNING id, balance_paise").Scan(&a.ID, &a.Balance)
	return a, err
}

func (t *WalletTx) UpdateBalance(ctx context.Context, a models.Account) error {
	_, err := t.tx.ExecContext(ctx, "UPDATE accounts SET balance_paise = ? WHERE id = ?", a.Balance, a.ID)
	return err
}

func (t *WalletTx) Replay(ctx context.Context, key string) (string, []byte, error) {
	var fingerprint string
	var body []byte
	err := t.tx.QueryRowContext(ctx, "SELECT fingerprint, outcome FROM idempotency WHERE key = ?", key).Scan(&fingerprint, &body)
	return fingerprint, body, err
}

func (t *WalletTx) SaveReplay(ctx context.Context, key, fingerprint string, body []byte) error {
	_, err := t.tx.ExecContext(ctx, "INSERT INTO idempotency (key, fingerprint, outcome) VALUES (?, ?, ?)", key, fingerprint, body)
	return err
}
