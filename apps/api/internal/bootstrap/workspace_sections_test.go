package bootstrap_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/postgresrepo"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestWorkspaceSectionsUpgradeAndMixedWriters(t *testing.T) {
	_, pool := cachePostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	migration := func(direction string) {
		t.Helper()
		file := filepath.Join("..", "..", "..", "..", "db", "migrations", "000025-workspace-sections."+direction+".sql")
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	migration("down")
	// The old process continues using the original named relation after upgrade.
	oldRepo, err := postgresrepo.NewReview(ctx, pool, backoffice.Workspace{})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := func() string {
		t.Helper()
		var value string
		if err := pool.QueryRow(ctx, "SELECT payload::text FROM review_workspace WHERE singleton").Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	before := snapshot()
	migration("up")
	if snapshot() != before {
		t.Fatal("migration changed existing workspace content")
	}
	newRepo, err := postgresrepo.NewReview(ctx, pool, backoffice.Workspace{})
	if err != nil {
		t.Fatal(err)
	}

	// Old readers must lock the same physical row used by new writers.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var singleton bool
	if err := tx.QueryRow(ctx, "SELECT singleton FROM review_workspace WHERE singleton FOR UPDATE").Scan(&singleton); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "SELECT singleton FROM review_workspace_storage WHERE singleton FOR UPDATE NOWAIT").Scan(&singleton); err == nil {
		t.Fatal("legacy SELECT FOR UPDATE did not lock split storage")
	} else {
		var problem *pgconn.PgError
		if !errors.As(err, &problem) || problem.Code != "55P03" {
			t.Fatal(err)
		}
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}

	// A legacy reader already waiting on a new writer must receive its
	// committed columns, rather than a pre-lock compatibility snapshot.
	writeTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer writeTx.Rollback(ctx)
	if _, err := writeTx.Exec(ctx, "UPDATE review_workspace_storage SET section_categories=jsonb_set(section_categories,'{0,name}',to_jsonb($1::text)) WHERE singleton", "نام پس از قفل"); err != nil {
		t.Fatal(err)
	}
	reader, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Release()
	got := make(chan error, 1)
	readerID := reader.Conn().PgConn().PID()
	go func() {
		var name string
		err := reader.QueryRow(ctx, "SELECT payload#>>'{categories,0,name}' FROM review_workspace WHERE singleton FOR UPDATE").Scan(&name)
		if err == nil && name != "نام پس از قفل" {
			err = errors.New("legacy lock read returned stale category data")
		}
		got <- err
	}()
	for {
		var blocked bool
		if err := pool.QueryRow(ctx, "SELECT cardinality(pg_blocking_pids($1)) > 0", int32(readerID)).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			break
		}
		select {
		case err := <-got:
			t.Fatalf("legacy reader returned before unlock: %v", err)
		default:
			runtime.Gosched()
		}
	}
	if err := writeTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-got; err != nil {
		t.Fatal(err)
	}

	if err := oldRepo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Categories[0].Name = "دسته از نسخه پیشین"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := newRepo.Update(ctx, func(w *backoffice.Workspace) error {
		if w.Categories[0].Name != "دسته از نسخه پیشین" {
			return errors.New("new writer lost the preceding legacy update")
		}
		w.Products[0].Name = "محصول از نسخه جدید"
		event := backoffice.Audit{ID: "split-upgrade-test", Action: "test.storage", Actor: "fixture", At: time.Now().UTC()}
		w.Audit = append(w.Audit, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	legacy, err := oldRepo.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if legacy.Categories[0].Name != "دسته از نسخه پیشین" || legacy.Products[0].Name != "محصول از نسخه جدید" ||
		legacy.Audit[len(legacy.Audit)-1].ID != "split-upgrade-test" {
		t.Fatal("compatibility snapshot is missing a committed update")
	}
	after := snapshot()
	migration("down")
	if snapshot() != after {
		t.Fatal("rollback lost a committed update")
	}
}

func TestSplitStorageKeepsUnchangedLargeColumnsOutOfUpdate(t *testing.T) {
	repo, pool, handler, _ := staffPerformanceFixture(t)
	ctx := context.Background()
	read := func() (products, banner, commerce, category string) {
		t.Helper()
		err := pool.QueryRow(ctx, `
			SELECT md5(section_products::text), md5(section_banner_assets::text),
			       md5(section_commerce::text), md5(section_categories::text)
			FROM review_workspace_storage WHERE singleton`).Scan(&products, &banner, &commerce, &category)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	products, banner, commerce, category := read()
	// These trigger columns must not even appear in the generated SET list
	// when an unrelated category changes.
	if _, err := pool.Exec(ctx, `
		CREATE FUNCTION reject_unrelated_workspace_write() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'category mutation targeted an unchanged section';
		END
		$$;
		CREATE TRIGGER reject_unrelated_workspace_write
		BEFORE UPDATE OF section_products, section_banner_assets, section_commerce ON review_workspace_storage
		FOR EACH ROW EXECUTE FUNCTION reject_unrelated_workspace_write()
	`); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateWithoutBannerMedia(ctx, func(w *backoffice.Workspace) error {
		w.Categories[0].Name = "تغییر مستقل دسته"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	nextProducts, nextBanner, nextCommerce, nextCategory := read()
	if [3]string{products, banner, commerce} != [3]string{nextProducts, nextBanner, nextCommerce} || category == nextCategory {
		t.Fatal("category edit did not isolate its write")
	}

	if _, err := pool.Exec(ctx, `
		DROP TRIGGER reject_unrelated_workspace_write ON review_workspace_storage;
		CREATE TRIGGER reject_unrelated_workspace_write
		BEFORE UPDATE OF section_products, section_variants, section_offers, section_banner_assets, section_categories, section_recently_viewed, section_wishlist, section_procurement
		ON review_workspace_storage FOR EACH ROW EXECUTE FUNCTION reject_unrelated_workspace_write()
	`); err != nil {
		t.Fatal(err)
	}
	buyer := loginAt(t, handler, "storefront", "09000000005")["token"].(string)
	raw := commerceHTTP(t, handler, buyer, "", "POST", "/storefront/account/addresses", backoffice.AddressInput{
		Recipient: "گیرنده آزمایشی", RecipientSelf: new(bool), RecipientNationalID: "0013547895",
		Phone: "09000000111", Province: "تهران", City: "تهران",
		Street: "نشانی نمونه", PostalCode: "1234567890", HouseNumber: "12",
	}, "split-write-address", 200)
	if len(raw) == 0 {
		t.Fatal("address write returned no result")
	}
	endProducts, endBanner, endCommerce, endCategory := read()
	if [3]string{nextProducts, nextBanner, nextCategory} != [3]string{endProducts, endBanner, endCategory} || nextCommerce == endCommerce {
		t.Fatal("address edit did not isolate its write")
	}
	if err := repo.UpdateCatalogWithFiles(ctx, nil, func(_ *backoffice.Workspace) error { return nil }); err != nil {
		t.Fatalf("an unchanged catalog import targeted an unchanged section: %v", err)
	}
}
