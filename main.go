package main

import (
	"log"
	"net/http"
	"time"

	"github.com/likhitha-m/wallet/internal/api/handlers"
	"github.com/likhitha-m/wallet/internal/api/repositories"
	"github.com/likhitha-m/wallet/internal/api/routes"
	"github.com/likhitha-m/wallet/internal/api/services"
	"github.com/likhitha-m/wallet/internal/config"
	"github.com/likhitha-m/wallet/internal/storage"
)

func main() {
	cfg := config.Load()
	db, err := storage.Open(cfg.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	wallet := handlers.NewWallet(services.NewWallet(repositories.NewWallet(db)))
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           routes.New(wallet),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("wallet listening on http://%s", cfg.Addr)
	err = server.ListenAndServe()
	db.Close()
	log.Fatal(err)
}
