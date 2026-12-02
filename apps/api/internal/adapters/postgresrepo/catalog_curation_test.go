package postgresrepo

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCatalogCurationPreviewAndTransactionalApply(t *testing.T) {
	dsn := os.Getenv("MARKETPLACE_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set isolated PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	control, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close(context.Background())
	schema := "catalog_curation_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	name := pgx.Identifier{schema}.Sanitize()
	if _, err = control.Exec(ctx, "CREATE SCHEMA "+name); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = control.Exec(context.Background(), "DROP SCHEMA "+name+" CASCADE") }()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	migrations := os.DirFS(filepath.Join("..", "..", "..", "..", "..", "db", "migrations"))
	if err = Migrate(ctx, db, migrations); err != nil {
		t.Fatal(err)
	}
	seed := backoffice.Workspace{
		Users:            []backoffice.User{{ID: "admin", Phone: "09000000001", Name: "fixture admin", Role: identity.RoleSuperAdmin, Active: true, Version: 1}},
		Stores:           []store.Store{{ID: "legacy-one", Name: "old 1", Active: true}, {ID: "legacy-two", Name: "old 2", Active: true}},
		StoreMemberships: []identity.StoreMembership{{UserID: "admin", StoreID: "legacy-one"}},
		Categories:       []catalog.Category{{ID: "earbuds", Name: "earbuds", Published: true}, {ID: "headphones", Name: "headphones", Published: true}, {ID: "obsolete", Name: "obsolete", Published: true}},
		Products:         []catalog.Product{{ID: "retained", Name: "retained", CategoryID: "headphones", Model: "shared", Status: "published", ImageID: "retained-media"}, {ID: "removed", Name: "removed", CategoryID: "obsolete", Model: "shared", Status: "published", ImageID: "obsolete-media"}},
		Variants:         []catalog.Variant{{ID: "retained-variant", ProductID: "retained"}, {ID: "removed-variant", ProductID: "removed"}},
		Offers: []catalog.Offer{
			{ID: "cheap-empty", ProductID: "retained", VariantID: "retained-variant", StoreID: "legacy-one", Price: 50},
			{ID: "cheap-in-stock", ProductID: "retained", VariantID: "retained-variant", StoreID: "legacy-two", Price: 100, Stock: 4},
			{ID: "expensive", ProductID: "retained", VariantID: "retained-variant", StoreID: "legacy-one", Price: 150, Stock: 8},
			{ID: "removed-offer", ProductID: "removed", VariantID: "removed-variant", StoreID: "legacy-one", Price: 100, Stock: 4},
		},
		Commerce: &commerce.State{PurchasePolicy: &commerce.PurchasePolicy{Mode: "closed"}, Settings: commerce.DefaultSettings(), Carts: []commerce.Cart{{ID: "cart", Lines: []commerce.CartLine{{OfferID: "expensive", Quantity: 1}, {OfferID: "removed-offer", Quantity: 2}}}}},
	}
	repo, err := initialize(ctx, db, seed, "live")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, "INSERT INTO catalog_media(id,data) VALUES ('obsolete-media',$1),('retained-media',$1)", []byte{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	plan := backoffice.CatalogCurationPlan{
		AdminPhone: "09000000001", DefaultStoreID: "default-store", DefaultName: "default store", KeepRoots: []string{"earbuds"},
		Groups: []backoffice.CatalogCurationGroup{{ID: "earbuds", Name: "audio", Children: []string{"headphones"}}}, Expected: backoffice.CurationCounts(seed),
		Sellers: []backoffice.CatalogCurationSeller{{UserID: "seller-user", Phone: "09000000002", Name: "seller", StoreID: "seller-store", StoreName: "seller store", DeniedCategories: []string{"earbuds"}}},
	}
	preview, err := RunCatalogCuration(ctx, db, plan, false)
	if err != nil || preview.After.Products != 1 || preview.After.Stores != 2 || preview.RemovedDuplicateOffers != 2 {
		t.Fatalf("unexpected preview: %+v, %v", preview, err)
	}
	unchanged, err := repo.Snapshot(ctx)
	if err != nil || len(unchanged.Products) != 2 {
		t.Fatalf("preview changed the workspace: %v", err)
	}
	if _, err := RunCatalogCuration(ctx, db, plan, true); err != nil {
		t.Fatal(err)
	}
	actual, err := repo.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(actual.Offers) != 1 || actual.Offers[0].ID != "cheap-in-stock" || actual.Offers[0].Stock != 4 || actual.Offers[0].StoreID != "default-store" || actual.Commerce.PurchasePolicy.Mode != "closed" {
		t.Fatal("offers, stock, ownership or purchase lock changed incorrectly")
	}
	if len(actual.StoreMemberships) != 2 || actual.StoreMemberships[0].StoreID != "default-store" || len(actual.Access.Grants) != 2 {
		t.Fatal("default store permissions were not applied")
	}
	if len(actual.Users) != 2 || len(actual.Stores) != 2 || backoffice.StoreAllowsCategory(actual, actual.Stores[1], "headphones") || actual.Users[1].PasswordHash != "" {
		t.Fatal("seller category exclusion or OTP account was not applied")
	}
	lines := actual.Commerce.Carts[0].Lines
	if len(lines) != 1 || lines[0].OfferID != "cheap-in-stock" || !lines[0].ReviewRequired {
		t.Fatal("cart references were not reconciled")
	}
	for _, query := range []string{
		"SELECT count(*) FROM review_stores WHERE id LIKE 'legacy-%'",
		"SELECT count(*) FROM catalog_public_products WHERE id='removed'",
		"SELECT count(*) FROM catalog_product_codes WHERE product_id='removed'",
		"SELECT count(*) FROM catalog_media WHERE id='obsolete-media'",
	} {
		var count int
		if err := db.QueryRow(ctx, query).Scan(&count); err != nil || count != 0 {
			t.Fatalf("orphaned catalog records for %q: %d, %v", query, count, err)
		}
	}
}
