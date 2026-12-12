// listing-slug-plan previews the public URL defaults without editing catalog data.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/jackc/pgx/v5"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	dsn := os.Getenv("REVIEW_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		return fmt.Errorf("a catalog database connection is required")
	}
	cfg, e := pgx.ParseConfig(dsn)
	if e != nil {
		return fmt.Errorf("invalid database configuration")
	}
	cfg.RuntimeParams["default_transaction_read_only"] = "on"
	cfg.RuntimeParams["statement_timeout"] = "6000"
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	conn, e := pgx.ConnectConfig(ctx, cfg)
	if e != nil {
		return fmt.Errorf("catalog database is unavailable")
	}
	defer conn.Close(context.Background())
	var w backoffice.Workspace
	if e = conn.QueryRow(ctx, "SELECT payload FROM catalog_public_state WHERE singleton").Scan(&w); e != nil {
		return fmt.Errorf("public catalog projection is missing or unreadable")
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(backoffice.PreviewListingSlugs(w))
}
