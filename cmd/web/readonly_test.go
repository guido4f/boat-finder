package main

import (
	"os"
	"testing"

	"boat-finder/internal/database"
)

// Needs a database: TEST_DB_CONN_STRING="host=localhost ..." go test ./cmd/web
func TestConnectionIsReadOnly(t *testing.T) {
	conn := os.Getenv("TEST_DB_CONN_STRING")
	if conn == "" {
		t.Skip("TEST_DB_CONN_STRING not set")
	}
	db, err := database.New(readOnly(conn))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("SHOW transaction_read_only")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var value string
	if !rows.Next() || rows.Scan(&value) != nil || value != "on" {
		t.Fatalf("transaction_read_only = %q, want on", value)
	}
}
