package backoffice

import (
	"context"
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func parsePackagingFee(value string) (commerce.Amount, error) {
	amount, err := commerce.ParseToman(normalizeDigits(strings.TrimSpace(value)))
	if err != nil {
		return 0, shippingInvalid("packaging_fee_toman", "مبلغ معتبر به تومان وارد کنید.")
	}
	return amount, nil
}

func storePackagingFee(w Workspace, storeID string) commerce.Amount {
	if fee := storeShippingPolicy(w, storeID).PackagingFee; fee != nil {
		return *fee
	}
	return preparationSettings(w).PackagingFee
}

func putStoreShippingPolicy(w *Workspace, p commerce.StoreShippingPolicy) {
	if w.Commerce == nil {
		w.Commerce = &commerce.State{Settings: commerce.DefaultSettings()}
	}
	c := w.Commerce
	index := slices.IndexFunc(c.StoreShipping, func(row commerce.StoreShippingPolicy) bool { return row.StoreID == p.StoreID })
	if index < 0 {
		c.StoreShipping = append(c.StoreShipping, p)
		return
	}
	c.StoreShipping[index] = p
}

func (s *Service) saveStorePackagingFee(ctx context.Context, a identity.User, in StoreShippingCommand, key string) (StoreShippingDirectory, error) {
	if in.PackagingFeeToman == nil || in.All || len(in.Stores) != 1 || in.Method != nil || in.MethodID != "" || in.BaseVersion != 0 {
		return StoreShippingDirectory{}, ErrInvalid
	}
	target := in.Stores[0]
	if target.ID == "" || target.Version < 0 {
		return StoreShippingDirectory{}, ErrInvalid
	}
	var amount *commerce.Amount
	display := "inherit"
	if value := strings.TrimSpace(*in.PackagingFeeToman); value != "" {
		fee, err := parsePackagingFee(value)
		if err != nil {
			return StoreShippingDirectory{}, err
		}
		amount = &fee
		display = commerce.Toman(fee)
	}
	err := s.updateWithoutBannerMedia(ctx, func(w *Workspace) error {
		actor, err := catalogActor(*w, a)
		if err != nil {
			return err
		}
		if !storeShippingAllowed(*w, actor, target.ID, StoresShippingWrite) {
			return ErrForbidden
		}
		if _, err = storeByID(w, target.ID); err != nil {
			return err
		}
		const action = "stores.shipping.packaging-fee"
		fingerprint := axisHash(in)
		for _, event := range w.Audit {
			if event.ID != key {
				continue
			}
			if event.Actor != actor.ID || event.Action != action || event.Fingerprint != fingerprint {
				return ErrConflict
			}
			return nil
		}
		p := storeShippingPolicy(*w, target.ID)
		if p.Version != target.Version {
			return ErrConflict
		}
		before := "inherit"
		if p.PackagingFee != nil {
			before = commerce.Toman(*p.PackagingFee)
		}
		if before == display {
			return nil
		}
		p.PackagingFee = amount
		p.Version++
		putStoreShippingPolicy(w, p)
		w.Audit = append(w.Audit, Audit{ID: key, Actor: actor.ID, Action: action, Target: target.ID, Fingerprint: fingerprint, At: s.clock.Now(), Before: map[string]string{"packaging_fee_toman": before}, After: map[string]string{"packaging_fee_toman": display}})
		return nil
	})
	if err != nil {
		return StoreShippingDirectory{}, err
	}
	return s.ReadStoreShipping(ctx, a)
}
