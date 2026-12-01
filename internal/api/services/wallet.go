package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/likhitha-m/wallet/internal/api/models"
	"github.com/likhitha-m/wallet/internal/api/repositories"
	"github.com/likhitha-m/wallet/internal/api/types"
)

type Rejection string

func (r Rejection) Error() string { return string(r) }

const (
	ErrInvalidAmount       Rejection = "amount_paise must be positive"
	ErrInvalidTransfer     Rejection = "provide two distinct positive account IDs"
	ErrAccountNotFound     Rejection = "account not found"
	ErrSourceNotFound      Rejection = "source account not found"
	ErrDestinationNotFound Rejection = "destination account not found"
	ErrInsufficientFunds   Rejection = "insufficient funds"
	ErrBalanceLimit        Rejection = "balance limit exceeded"
	ErrKeyReused           Rejection = "idempotency key already used for a different request"
)

type Wallet struct {
	repo *repositories.Wallet
}

func NewWallet(repo *repositories.Wallet) *Wallet {
	return &Wallet{repo: repo}
}

func (s *Wallet) Create(ctx context.Context, key string) (models.Account, error) {
	return mutate(ctx, s.repo, key, "create", func(tx *repositories.WalletTx) (models.Account, error) {
		return tx.CreateAccount(ctx)
	})
}

func (s *Wallet) Balance(ctx context.Context, id int64) (models.Account, error) {
	a, err := s.repo.Account(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return a, ErrAccountNotFound
	}
	return a, err
}

func (s *Wallet) Deposit(ctx context.Context, key string, id int64, req types.DepositRequest) (models.Account, error) {
	if req.Amount <= 0 {
		return models.Account{}, ErrInvalidAmount
	}
	fingerprint := fmt.Sprintf("deposit:%d:%d", id, req.Amount)
	return mutate(ctx, s.repo, key, fingerprint, func(tx *repositories.WalletTx) (models.Account, error) {
		a, err := tx.Account(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return a, ErrAccountNotFound
		}
		if err != nil {
			return a, err
		}
		if a.Balance > math.MaxInt64-req.Amount {
			return a, ErrBalanceLimit
		}
		a.Balance += req.Amount
		if err := tx.UpdateBalance(ctx, a); err != nil {
			return a, err
		}
		return a, tx.RecordDeposit(ctx, id, req.Amount)
	})
}

func (s *Wallet) Transfer(ctx context.Context, key string, req types.TransferRequest) (types.TransferResponse, error) {
	if req.From <= 0 || req.To <= 0 || req.From == req.To {
		return types.TransferResponse{}, ErrInvalidTransfer
	}
	if req.Amount <= 0 {
		return types.TransferResponse{}, ErrInvalidAmount
	}
	fingerprint := fmt.Sprintf("transfer:%d:%d:%d", req.From, req.To, req.Amount)
	return mutate(ctx, s.repo, key, fingerprint, func(tx *repositories.WalletTx) (types.TransferResponse, error) {
		var result types.TransferResponse
		from, err := tx.Account(ctx, req.From)
		if errors.Is(err, sql.ErrNoRows) {
			return result, ErrSourceNotFound
		}
		if err != nil {
			return result, err
		}
		to, err := tx.Account(ctx, req.To)
		if errors.Is(err, sql.ErrNoRows) {
			return result, ErrDestinationNotFound
		}
		if err != nil {
			return result, err
		}
		if from.Balance < req.Amount {
			return result, ErrInsufficientFunds
		}
		if to.Balance > math.MaxInt64-req.Amount {
			return result, ErrBalanceLimit
		}
		from.Balance -= req.Amount
		to.Balance += req.Amount
		if err := tx.UpdateBalance(ctx, from); err != nil {
			return result, err
		}
		if err := tx.UpdateBalance(ctx, to); err != nil {
			return result, err
		}
		if err := tx.RecordTransfer(ctx, from.ID, to.ID, req.Amount); err != nil {
			return result, err
		}
		return types.TransferResponse{From: from, To: to}, nil
	})
}

type outcome[T any] struct {
	Value     T         `json:"value"`
	Rejection Rejection `json:"rejection,omitempty"`
}

func mutate[T any](ctx context.Context, repo *repositories.Wallet, key, fingerprint string, run func(*repositories.WalletTx) (T, error)) (T, error) {
	var result outcome[T]
	err := repo.Transact(ctx, func(tx *repositories.WalletTx) error {
		if key != "" {
			storedFingerprint, body, err := tx.Replay(ctx, key)
			switch {
			case err == nil && storedFingerprint != fingerprint:
				return ErrKeyReused
			case err == nil:
				return json.Unmarshal(body, &result)
			case !errors.Is(err, sql.ErrNoRows):
				return err
			}
		}

		value, err := run(tx)
		if err != nil {
			if key == "" || !errors.As(err, &result.Rejection) {
				return err
			}
		} else {
			result.Value = value
		}
		if key == "" {
			return nil
		}
		// Save successful writes and business refusals in the same transaction.
		body, err := json.Marshal(result)
		if err != nil {
			return err
		}
		return tx.SaveReplay(ctx, key, fingerprint, body)
	})
	if err != nil {
		return result.Value, err
	}
	if result.Rejection != "" {
		return result.Value, result.Rejection
	}
	return result.Value, nil
}
