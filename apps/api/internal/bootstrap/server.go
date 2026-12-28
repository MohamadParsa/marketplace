package bootstrap

import (
	"context"
	"errors"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/localcache"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/postgresrepo"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/rediscache"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/reviewpostgres"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"
	"log/slog"
	"net/http"
	"os"
	"time"
)

func NewHTTPServer(cfg config.Config, lifecycle fx.Lifecycle) (*http.Server, error) {
	return newHTTPServer(cfg, lifecycle, nil)
}
func newHTTPServer(cfg config.Config, lifecycle fx.Lifecycle, logs *OperationLogging) (*http.Server, error) {
	server := &http.Server{Addr: cfg.Address, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 64 << 10}
	review := cfg.Environment == "local" || cfg.Environment == "test"
	if review && cfg.DatabaseURL != "" {
		return nil, errors.New("live database requires a public environment; test OTP is disabled for live data")
	}
	if cfg.ReviewDatabaseURL != "" && cfg.DatabaseURL != "" {
		return nil, errors.New("configure only one database mode")
	}
	if !review && cfg.ReviewDatabaseURL != "" {
		return nil, errors.New("review database is restricted to local/test")
	}
	if !review && cfg.DatabaseURL == "" {
		return nil, errors.New("public environments require DATABASE_URL; memory fixtures are disabled")
	}
	dsn := cfg.DatabaseURL
	if dsn == "" {
		dsn = cfg.ReviewDatabaseURL
	}
	if dsn == "" {
		server.Handler, _ = newCatalogHandlerRuntime(cfg, backofficememory.New(backofficememory.Fixture()), nil, logs)
		if logs == nil && lifecycle != nil {
			if h, ok := server.Handler.(*loggedHandler); ok {
				lifecycle.Append(fx.Hook{OnStop: h.Close})
			}
		}
		return server, nil
	}
	options, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		return nil, errors.New("invalid database configuration")
	}
	startupTimeout := 10 * time.Second
	if cfg.DatabaseURL != "" {
		// A live startup also synchronizes catalog projections from the persisted workspace.
		startupTimeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), startupTimeout)
	defer cancel()
	db, e := pgxpool.NewWithConfig(ctx, options)
	if e != nil {
		return nil, e
	}
	var repo *postgresrepo.Repository
	if cfg.DatabaseURL != "" {
		if cfg.Environment == "production" && cfg.MigrationsDirectory != "" {
			if e = migrateLiveDatabase(ctx, cfg, db); e != nil {
				db.Close()
				return nil, e
			}
		}
		repo, e = postgresrepo.NewLive(ctx, db)
	} else {
		repo, e = reviewpostgres.New(ctx, db, backofficememory.Fixture())
	}
	if e != nil {
		db.Close()
		return nil, e
	}
	lifecycle.Append(fx.Hook{OnStop: func(context.Context) error { db.Close(); return nil }})
	var cache *backoffice.PublicCache
	if cfg.PublicCacheEnabled {
		if cfg.RedisURL == "" {
			cache = backoffice.NewPublicCache(localcache.New(32<<20, 1024))
			slog.Info("public catalog cache enabled", "backend", "local")
		} else if store, err := rediscache.New(cfg.RedisURL); err != nil {
			slog.Warn("public cache disabled: invalid configuration")
		} else {
			cache = backoffice.NewPublicCache(store)
			lifecycle.Append(fx.Hook{OnStop: func(context.Context) error { return store.Close() }})
		}
		if cache != nil {
			cache.ConfigureTTLs(cfg.CacheHomeTTL, cfg.CacheProductTTL, cfg.CacheListingTTL, cfg.CacheSuggestionsTTL)
		}
	}
	var workspace *backoffice.Service
	server.Handler, workspace = newCatalogHandlerRuntime(cfg, repo, cache, logs)
	if !review {
		sms, err := workspace.ReadSMSRuntime(ctx)
		if err != nil || !sms.OTPConfigured() {
			db.Close()
			return nil, errors.New("public environments require configured SMS.ir OTP settings in the backoffice or deployment environment")
		}
	}
	if cfg.Environment == "production" && cfg.ZibalProductionMerchantID != "" {
		if e = workspace.PrepareProductionZibal(ctx, cfg.ZibalProductionMerchantID); e != nil {
			db.Close()
			return nil, e
		}
	}
	if e = workspace.PrepareTorobPay(ctx, review && cfg.TorobPayLocalSimulation, map[string]string{
		"client_id": cfg.TorobPayClientID, "client_secret": cfg.TorobPayClientSecret,
		"username": cfg.TorobPayUsername, "api_password": cfg.TorobPayPassword,
	}); e != nil {
		db.Close()
		return nil, e
	}
	if logs == nil && lifecycle != nil {
		if h, ok := server.Handler.(*loggedHandler); ok {
			lifecycle.Append(fx.Hook{OnStop: h.Close})
		}
	}
	registerRecentHistoryCleanup(lifecycle, workspace)
	registerMessageWorker(lifecycle, workspace)
	if (cfg.WebSurface == "storefront" || cfg.WebSurface == "") && cfg.SMTPAddress != "" {
		registerProductAlerts(lifecycle, workspace)
	}
	if cfg.WebSurface == "storefront" {
		registerCommerceExpiry(lifecycle, workspace)
		registerPaymentRefundWorker(lifecycle, workspace)
	}
	if cache != nil && cfg.WebSurface == "storefront" {
		warmCtx, warmCancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		lifecycle.Append(fx.Hook{OnStart: func(context.Context) error {
			go func() {
				defer close(done)
				ctx, cancel := context.WithTimeout(warmCtx, 45*time.Second)
				defer cancel()
				if cfg.CacheWarmupEnabled {
					result := workspace.WarmPublicCache(ctx, 12)
					slog.Info("public cache warmup", "result", result, "cache", cache.Stats(), "reads", repo.CatalogReadStatistics())
				}
				cancel()
				ticker := time.NewTicker(time.Minute)
				defer ticker.Stop()
				for {
					select {
					case <-warmCtx.Done():
						return
					case <-ticker.C:
						slog.Info("public cache statistics", "cache", cache.Stats(), "reads", repo.CatalogReadStatistics())
					}
				}
			}()
			return nil
		}, OnStop: func(ctx context.Context) error {
			warmCancel()
			select {
			case <-done:
			case <-ctx.Done():
			}
			return nil
		}})
	}
	return server, nil
}

func migrateLiveDatabase(ctx context.Context, cfg config.Config, db *pgxpool.Pool) error {
	migrationDB := db
	if cfg.MigrationDatabaseURL != "" {
		var err error
		migrationDB, err = pgxpool.New(ctx, cfg.MigrationDatabaseURL)
		if err != nil {
			return errors.New("invalid live migration database configuration")
		}
		defer migrationDB.Close()
	}
	return postgresrepo.Migrate(ctx, migrationDB, os.DirFS(cfg.MigrationsDirectory))
}
