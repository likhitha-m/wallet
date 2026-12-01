package routes

import (
	"net/http"

	"github.com/likhitha-m/wallet/internal/api/handlers"
)

func New(wallet *handlers.Wallet) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /accounts", wallet.Create)
	mux.HandleFunc("GET /accounts/{id}/balance", wallet.Balance)
	mux.HandleFunc("POST /accounts/{id}/deposits", wallet.Deposit)
	mux.HandleFunc("POST /transfers", wallet.Transfer)
	return mux
}
