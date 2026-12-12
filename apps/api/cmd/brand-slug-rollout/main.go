// brand-slug-rollout exports a brand manifest or validates and applies one.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/postgresrepo"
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
	manifest := flag.String("manifest", "", "existing manifest to validate")
	apply := flag.Bool("apply", false, "commit the validated manifest")
	flag.Parse()
	if flag.NArg() != 0 || (*apply && *manifest == "") {
		return errors.New("use no flags to export, -manifest to preview, or -manifest with -apply to commit")
	}
	var plan []backoffice.BrandSlugEdit
	if *manifest != "" {
		data, err := os.ReadFile(*manifest)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &plan); err != nil {
			return err
		}
		if len(plan) == 0 {
			return errors.New("empty brand manifest")
		}
	}
	dsn := os.Getenv("REVIEW_DATABASE_URL")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	if dsn == "" {
		return errors.New("a catalog database connection is required")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	cfg.RuntimeParams["lock_timeout"] = "5000"
	cfg.RuntimeParams["statement_timeout"] = "30000"
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return errors.New("catalog database is unavailable")
	}
	defer conn.Close(context.Background())
	result, err := postgresrepo.RunBrandSlugRollout(ctx, conn, plan, *apply)
	if err != nil {
		return err
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	return out.Encode(result)
}
