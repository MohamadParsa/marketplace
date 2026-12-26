package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/postgresrepo"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	file := flag.String("file", "", "category product SEO template package")
	production := flag.Bool("production", false, "target the explicitly configured live workspace")
	preview := flag.Bool("preview", false, "show matching and missing categories without writing")
	skipUnmatched := flag.Bool("skip-unmatched", false, "only seed categories whose slug and optional source ID match")
	flag.Parse()
	if err := run(*file, *production, *preview, *skipUnmatched); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(file string, production, preview, skipUnmatched bool) error {
	var origin string
	dsn := os.Getenv("REVIEW_DATABASE_URL")
	if production {
		if os.Getenv("APP_ENV") != "production" || dsn != "" || os.Getenv("DATABASE_URL") == "" {
			return errors.New("an isolated production configuration with DATABASE_URL is required")
		}
		origin = "live"
		dsn = os.Getenv("DATABASE_URL")
	} else {
		if dsn == "" || os.Getenv("APP_ENV") == "production" || os.Getenv("DATABASE_URL") != "" {
			return errors.New("a local REVIEW_DATABASE_URL is required")
		}
		origin = "review"
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	if !production {
		if !loopback(config.ConnConfig.Host) {
			return errors.New("review database must be on loopback")
		}
		for _, fallback := range config.ConnConfig.Fallbacks {
			if !loopback(fallback.Host) {
				return errors.New("review database fallback must be on loopback")
			}
		}
	}
	input, err := os.Open(file)
	if err != nil {
		return err
	}
	defer input.Close()
	seeds, err := backoffice.ReadCategoryProductSEOSeeds(input)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return err
	}
	defer db.Close()
	var actual string
	var categories []catalog.Category
	if err := db.QueryRow(ctx, "SELECT data_origin, section_categories FROM review_workspace_storage WHERE singleton").Scan(&actual, &categories); err != nil {
		return err
	}
	if actual != origin {
		return errors.New("existing workspace origin does not match the selected environment")
	}
	if skipUnmatched {
		var skipped []string
		seeds, skipped = matchedSeeds(categories, seeds)
		if len(skipped) > 0 {
			fmt.Printf("Skipped unmatched category slugs: %s\n", strings.Join(skipped, ", "))
		}
	}
	planned, err := backoffice.SeedCategoryProductSEO(&backoffice.Workspace{Categories: categories}, seeds, time.Now().UTC())
	if err != nil {
		return err
	}
	if preview {
		fmt.Printf("Matched %d category SEO templates; %d new templates would be installed in the %s workspace.\n", len(seeds), planned, origin)
		return nil
	}
	if planned == 0 {
		fmt.Printf("Imported 0 new category SEO templates into the %s workspace.\n", origin)
		return nil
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
	unchanged := errors.New("already seeded")
	var imported int
	err = repo.UpdateWithoutBannerMedia(ctx, func(w *backoffice.Workspace) error {
		n, err := backoffice.SeedCategoryProductSEO(w, seeds, time.Now().UTC())
		if err != nil {
			return err
		}
		if n == 0 {
			return unchanged
		}
		imported = n
		return nil
	})
	if err != nil && !errors.Is(err, unchanged) {
		return err
	}
	fmt.Printf("Imported %d new category SEO templates into the %s workspace.\n", imported, origin)
	return nil
}

func matchedSeeds(categories []catalog.Category, seeds []backoffice.CategoryProductSEOSeed) ([]backoffice.CategoryProductSEOSeed, []string) {
	bySlug := make(map[string]string, len(categories))
	for _, category := range categories {
		if !category.Archived && category.Slug != "" {
			bySlug[category.Slug] = category.ID
		}
	}
	matches := make([]backoffice.CategoryProductSEOSeed, 0, len(seeds))
	var skipped []string
	for _, seed := range seeds {
		id, found := bySlug[seed.Slug]
		if !found || (seed.GooshiShopCategoryID > 0 && id != "gsp-cat-"+strconv.Itoa(seed.GooshiShopCategoryID)) {
			skipped = append(skipped, seed.Slug)
			continue
		}
		matches = append(matches, seed)
	}
	return matches, skipped
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}
