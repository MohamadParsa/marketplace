package bootstrap_test

import (
	"context"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/reviewpostgres"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestPostgresStoreOrderAlertsSurviveReopen(t *testing.T) {
	repository, db := cachePostgres(t)
	ctx := context.Background()
	fixture := commerceSeed()
	storeID := fixture.Stores[0].ID
	const member = "selected-store-user"
	fixture.Users = append(fixture.Users, backoffice.User{ID: member, Name: "گیرنده نمونه", Phone: "09000000118", Active: true})
	fixture.Access.Roles = append(fixture.Access.Roles, identity.RoleDefinition{
		ID: "store-alert-reader", Name: "مشاهدهٔ سفارش آزمایشی", Scope: identity.ScopeStore, Permissions: []string{"orders.read"}, Version: 1,
	})
	fixture.Access.Grants = append(fixture.Access.Grants, identity.RoleGrant{UserID: member, StoreID: storeID, RoleID: "store-alert-reader"})
	fixture.StoreMemberships = append(fixture.StoreMemberships, identity.StoreMembership{UserID: member, StoreID: storeID})
	if err := repository.Update(ctx, func(w *backoffice.Workspace) error { *w = fixture; return nil }); err != nil {
		t.Fatal(err)
	}
	size := func() (int64, int64) {
		t.Helper()
		var legacy, split int64
		if err := db.QueryRow(ctx, "SELECT pg_total_relation_size('review_workspace'), pg_total_relation_size('review_workspace_storage')").Scan(&legacy, &split); err != nil {
			t.Fatal(err)
		}
		return legacy, split
	}
	legacyBefore, splitBefore := size()
	handler := bootstrap.NewHTTPHandlerWithRepository(gatewaySettingsConfig(), repository)
	admin := login(t, handler, "09000000001")
	path := "/backoffice/stores/" + storeID + "/order-alerts"
	commerceHTTP(t, handler, "", "", "GET", path, nil, "", 401)
	view := readJSON[backoffice.StoreOrderAlertView](t, commerceHTTP(t, handler, admin, "", "GET", path, nil, "", 200))
	if len(view.Members) != 1 || view.Members[0].UserID != member || len(view.Recipients) != 1 || view.Version != 0 {
		t.Fatal("wrong store directory", view)
	}
	commerceHTTP(t, handler, admin, "", "POST", path,
		commerce.StoreOrderAlertSettings{Recipients: []commerce.StoreOrderAlertRecipient{{UserID: member, Channel: commerce.OrderAlertSMS}}},
		"seller-order-alert-fixture", 200)

	reopened, err := reviewpostgres.New(ctx, db, backoffice.EmptyWorkspace())
	if err != nil {
		t.Fatal(err)
	}
	handler = bootstrap.NewHTTPHandlerWithRepository(gatewaySettingsConfig(), reopened)
	view = readJSON[backoffice.StoreOrderAlertView](t, commerceHTTP(t, handler, admin, "", "GET", path, nil, "", 200))
	if view.Version != 1 || len(view.Recipients) != 1 ||
		view.Recipients[0].Channel != commerce.OrderAlertSMS || view.Recipients[0].UserID != member {
		t.Fatal("store policy could not be loaded through the narrow projection", view)
	}
	legacyAfter, splitAfter := size()
	t.Logf("review_workspace bytes %d -> %d; review_workspace_storage bytes %d -> %d", legacyBefore, legacyAfter, splitBefore, splitAfter)
}
