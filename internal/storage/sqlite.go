package storage

import (
	"database/sql"
	"net/url"
	"path/filepath"

	"github.com/likhitha-m/wallet/migrations"
	_ "modernc.org/sqlite"
)

func Open(path string) (*sql.DB, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: filepath.ToSlash(absPath)}
	dsn.RawQuery = "_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	// Immediate transactions acquire SQLite's writer lock before wallet reads.
	db.SetMaxOpenConns(1)
	if err := migrations.Apply(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
