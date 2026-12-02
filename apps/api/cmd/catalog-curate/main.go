package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/postgresrepo"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	apply := flag.Bool("apply", false, "commit the catalog curation")
	backup := flag.String("backup", "", "verified database backup identifier")
	timeout := flag.Duration("timeout", 10*time.Minute, "maximum time for the catalog transaction")
	flag.Parse()
	if err := run(*apply, *backup, *timeout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(apply bool, backup string, timeout time.Duration) error {
	if apply && strings.TrimSpace(backup) == "" {
		return fmt.Errorf("a verified database backup is required")
	}
	if os.Getenv("APP_ENV") != "production" || os.Getenv("DATABASE_URL") == "" || os.Getenv("REVIEW_DATABASE_URL") != "" {
		return fmt.Errorf("an explicitly configured production database is required")
	}
	var plan backoffice.CatalogCurationPlan
	input := json.NewDecoder(io.LimitReader(os.Stdin, 64<<10))
	input.DisallowUnknownFields()
	if err := input.Decode(&plan); err != nil {
		return fmt.Errorf("invalid catalog curation plan: %w", err)
	}
	if input.Decode(new(any)) != io.EOF {
		return fmt.Errorf("unexpected trailing catalog curation data")
	}
	if timeout <= 0 {
		return fmt.Errorf("catalog transaction timeout must be positive")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("invalid production database configuration")
	}
	defer db.Close()
	result, err := postgresrepo.RunCatalogCuration(ctx, db, plan, apply)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		Applied bool
		backoffice.CatalogCurationResult
	}{apply, result})
}
