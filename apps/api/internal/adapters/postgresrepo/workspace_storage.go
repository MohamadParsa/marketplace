package postgresrepo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/content"
	"github.com/cherriva/marketplace/apps/api/internal/domain/customer"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
	"github.com/jackc/pgx/v5"
)

type workspaceSection struct {
	key   string
	field func(*backoffice.Workspace) any
	clear func(*backoffice.Workspace)
}

func workspaceField[T any](key string, field func(*backoffice.Workspace) *T) workspaceSection {
	return workspaceSection{
		key:   key,
		field: func(w *backoffice.Workspace) any { return field(w) },
		clear: func(w *backoffice.Workspace) {
			var zero T
			*field(w) = zero
		},
	}
}

// These are names of physical columns from the workspace-sections migration.
// No field or SQL identifier is supplied by a caller.
var workspaceSections = []workspaceSection{
	workspaceField("categories", func(w *backoffice.Workspace) *[]catalog.Category { return &w.Categories }),
	workspaceField("brands", func(w *backoffice.Workspace) *[]catalog.Brand { return &w.Brands }),
	workspaceField("attributes", func(w *backoffice.Workspace) *[]catalog.AttributeDefinition { return &w.Attributes }),
	workspaceField("products", func(w *backoffice.Workspace) *[]catalog.Product { return &w.Products }),
	workspaceField("variants", func(w *backoffice.Workspace) *[]catalog.Variant { return &w.Variants }),
	workspaceField("offers", func(w *backoffice.Workspace) *[]catalog.Offer { return &w.Offers }),
	workspaceField("banner_assets", func(w *backoffice.Workspace) *[]content.BannerAsset { return &w.BannerAssets }),
	workspaceField("record_numbers", func(w *backoffice.Workspace) *map[string]int64 { return &w.RecordNumbers }),
	workspaceField("audit", func(w *backoffice.Workspace) *[]backoffice.Audit { return &w.Audit }),
	workspaceField("commerce", func(w *backoffice.Workspace) **commerce.State { return &w.Commerce }),
	workspaceField("orders", func(w *backoffice.Workspace) *[]orders.Order { return &w.Orders }),
	workspaceField("recently_viewed", func(w *backoffice.Workspace) *[]customer.RecentlyViewedEntry { return &w.RecentlyViewed }),
	workspaceField("wishlist", func(w *backoffice.Workspace) *[]customer.WishlistEntry { return &w.Wishlist }),
	workspaceField("procurement", func(w *backoffice.Workspace) **backoffice.ProcurementState { return &w.Procurement }),
	workspaceField("offer_revisions", func(w *backoffice.Workspace) *[]backoffice.OfferRevision { return &w.OfferRevisions }),
}

func (section workspaceSection) column() string { return "section_" + section.key }

func (section workspaceSection) marshal(w *backoffice.Workspace) ([]byte, error) {
	data, err := json.Marshal(section.field(w))
	if err != nil {
		return nil, err
	}
	// The extracted fields use omitempty in the compatibility document.
	if bytes.Equal(data, []byte("null")) || bytes.Equal(data, []byte("[]")) || bytes.Equal(data, []byte("{}")) {
		return nil, nil
	}
	return data, nil
}

func readSplitWorkspace(ctx context.Context, tx pgx.Tx, write, withBannerMedia bool) (backoffice.Workspace, error) {
	var state backoffice.Workspace
	var header []byte
	columns := []string{"payload"}
	dest := []any{&header}
	for _, section := range workspaceSections {
		if section.key == "banner_assets" && !withBannerMedia {
			continue
		}
		columns = append(columns, section.column())
		dest = append(dest, section.field(&state))
	}
	query := "SELECT " + strings.Join(columns, ",") + " FROM review_workspace_storage WHERE singleton"
	if write {
		query += " FOR UPDATE"
	}
	if err := tx.QueryRow(ctx, query).Scan(dest...); err != nil {
		return state, err
	}
	err := json.Unmarshal(header, &state)
	return state, err
}

type workspaceSectionHashes map[string][sha256.Size]byte

func captureWorkspaceSections(state backoffice.Workspace, withBannerMedia bool) (workspaceSectionHashes, error) {
	hashes := make(workspaceSectionHashes, len(workspaceSections))
	for _, section := range workspaceSections {
		if section.key == "banner_assets" && !withBannerMedia {
			continue
		}
		raw, err := section.marshal(&state)
		if err != nil {
			return nil, err
		}
		hashes[section.key] = sha256.Sum256(raw)
	}
	return hashes, nil
}

func queueSplitWorkspace(batch *pgx.Batch, state backoffice.Workspace, before workspaceSectionHashes, withBannerMedia bool) (bool, error) {
	productsChanged := false
	var changes []string
	var conditions []string
	args := []any{nil}
	for _, section := range workspaceSections {
		if section.key == "banner_assets" && !withBannerMedia {
			section.clear(&state)
			continue
		}
		raw, err := section.marshal(&state)
		if err != nil {
			return false, err
		}
		section.clear(&state)
		if before[section.key] == sha256.Sum256(raw) {
			continue
		}
		switch section.key {
		case "products", "variants", "offers":
			productsChanged = true
		}
		args = append(args, raw)
		param := fmt.Sprintf("$%d::jsonb", len(args))
		changes = append(changes, section.column()+" = "+param)
		conditions = append(conditions, section.column()+" IS DISTINCT FROM "+param)
	}
	header, err := json.Marshal(state)
	if err != nil {
		return false, err
	}
	args[0] = header
	// A header that is equal can reuse its original TOAST value even when
	// another column changes. Entirely unchanged requests create no row version.
	changes = append(changes, "payload = CASE WHEN payload IS DISTINCT FROM $1::jsonb THEN $1::jsonb ELSE payload END")
	conditions = append(conditions, "payload IS DISTINCT FROM $1::jsonb")
	batch.Queue("UPDATE review_workspace_storage SET "+strings.Join(changes, ", ")+
		" WHERE singleton AND ("+strings.Join(conditions, " OR ")+")", args...)
	return productsChanged, nil
}
