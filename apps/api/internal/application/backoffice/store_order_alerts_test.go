package backoffice_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func TestStoreOrderAlertsOnlySendRegistrationSMSToSelectedMembers(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	const firstUser, smsUser, unselected, foreignUser = "first-member", "sms-member", "third-member", "other-store-member"
	if err := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		if w.Access == nil {
			w.Access = &backoffice.AccessDirectory{}
		}
		w.Access.Roles = append(w.Access.Roles, identity.RoleDefinition{
			ID: "store-order-reader", Name: "Order reader", Scope: identity.ScopeStore, Permissions: []string{"orders.read"},
		})
		for i, user := range []string{firstUser, smsUser, unselected, foreignUser} {
			storeID := "store1"
			if user == foreignUser {
				storeID = "store2"
			}
			phone := "0900000010" + string(rune('1'+i))
			w.Users = append(w.Users, backoffice.User{ID: user, Name: user, Phone: phone, Active: true})
			w.StoreMemberships = append(w.StoreMemberships, identity.StoreMembership{UserID: user, StoreID: storeID})
			w.Access.Grants = append(w.Access.Grants, identity.RoleGrant{UserID: user, StoreID: storeID, RoleID: "store-order-reader"})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h.s.ConfigureSMS(backoffice.SMSRuntime{APIKey: "fixture", TemplateID: 31})
	if _, err := h.s.SaveOrderSMSTemplate(ctx, h.admin, backoffice.OrderSMSTemplateInput{
		Event: "seller.order.accepted", TemplateID: "34",
		Parameters: []commerce.OrderSMSParameter{{Name: "ORDERID", Field: "order_number"}, {Name: "STORE", Field: "store_name"}},
	}, h.key()); err != nil {
		t.Fatal(err)
	}
	current, err := h.s.ReadStoreOrderAlerts(ctx, h.admin, "store1")
	if err != nil || len(current.Members) != 3 || len(current.Recipients) != 3 || current.Version != 0 || !current.SMSAvailable {
		t.Fatalf("expected only members of this store: %#v %v", current.Members, err)
	}
	if _, err := h.s.ReadStoreOrderAlerts(ctx, h.buyer, "store1"); !errors.Is(err, backoffice.ErrForbidden) {
		t.Fatal("customer could read store alert members", err)
	}
	recipients := []commerce.StoreOrderAlertRecipient{
		{UserID: firstUser, Channel: commerce.OrderAlertSMS},
		{UserID: smsUser, Channel: commerce.OrderAlertSMS},
	}
	for _, invalid := range []commerce.StoreOrderAlertRecipient{
		{UserID: foreignUser, Channel: commerce.OrderAlertSMS},
		{UserID: unselected, Channel: commerce.OrderAlertBale},
		recipients[0],
	} {
		in := commerce.StoreOrderAlertSettings{Recipients: append(slices.Clone(recipients), invalid)}
		if _, err := h.s.SaveStoreOrderAlerts(ctx, h.admin, "store1", in, h.key()); !errors.Is(err, backoffice.ErrInvalid) {
			t.Fatal("invalid recipients were accepted", err)
		}
	}
	in, key := commerce.StoreOrderAlertSettings{Recipients: recipients}, h.key()
	for range 2 {
		body, err := h.s.SaveStoreOrderAlerts(ctx, h.admin, "store1", in, key)
		if err != nil || strings.Contains(string(body), "090000001") {
			t.Fatal("save failed or disclosed contact information", err)
		}
	}
	if _, err := h.s.SaveStoreOrderAlerts(ctx, h.admin, "store1", in, h.key()); !errors.Is(err, backoffice.ErrConflict) {
		t.Fatal("stale policy write", err)
	}

	h.add(t, h.buyer, "offer1", 1)
	p := h.accept(t, h.buyer, h.quote(t, h.buyer, "card-transfer"))
	h.approve(t, h.deposit(t, h.buyer, p.ID, "card-transfer", "150000", "STORE-ORDER-ALERT"))
	owned, err := h.s.ReadPurchases(ctx, h.buyer, p.ID)
	if err != nil || len(owned) != 1 {
		t.Fatal("purchase lookup", err)
	}
	if _, err := h.s.ConfirmPurchase(ctx, h.finance, backoffice.PurchaseAdminInput{ID: p.ID, Version: owned[0].Version}, h.key()); err != nil {
		t.Fatal(err)
	}
	w, _ := h.repo.Snapshot(ctx)
	want := map[string]bool{firstUser: true, smsUser: true}
	totals := make(map[string]int)
	for _, m := range w.Commerce.Messages {
		if m.StoreID == "" {
			continue
		}
		if !m.StoreOrderAlert || m.StoreID != "store1" || !want[m.RecipientUserID] || m.Channel != commerce.OrderAlertSMS || m.SMS == nil || m.SMS.Values["customer_name"] != "" || m.SMS.Values["order_number"] != p.Number {
			t.Fatal("unexpected seller destination or data", m.Channel, m.RecipientUserID, m.StoreID)
		}
		totals[m.Event]++
	}
	if len(totals) != 1 || totals["order.accepted"] != 2 {
		t.Fatal("expected only one registration SMS per selected user", totals)
	}

	// Clearing recipients before dispatch cancels their pending messages.
	in.Version = 1
	in.Recipients = []commerce.StoreOrderAlertRecipient{}
	if _, err := h.s.SaveStoreOrderAlerts(ctx, h.admin, "store1", in, h.key()); err != nil {
		t.Fatal(err)
	}
	if _, err := h.s.RunMessageWorkerOnce(ctx, messageSenderFunc(func(_ context.Context, m commerce.Message) backoffice.MessageResult {
		if m.StoreID != "" {
			t.Error("worker sent an obsolete seller alert")
		}
		return backoffice.MessageResult{Outcome: "accepted"}
	})); err != nil {
		t.Fatal(err)
	}
	w, _ = h.repo.Snapshot(ctx)
	for _, m := range w.Commerce.Messages {
		if m.StoreOrderAlert && m.Status != "cancelled" {
			t.Fatal("obsolete message still eligible for delivery", m.Status)
		}
	}
}

func TestStoreOrderAlertsUseSMSForExistingRecipientsAndCancelObsoleteQueue(t *testing.T) {
	h := newCommerceHarness(t)
	ctx := context.Background()
	legacy := commerce.StoreOrderAlertRecipient{UserID: h.ops.ID, Channel: commerce.OrderAlertBale}
	if err := h.repo.Update(ctx, func(w *backoffice.Workspace) error {
		w.Access = &backoffice.AccessDirectory{
			Roles:  []identity.RoleDefinition{{ID: "reader", Scope: identity.ScopeStore, Permissions: []string{"orders.read"}}},
			Grants: []identity.RoleGrant{{RoleID: "reader", UserID: h.ops.ID, StoreID: "store1"}},
		}
		w.StoreMemberships = []identity.StoreMembership{{UserID: h.ops.ID, StoreID: "store1"}}
		w.Commerce.Integrations = &commerce.Integrations{StoreOrderAlerts: map[string]commerce.StoreOrderAlertSettings{
			"store1": {Version: 1, Recipients: []commerce.StoreOrderAlertRecipient{legacy}},
		}}
		base := commerce.Message{PurchaseNumber: 901, Status: "pending", Text: "آزمایش", Recipient: "09000000002",
			RecipientUserID: h.ops.ID, StoreID: "store1", StoreOrderAlert: true, DueAt: h.clock.Now()}
		safir, payment, fallback := base, base, base
		safir.ID, safir.Event, safir.Channel = "old-safir", "order.accepted", commerce.OrderAlertBale
		payment.ID, payment.Event, payment.Channel, payment.StoreOrderAlert = "old-payment", "order.paid", commerce.OrderAlertSMS, false
		fallback.ID, fallback.Event, fallback.Channel, fallback.FallbackFromBale = "old-fallback", "order.accepted", commerce.OrderAlertSMS, true
		w.Commerce.Messages = []commerce.Message{safir, payment, fallback}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h.s.ConfigureSMS(backoffice.SMSRuntime{APIKey: "fixture", TemplateID: 31})
	if _, err := h.s.SaveOrderSMSTemplate(ctx, h.admin, backoffice.OrderSMSTemplateInput{
		Event: "seller.order.accepted", TemplateID: "34",
		Parameters: []commerce.OrderSMSParameter{{Name: "ORDERID", Field: "order_number"}, {Name: "STORE", Field: "store_name"}},
	}, h.key()); err != nil {
		t.Fatal(err)
	}
	h.add(t, h.buyer, "offer1", 1)
	p := h.accept(t, h.buyer, h.quote(t, h.buyer, "card-transfer"))
	var sent int
	if _, err := h.s.RunMessageWorkerOnce(ctx, messageSenderFunc(func(_ context.Context, m commerce.Message) backoffice.MessageResult {
		if m.StoreID != "" {
			if strconv.FormatInt(m.PurchaseNumber, 10) != p.Number || m.Event != "order.accepted" || m.Channel != commerce.OrderAlertSMS || m.RecipientUserID != h.ops.ID {
				t.Fatal("sent obsolete seller alert", m.ID)
			}
			if m.SMS == nil || m.SMS.Delivery == nil || m.SMS.Delivery.TemplateID != 34 {
				t.Fatal("seller template not used", m)
			}
			sent++
		}
		return backoffice.MessageResult{Outcome: "accepted"}
	})); err != nil {
		t.Fatal(err)
	}
	if sent != 1 {
		t.Fatal("legacy recipient did not get exactly one registration SMS", sent)
	}
}
