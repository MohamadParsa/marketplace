package backoffice

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const defaultSalesMessage = "امکان ثبت سفارش و پرداخت موقتاً محدود شده است؛ لطفاً بعداً دوباره مراجعه کنید."

type SalesRestrictionError struct{ Message string }

func (e *SalesRestrictionError) Error() string { return "sales_restricted" }

type PurchaseAccess struct {
	Allowed bool   `json:"allowed"`
	Message string `json:"message"`
}
type PurchasePolicyRole struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type PurchasePolicyView struct {
	commerce.PurchasePolicy
	RoleOptions []PurchasePolicyRole `json:"role_options"`
}

func currentPurchasePolicy(w Workspace) commerce.PurchasePolicy {
	if w.Commerce == nil || w.Commerce.PurchasePolicy == nil {
		return commerce.PurchasePolicy{Mode: "open", Roles: []string{}, Message: defaultSalesMessage}
	}
	v := *w.Commerce.PurchasePolicy
	if v.Mode == "" {
		v.Mode = "open"
	}
	if strings.TrimSpace(v.Message) == "" {
		v.Message = defaultSalesMessage
	}
	v.Roles = append([]string{}, v.Roles...)
	return v
}
func purchasePolicyRoles(w Workspace) []PurchasePolicyRole {
	out := []PurchasePolicyRole{{"super-admin", "ادمین"}, {"seller", "عضو فروشگاه فعال"}, {"operations", "عملیات"}, {"support", "پشتیبانی"}, {"finance", "مالی"}, {"viewer", "مشاهده‌گر"}}
	if w.Access != nil {
		for _, r := range w.Access.Roles {
			found := false
			for _, option := range out {
				if option.ID == r.ID {
					found = true
				}
			}
			if !found {
				out = append(out, PurchasePolicyRole{r.ID, r.Name})
			}
		}
	}
	return out
}
func livePolicyStore(w Workspace, user, store string) bool {
	active := false
	for _, s := range w.Stores {
		if s.ID == store && s.Active {
			active = true
		}
	}
	if !active {
		return false
	}
	for _, m := range w.StoreMemberships {
		if m.UserID == user && m.StoreID == store {
			return true
		}
	}
	return false
}
func purchaseAccess(w Workspace, user string) PurchaseAccess {
	p := currentPurchasePolicy(w)
	result := PurchaseAccess{Allowed: p.Mode == "open", Message: p.Message}
	if result.Allowed {
		result.Message = ""
		return result
	}
	if p.Mode != "roles" {
		return result
	}
	for _, u := range w.Users {
		if u.ID != user || !u.Active {
			continue
		}
		for _, role := range p.Roles {
			if role == string(u.Role) && u.Role != "" && !u.SellerOnly {
				result.Allowed = true
			}
			if role == "seller" {
				for _, m := range w.StoreMemberships {
					if m.UserID == user && livePolicyStore(w, user, m.StoreID) {
						result.Allowed = true
					}
				}
			}
			if w.Access != nil {
				for _, g := range w.Access.Grants {
					if g.UserID != user || g.RoleID != role {
						continue
					}
					for _, definition := range w.Access.Roles {
						if definition.ID == role && (definition.Scope == identity.ScopeGlobal && g.StoreID == "" && !u.SellerOnly || definition.Scope == identity.ScopeStore && livePolicyStore(w, user, g.StoreID)) {
							result.Allowed = true
						}
					}
				}
			}
		}
	}
	if result.Allowed {
		result.Message = ""
	}
	return result
}
func requirePurchaseAccess(w Workspace, user string) error {
	v := purchaseAccess(w, user)
	if !v.Allowed {
		return &SalesRestrictionError{Message: v.Message}
	}
	return nil
}
func (s *Service) ReadPurchaseAccess(ctx context.Context, user string) (PurchaseAccess, error) {
	var w Workspace
	var e error
	if repo, ok := s.repository.(interface {
		PurchaseAccessSnapshot(context.Context, string) (Workspace, error)
	}); ok {
		w, e = repo.PurchaseAccessSnapshot(ctx, user)
	} else {
		w, e = s.repository.Snapshot(ctx)
	}
	if e != nil {
		return PurchaseAccess{}, e
	}
	return purchaseAccess(w, user), nil
}
func purchasePolicyAdmin(w Workspace, a identity.User) error {
	if a.Surface != identity.SurfaceBackoffice {
		return ErrForbidden
	}
	a, e := currentActor(w, a)
	if e != nil || a.Role != identity.RoleSuperAdmin {
		return ErrForbidden
	}
	return nil
}
func (s *Service) ReadPurchasePolicy(ctx context.Context, a identity.User) (PurchasePolicyView, error) {
	w, e := s.repository.Snapshot(ctx)
	if e != nil {
		return PurchasePolicyView{}, e
	}
	if e = purchasePolicyAdmin(w, a); e != nil {
		return PurchasePolicyView{}, e
	}
	return PurchasePolicyView{currentPurchasePolicy(w), purchasePolicyRoles(w)}, nil
}
func (s *Service) SavePurchasePolicy(ctx context.Context, a identity.User, in commerce.PurchasePolicy, key string) (json.RawMessage, error) {
	return s.mutateCommerce(ctx, "purchase-policy:"+a.ID, key, in, func(w Workspace) error { return purchasePolicyAdmin(w, a) }, func(w *Workspace, id string, now time.Time) (any, error) {
		previous := currentPurchasePolicy(*w)
		if in.Version != previous.Version {
			return nil, ErrConflict
		}
		if !slices.Contains([]string{"open", "closed", "roles"}, in.Mode) || !textBound(in.Message, 500) {
			return nil, ErrInvalid
		}
		in.Message = strings.TrimSpace(in.Message)
		if in.Message == "" {
			in.Message = defaultSalesMessage
		}
		roles := []string{}
		options := purchasePolicyRoles(*w)
		for _, role := range in.Roles {
			known := false
			for _, option := range options {
				if option.ID == role {
					known = true
				}
			}
			if !known || slices.Contains(roles, role) {
				return nil, ErrInvalid
			}
			roles = append(roles, role)
		}
		if in.Mode == "roles" && len(roles) == 0 {
			return nil, ErrInvalid
		}
		if in.Mode != "roles" {
			roles = []string{}
		}
		in.Roles = roles
		in.Version = previous.Version + 1
		commerceState(w).PurchasePolicy = &in
		w.Audit = append(w.Audit, Audit{ID: id, Actor: a.ID, Action: "commerce.purchase-policy", Reason: in.Mode, At: now})
		return PurchasePolicyView{in, options}, nil
	})
}
