package postgresrepo

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/jackc/pgx/v5"
)

func TestBrandSlugRolloutTransaction(t *testing.T) {
	dsn := os.Getenv("MARKETPLACE_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("set isolated PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background())
	schema := pgx.Identifier{"brand_slug_" + strconv.FormatInt(time.Now().UnixNano(), 36)}.Sanitize()
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schema+"; SET SEARCH_PATH TO "+schema); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	if _, err := conn.Exec(ctx, `
		CREATE TABLE review_workspace(singleton bool PRIMARY KEY, payload jsonb);
		CREATE TABLE catalog_public_state(singleton bool PRIMARY KEY, payload jsonb, full_payload jsonb,
			dependency_hash text DEFAULT 'before', generation integer DEFAULT 1, dependency_revision integer DEFAULT 1);
		INSERT INTO review_workspace VALUES (true, '{"brands":[{"id":"fixture","name":"فیلیپس","active":true,"version":1}],"private_marker":"keep"}');
		INSERT INTO catalog_public_state(singleton,payload,full_payload)
			SELECT true, payload - 'private_marker', (payload - 'private_marker') || '{"products":[{"id":"keep"}]}' FROM review_workspace;
	`); err != nil {
		t.Fatal(err)
	}
	assertState := func(slug string, version, generation int) {
		t.Helper()
		var brands []catalog.Brand
		var projectionsMatch bool
		var marker, product string
		var gen, rev int
		if err := conn.QueryRow(ctx, `
			SELECT w.payload->'brands', p.payload->'brands' = w.payload->'brands' AND p.full_payload->'brands' = w.payload->'brands',
				w.payload->>'private_marker', p.full_payload#>>'{products,0,id}', p.generation,p.dependency_revision
			FROM review_workspace w CROSS JOIN catalog_public_state p
		`).Scan(&brands, &projectionsMatch, &marker, &product, &gen, &rev); err != nil {
			t.Fatal(err)
		}
		if len(brands) != 1 || brands[0].Slug != slug || brands[0].Version != version ||
			!projectionsMatch || marker != "keep" || product != "keep" || gen != generation || rev != generation {
			t.Fatalf("unexpected workspace or public projection: %v %v %q %q %d/%d", brands, projectionsMatch, marker, product, gen, rev)
		}
	}
	workspaceSize := func() int64 {
		t.Helper()
		var size int64
		if err := conn.QueryRow(ctx, "SELECT pg_total_relation_size('review_workspace')").Scan(&size); err != nil {
			t.Fatal(err)
		}
		return size
	}
	before := workspaceSize()
	var after int64
	preview, err := RunBrandSlugRollout(ctx, conn, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	plan := preview.([]backoffice.BrandSlugEdit)
	if len(plan) != 1 || plan[0].Slug != "philips" {
		t.Fatal(plan)
	}
	if _, err := RunBrandSlugRollout(ctx, conn, plan, false); err != nil {
		t.Fatal(err)
	}
	assertState("", 1, 1)
	for i := 0; i < 2; i++ {
		result, err := RunBrandSlugRollout(ctx, conn, plan, true)
		if err != nil || result.(backoffice.BrandSlugPlanResult).Changed != 1-i {
			t.Fatalf("unexpected result on run %d: %v %v", i, result, err)
		}
		assertState("philips", 2, 2)
		if i == 0 {
			after = workspaceSize()
		} else if replay := workspaceSize(); replay != after {
			t.Fatalf("workspace grew on replay: %d → %d", after, replay)
		}
	}
	t.Logf("workspace disk size before/apply/replay: %d/%d/%d bytes", before, after, workspaceSize())
}
