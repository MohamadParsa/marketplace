package backoffice

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

// RunPaymentRefundInquiry only reads results of already submitted requests.
// A second API replica may see the same result, but settlement is conditional
// on the refund still being pending in the repository transaction.
func (s *Service) RunPaymentRefundInquiry(ctx context.Context, cursor string) (string, error) {
	const limit = 4
	var w Workspace
	var keys []commerce.PaymentRefundKey
	var err error
	if repo, ok := s.repository.(interface {
		PendingPaymentRefunds(context.Context, string, int) ([]commerce.PaymentRefundKey, error)
	}); ok {
		keys, err = repo.PendingPaymentRefunds(ctx, cursor, limit)
		if err != nil || len(keys) == 0 {
			return "", err
		}
		w, err = s.snapshotWithoutBannerMedia(ctx)
	} else {
		w, err = s.snapshotWithoutBannerMedia(ctx)
		if err == nil && w.Commerce != nil {
			for _, f := range w.Commerce.PaymentRefunds {
				if f.Status == "pending" && f.ID > cursor {
					keys = append(keys, commerce.PaymentRefundKey{ID: f.ID, PurchaseID: f.PurchaseID})
				}
			}
			slices.SortFunc(keys, func(a, b commerce.PaymentRefundKey) int { return strings.Compare(a.ID, b.ID) })
			keys = keys[:min(limit, len(keys))]
		}
	}
	if err != nil || len(keys) == 0 {
		return "", err
	}
	var result error
	for _, key := range keys {
		if ctx.Err() != nil {
			return cursor, errors.Join(result, ctx.Err())
		}
		_, err := s.reconcilePaymentRefund(ctx, w, key.PurchaseID, key.ID, false)
		result = errors.Join(result, err)
		cursor = key.ID
	}
	if len(keys) < limit {
		cursor = ""
	}
	return cursor, result
}
