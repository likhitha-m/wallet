package models

type LedgerEntry struct {
	ID         int64  `json:"id"`
	Kind       string `json:"kind"`
	From       *int64 `json:"from_account_id,omitempty"`
	To         int64  `json:"to_account_id"`
	Amount     int64  `json:"amount_paise"`
	RecordedAt string `json:"recorded_at"`
}
