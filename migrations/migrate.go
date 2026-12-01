package migrations

import (
	"database/sql"
	_ "embed"
	"fmt"
)

//go:embed 000001_create_wallet.up.sql
var schema string

//go:embed 000002_create_ledger.up.sql
var ledgerSchema string

func Apply(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	migrations := []string{schema, ledgerSchema}
	if version < 0 || version > len(migrations) {
		return fmt.Errorf("unsupported wallet schema version %d", version)
	}
	for i, statement := range migrations[version:] {
		if _, err := tx.Exec(statement); err != nil {
			return fmt.Errorf("wallet migration %d: %w", version+i+1, err)
		}
	}
	if version < len(migrations) {
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", len(migrations))); err != nil {
			return err
		}
	}
	return tx.Commit()
}
