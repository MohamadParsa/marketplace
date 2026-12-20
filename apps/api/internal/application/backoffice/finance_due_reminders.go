package backoffice

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"
)

func (s *Service) QueueFinanceDueReminders(ctx context.Context) error {
	if repo, ok := s.repository.(interface {
		BaleEventConfigured(context.Context, string) (bool, error)
	}); ok {
		enabled, err := repo.BaleEventConfigured(ctx, BaleSettlementDue)
		if err != nil || !enabled {
			return err
		}
	}
	location, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		return err
	}
	now := s.clock.Now()
	err = s.updateWithoutBannerMedia(ctx, func(w *Workspace) error {
		if !enqueueFinanceDueReminders(w, now, now.In(location).Format(time.DateOnly)) {
			return errMessageWorkerIdle
		}
		return nil
	})
	if errors.Is(err, errMessageWorkerIdle) {
		return nil
	}
	return err
}

func enqueueFinanceDueReminders(w *Workspace, now time.Time, localDay string) bool {
	if !baleEventEnabled(w, BaleSettlementDue) || w.Commerce.Integrations.Bale.EncryptedToken == "" {
		return false
	}
	asOf := now.Add(time.Nanosecond)
	index := newFinanceOrderIndex(*w, asOf)
	var balances []FinanceOrderBalance
	for _, order := range w.Orders {
		if order.Status == "superseded" || index.purchaseForOrder(order).ConfirmedAt == nil {
			continue
		}
		for _, item := range order.Items {
			balances = append(balances, buildFinanceOrderBalance(*w, index, order, item, asOf))
		}
	}
	before := len(w.Commerce.Messages)
	for _, store := range reportFinanceStoreBalances(*w, balances, nil, now) {
		if store.Ready <= 0 {
			continue
		}
		name := store.StoreName
		if name == "" {
			name = store.StoreID
		}
		message := fmt.Sprintf("موعد تسویهٔ فروشنده\nفروشگاه: %s\nماندهٔ قابل تسویه: %d ریال", name, store.Ready)
		enqueueBaleNotice(w, BaleSettlementDue+":"+store.StoreID+":"+localDay, BaleSettlementDue, message,
			"/seller-settlements?store="+url.QueryEscape(store.StoreID), 0, now)
	}
	return len(w.Commerce.Messages) > before
}
