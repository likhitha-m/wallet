package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/likhitha-m/wallet/internal/api/handlers"
	"github.com/likhitha-m/wallet/internal/api/models"
	"github.com/likhitha-m/wallet/internal/api/repositories"
	"github.com/likhitha-m/wallet/internal/api/routes"
	"github.com/likhitha-m/wallet/internal/api/services"
	"github.com/likhitha-m/wallet/internal/config"
	"github.com/likhitha-m/wallet/internal/storage"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(args []string) error {
	if len(args) > 1 || (len(args) == 1 && args[0] != "ledger" && args[0] != "reconcile") {
		return errors.New("usage: wallet [ledger|reconcile]")
	}
	cfg := config.Load()
	db, err := storage.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()

	wallet := services.NewWallet(repositories.NewWallet(db))
	if len(args) == 1 {
		ctx := context.Background()
		out := json.NewEncoder(os.Stdout)
		if args[0] == "ledger" {
			return wallet.WalkLedger(ctx, func(entry models.LedgerEntry) error {
				return out.Encode(entry)
			})
		}
		report, err := wallet.Reconcile(ctx)
		if err != nil {
			return err
		}
		if err := out.Encode(report); err != nil {
			return err
		}
		if len(report.Mismatches) > 0 {
			return errors.New("reconciliation found mismatched balances")
		}
		return nil
	}
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           routes.New(handlers.NewWallet(wallet)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("wallet listening on http://%s", cfg.Addr)
	return server.ListenAndServe()
}
