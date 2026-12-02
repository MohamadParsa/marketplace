package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/postgresrepo"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	dsn := os.Getenv("REVIEW_DATABASE_URL")
	if dsn == "" || os.Getenv("APP_ENV") == "production" || os.Getenv("DATABASE_URL") != "" {
		return errors.New("an isolated local REVIEW_DATABASE_URL is required")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return errors.New("invalid review database configuration")
	}
	ip := net.ParseIP(cfg.ConnConfig.Host)
	if cfg.ConnConfig.Host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return errors.New("the review database must be on loopback")
	}
	for _, fallback := range cfg.ConnConfig.Fallbacks {
		ip := net.ParseIP(fallback.Host)
		if fallback.Host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return errors.New("the review database fallback must be on loopback")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()
	var origin string
	if err := db.QueryRow(ctx, "SELECT data_origin FROM review_workspace WHERE singleton").Scan(&origin); err != nil {
		return err
	}
	if origin != "review" {
		return errors.New("the database must already contain a review workspace")
	}
	repo, err := postgresrepo.NewReview(ctx, db, backoffice.EmptyWorkspace())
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
	fmt.Printf("Imported %d homepage sections into the local review workspace.\n", count)
	return nil
}
