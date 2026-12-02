package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/postgresrepo"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	production := flag.Bool("production", false, "import the production homepage after both applications have been updated")
	flag.Parse()
	if err := run(*production); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(production bool) error {
	dsn := os.Getenv("REVIEW_DATABASE_URL")
	wantOrigin := "review"
	if production {
		if os.Getenv("APP_ENV") != "production" || dsn != "" || os.Getenv("DATABASE_URL") == "" {
			return errors.New("an isolated production configuration with DATABASE_URL is required")
		}
		dsn = os.Getenv("DATABASE_URL")
		wantOrigin = "live"
	} else if dsn == "" || os.Getenv("APP_ENV") == "production" || os.Getenv("DATABASE_URL") != "" {
		return errors.New("an isolated local REVIEW_DATABASE_URL is required")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return errors.New("invalid review database configuration")
	}
	if !production {
		if !loopback(cfg.ConnConfig.Host) {
			return errors.New("the review database must be on loopback")
		}
		for _, fallback := range cfg.ConnConfig.Fallbacks {
			if !loopback(fallback.Host) {
				return errors.New("the review database fallback must be on loopback")
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return errors.New("database connection failed")
	}
	defer db.Close()
	var origin string
	if err := db.QueryRow(ctx, "SELECT data_origin FROM review_workspace WHERE singleton").Scan(&origin); err != nil {
		return err
	}
	if origin != wantOrigin {
		return errors.New("existing workspace origin does not match the selected environment")
	}
	var repo *postgresrepo.Repository
	if production {
		repo, err = postgresrepo.NewLive(ctx, db)
	} else {
		repo, err = postgresrepo.NewReview(ctx, db, backoffice.EmptyWorkspace())
	}
	if err != nil {
		return err
	}
	unchanged := errors.New("home layout already configured")
	var count int
	err = repo.Update(ctx, func(w *backoffice.Workspace) error {
		if !backoffice.ImportLegacyHomeSections(w) {
			return unchanged
		}
		count = len(w.HomeSections.Order)
		return nil
	})
	if errors.Is(err, unchanged) {
		fmt.Println("Home layout already configured. No changes.")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("Imported %d homepage sections into the %s workspace.\n", count, wantOrigin)
	return nil
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}
