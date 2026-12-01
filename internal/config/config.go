package config

import "os"

type Config struct {
	Addr   string
	DBPath string
}

func Load() Config {
	cfg := Config{Addr: "127.0.0.1:8080", DBPath: "wallet.db"}
	if addr := os.Getenv("WALLET_ADDR"); addr != "" {
		cfg.Addr = addr
	}
	if path := os.Getenv("WALLET_DB"); path != "" {
		cfg.DBPath = path
	}
	return cfg
}
