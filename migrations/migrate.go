package migrations

import (
	"database/sql"
	_ "embed"
)

//go:embed 000001_create_wallet.up.sql
var schema string

func Apply(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(schema); err != nil {
		return err
	}
	return tx.Commit()
}
