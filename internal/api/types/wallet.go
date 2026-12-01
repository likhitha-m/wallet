package types

import "github.com/likhitha-m/wallet/internal/api/models"

type DepositRequest struct {
	Amount int64 `json:"amount_paise"`
}

type TransferRequest struct {
	From   int64 `json:"from_account_id"`
	To     int64 `json:"to_account_id"`
	Amount int64 `json:"amount_paise"`
}

type TransferResponse struct {
	From models.Account `json:"from"`
	To   models.Account `json:"to"`
}
