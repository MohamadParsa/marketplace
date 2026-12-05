package bootstrap_test

import (
	"context"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/reviewpostgres"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

const baleGroupsRoute = "/backoffice/integrations/bale-groups"

func TestBaleGroupHTTPExclusiveEvenWhenDisabled(t *testing.T) {
	repo := backofficememory.New(commerceSeed())
	h := bootstrap.NewHTTPHandlerWithRepository(gatewaySettingsConfig(), repo)
	admin := login(t, h, "09000000001")
	viewer := login(t, h, "09000000005")
	first := backoffice.BaleGroupChange{Group: commerce.BaleGroup{Title: "پشتیبانی", ChatID: "-1011", Events: []string{backoffice.BaleGeneralTicket}}}
	supportTestRequest(t, h, viewer, "POST", baleGroupsRoute, first, "viewer-edit", 403, nil)
	var one backoffice.BaleGroupResult
	supportTestRequest(t, h, admin, "POST", baleGroupsRoute, first, "new-one", 200, &one)
	second := backoffice.BaleGroupChange{Version: one.Version, Group: commerce.BaleGroup{Title: "عملیات", ChatID: "-1012", Events: []string{backoffice.BaleGeneralTicket}}}
	supportTestRequest(t, h, admin, "POST", baleGroupsRoute, second, "conflict-event", 409, nil)
	second.Group.Events = []string{backoffice.BaleStockStoreZero}
	var two backoffice.BaleGroupResult
	supportTestRequest(t, h, admin, "POST", baleGroupsRoute, second, "new-two", 200, &two)
	var settings backoffice.IntegrationSettingsView
	supportTestRequest(t, h, admin, "GET", "/backoffice/integrations", nil, "", 200, &settings)
	if len(settings.Bale.Groups) != 2 || settings.Bale.Groups[1].ID != two.Group.ID || settings.Bale.Groups[0].Enabled {
		t.Fatal("stored groups differ from requested groups")
	}
}

func TestBaleMultipleGroupsSurvivePostgresReopen(t *testing.T) {
	ctx := context.Background()
	repo, db := cachePostgres(t)
	if err := repo.Update(ctx, func(w *backoffice.Workspace) error { *w = commerceSeed(); return nil }); err != nil {
		t.Fatal(err)
	}
	cfg := gatewaySettingsConfig()
	h := bootstrap.NewHTTPHandlerWithRepository(cfg, repo)
	a := login(t, h, "09000000001")
	common := backoffice.IntegrationSettingsInput{Bale: &backoffice.BaleSettingsInput{Shared: true, BackofficeURL: "https://admin.example.test", Token: "1234:fixture_multi_reopen"}}
	var settings backoffice.IntegrationSettingsView
	supportTestRequest(t, h, a, "POST", "/backoffice/integrations", common, "common", 200, &settings)
	for i, group := range []commerce.BaleGroup{
		{Title: "سفارش", ChatID: "-1011", Events: []string{"order.accepted"}, Enabled: true},
		{Title: "پشتیبانی", ChatID: "-1012", Events: []string{backoffice.BaleOrderTicket}, Enabled: true},
	} {
		var saved backoffice.BaleGroupResult
		supportTestRequest(t, h, a, "POST", baleGroupsRoute, backoffice.BaleGroupChange{Version: settings.Version, Group: group}, []string{"add-one", "add-two"}[i], 200, &saved)
		settings.Version = saved.Version
	}
	fresh, err := reviewpostgres.New(ctx, db, backoffice.Workspace{})
	if err != nil {
		t.Fatal(err)
	}
	h = bootstrap.NewHTTPHandlerWithRepository(cfg, fresh)
	a = login(t, h, "09000000001")
	supportTestRequest(t, h, a, "GET", "/backoffice/integrations", nil, "", 200, &settings)
	if !settings.Bale.TokenConfigured || len(settings.Bale.Groups) != 2 || settings.Bale.Groups[0].ChatID != "-1011" || settings.Bale.Groups[1].Events[0] != backoffice.BaleOrderTicket {
		t.Fatal("groups or sealed token not persisted")
	}
}
