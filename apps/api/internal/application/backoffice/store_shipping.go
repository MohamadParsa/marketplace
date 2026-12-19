package backoffice

import (
	"context"
	"reflect"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const StoresShippingRead = "stores.shipping.read"
const StoresShippingWrite = "stores.shipping.write"
const StoresShippingReview = "stores.shipping.review"

type StoreShippingTarget struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}
type StoreShippingMethodChange struct {
	MethodID    string `json:"method_id"`
	BaseVersion int    `json:"base_version"`
	Enabled     *bool  `json:"enabled"`
}
type StoreShippingCommand struct {
	PackagingFeeToman *string                     `json:"packaging_fee_toman,omitempty"`
	Action            string                      `json:"action"`
	MethodID          string                      `json:"method_id"`
	BaseVersion       int                         `json:"base_version"`
	All               bool                        `json:"all"`
	Stores            []StoreShippingTarget       `json:"stores"`
	Method            *ShippingMethodInput        `json:"method,omitempty"`
	Reason            string                      `json:"reason"`
	MethodChanges     []StoreShippingMethodChange `json:"method_changes,omitempty"`
}
type StoreShippingRevisionView struct {
	Number int                 `json:"number"`
	Status string              `json:"status"`
	Base   ShippingMethodInput `json:"base"`
	Method ShippingMethodInput `json:"method"`
	Reason string              `json:"reason"`
	At     string              `json:"at"`
}
type StoreShippingMethodView struct {
	EffectiveSource   string                      `json:"effective_source"`
	UnavailableReason string                      `json:"unavailable_reason,omitempty"`
	Base              ShippingMethodInput         `json:"base"`
	Enabled           bool                        `json:"enabled"`
	Mode              string                      `json:"mode"`
	Effective         *ShippingMethodInput        `json:"effective,omitempty"`
	Live              *StoreShippingRevisionView  `json:"live,omitempty"`
	Draft             *StoreShippingRevisionView  `json:"draft,omitempty"`
	History           []StoreShippingRevisionView `json:"history"`
	BaseChanged       bool                        `json:"base_changed"`
}
type StoreShippingView struct {
	PackagingFeeToman *string                   `json:"packaging_fee_toman,omitempty"`
	ID                string                    `json:"id"`
	Name              string                    `json:"name"`
	Version           int                       `json:"version"`
	CanWrite          bool                      `json:"can_write"`
	CanReview         bool                      `json:"can_review"`
	Methods           []StoreShippingMethodView `json:"methods"`
}
type StoreShippingDirectory struct {
	PackagingFeeToman string              `json:"packaging_fee_toman"`
	Stores            []StoreShippingView `json:"stores"`
	Geography         []commerce.Province `json:"geography"`
}

func storeShippingPolicy(w Workspace, id string) commerce.StoreShippingPolicy {
	if w.Commerce != nil {
		for _, p := range w.Commerce.StoreShipping {
			if p.StoreID == id {
				return p
			}
		}
	}
	return commerce.StoreShippingPolicy{StoreID: id, Bindings: []commerce.StoreShippingBinding{}}
}
func storeShippingBinding(p commerce.StoreShippingPolicy, methodID string) commerce.StoreShippingBinding {
	for _, b := range p.Bindings {
		if b.MethodID == methodID {
			return b
		}
	}
	return commerce.StoreShippingBinding{MethodID: methodID, Enabled: true, Mode: "public", History: []commerce.StoreShippingRevision{}}
}
func storeShippingAllowed(w Workspace, actor identity.User, id, permission string) bool {
	if actor.Surface == identity.SurfaceBackoffice {
		return allowsAction(actor, StoresRead) && allowsAction(actor, StoresShippingRead) && allowsAction(actor, permission)
	}
	if actor.Surface != identity.SurfaceSeller || permission == StoresShippingReview || w.Access == nil {
		return false
	}
	return identity.AllowsStore(w.StoreMemberships, w.Access.Roles, w.Access.Grants, actor.ID, id, identity.StorePermission(StoresShippingRead)) && identity.AllowsStore(w.StoreMemberships, w.Access.Roles, w.Access.Grants, actor.ID, id, identity.StorePermission(permission))
}

// The current public policy remains an upper bound even after a custom approval.
func EffectiveStoreShipping(w Workspace, storeID string, base commerce.ShippingMethod) (commerce.ShippingMethod, bool) {
	b := storeShippingBinding(storeShippingPolicy(w, storeID), base.ID)
	if !allowsVitrineMethod(w.commerceVitrine.ShippingMethodIDs, base.ID) || !base.Active || !b.Enabled || !validDispatchPolicy(base.DispatchIdentifier) || len(base.StoreIDs) > 0 && !slices.Contains(base.StoreIDs, storeID) {
		return commerce.ShippingMethod{}, false
	}
	out := base
	if b.Mode == "custom" && b.Live != nil && b.Live.Status == "approved" {
		out = b.Live.Method
		if shippingMethodInput(out).CollectionMode != shippingMethodInput(base).CollectionMode {
			return out, false
		}
		out.StoreRevision = b.Live.Number
	}
	out.BaseVersion = base.Version
	out.DispatchIdentifier = base.DispatchIdentifier
	out.CollectionMode = shippingMethodInput(base).CollectionMode
	if out.CollectionMode == "collect" {
		out.Fee = 0
	}
	return out, true
}
func storeShippingEligible(w Workspace, base, method commerce.ShippingMethod, address commerce.Address, storeID string, lines []commerce.LineSnapshot) bool {
	return ShippingMethodEligible(w, base, address, storeID, lines) && ShippingMethodEligible(w, method, address, storeID, lines)
}
func shippingRevisionView(r *commerce.StoreShippingRevision) *StoreShippingRevisionView {
	if r == nil {
		return nil
	}
	return &StoreShippingRevisionView{Number: r.Number, Status: r.Status, Base: shippingMethodInput(r.Base), Method: shippingMethodInput(r.Method), Reason: r.Reason, At: r.At.Format("2006-01-02T15:04:05Z07:00")}
}
func (s *Service) ReadStoreShipping(ctx context.Context, a identity.User) (StoreShippingDirectory, error) {
	out := StoreShippingDirectory{Stores: []StoreShippingView{}, Geography: []commerce.Province{}}
	if a.Surface != identity.SurfaceBackoffice && a.Surface != identity.SurfaceSeller {
		return out, ErrForbidden
	}
	w, err := s.staffWorkspace(ctx, StaffStoreSettings)
	if err != nil {
		return out, err
	}
	actor, err := catalogActor(w, a)
	if err != nil {
		return out, err
	}
	if actor.Surface == identity.SurfaceBackoffice && !storeShippingAllowed(w, actor, "", StoresShippingRead) {
		return out, ErrForbidden
	}
	settings := preparationSettings(w)
	out.PackagingFeeToman = commerce.Toman(settings.PackagingFee)
	out.Geography = publicGeography(settings.Geography)
	for _, st := range w.Stores {
		if !storeShippingAllowed(w, actor, st.ID, StoresShippingRead) {
			continue
		}
		p := storeShippingPolicy(w, st.ID)
		row := StoreShippingView{ID: st.ID, Name: st.Name, Version: p.Version, CanWrite: storeShippingAllowed(w, actor, st.ID, StoresShippingWrite), CanReview: storeShippingAllowed(w, actor, st.ID, StoresShippingReview), Methods: []StoreShippingMethodView{}}
		if p.PackagingFee != nil {
			amount := commerce.Toman(*p.PackagingFee)
			row.PackagingFeeToman = &amount
		}
		for _, base := range settings.Shipping {
			b := storeShippingBinding(p, base.ID)
			v := StoreShippingMethodView{Base: shippingMethodInput(base), Enabled: b.Enabled, Mode: b.Mode, Live: shippingRevisionView(b.Live), Draft: shippingRevisionView(b.Draft), History: []StoreShippingRevisionView{}}
			if b.Draft != nil && b.Draft.Status != "approved" {
				v.BaseChanged = axisHash(b.Draft.Base) != axisHash(base)
			}
			for _, history := range b.History {
				v.History = append(v.History, *shippingRevisionView(&history))
			}
			if effective, ok := EffectiveStoreShipping(w, st.ID, base); ok {
				in := shippingMethodInput(effective)
				v.Effective = &in
				v.EffectiveSource = "public"
				if effective.StoreRevision > 0 {
					v.EffectiveSource = "custom"
				}
			} else {
				v.EffectiveSource = "unavailable"
				switch {
				case !base.Active:
					v.UnavailableReason = "روش عمومی غیرفعال است."
				case !b.Enabled:
					v.UnavailableReason = "این روش در فروشگاه غیرفعال شده است."
				case !validDispatchPolicy(base.DispatchIdentifier):
					v.UnavailableReason = "ادمین باید نوع شناسه ارسال روش عمومی را تکمیل کند."
				default:
					v.UnavailableReason = "روش خارج از محدوده مجاز است یا شرایط عمومی تغییر کرده و نیاز به بازبینی دارد."
				}
			}
			row.Methods = append(row.Methods, v)
		}
		out.Stores = append(out.Stores, row)
	}
	sort.Slice(out.Stores, func(i, j int) bool { return out.Stores[i].Name < out.Stores[j].Name })
	return out, nil
}

func normalizeStoreShipping(w Workspace, base commerce.ShippingMethod, in ShippingMethodInput) (commerce.ShippingMethod, error) {
	if !validDispatchPolicy(base.DispatchIdentifier) {
		return commerce.ShippingMethod{}, shippingInvalid("dispatch_identifier", "ابتدا ادمین نوع شناسه ارسال روش عمومی را تکمیل کند.")
	}
	if in.DispatchIdentifier != base.DispatchIdentifier {
		return commerce.ShippingMethod{}, shippingInvalid("dispatch_identifier", "نوع شناسه ارسال از روش عمومی ارث می‌رسد.")
	}
	if in.ID != base.ID || strings.TrimSpace(in.Name) != strings.TrimSpace(base.Name) || in.CollectionMode != shippingMethodInput(base).CollectionMode || !in.Active || len(in.StoreIDs) > 0 {
		return commerce.ShippingMethod{}, shippingInvalid("collection_mode", "نوع دریافت هزینه و هویت روش از عمومی ارث می‌رسند؛ تغییر آن‌ها مجاز نیست.")
	}
	in.Version = base.Version
	method, err := normalizeShippingMethod(w, in, true)
	if err != nil {
		return method, err
	}
	if !base.AllCities {
		ids, unresolved := shippingCityIDs(preparationSettings(w).Geography, base.Cities)
		ids = append(ids, base.CityIDs...)
		if method.AllCities || len(unresolved) > 0 {
			return method, shippingInvalid("city_ids", "پوشش اختصاصی باید محدودتر از روش عمومی باشد.")
		}
		for _, id := range method.CityIDs {
			if !slices.Contains(ids, id) {
				return method, shippingInvalid("city_ids", "شهر خارج از پوشش عمومی است.")
			}
		}
	}
	// Evaluate the entire known tree, including descendants and denied ancestors.
	for _, category := range w.Categories {
		if !category.Archived && ShippingAllowsCategory(w, method, category.ID) && !ShippingAllowsCategory(w, base, category.ID) {
			return method, shippingInvalid("allowed_categories", "پوشش دسته از سقف عمومی بیشتر است؛ ممنوعیت‌های عمومی را نیز حفظ کنید.")
		}
	}
	return method, nil
}

func (s *Service) SaveStoreShipping(ctx context.Context, a identity.User, in StoreShippingCommand, key string) (StoreShippingDirectory, error) {
	if a.Surface != identity.SurfaceBackoffice && a.Surface != identity.SurfaceSeller {
		return StoreShippingDirectory{}, ErrForbidden
	}
	if strings.TrimSpace(key) == "" || len(key) > 128 || len(in.Stores) == 0 || len(in.Stores) > 10000 || in.BaseVersion < 0 {
		return StoreShippingDirectory{}, ErrInvalid
	}
	if in.Action == "set-enabled" {
		if in.All || len(in.Stores) != 1 || in.MethodID != "" || in.BaseVersion != 0 || len(in.MethodChanges) == 0 || len(in.MethodChanges) > 1000 {
			return StoreShippingDirectory{}, ErrInvalid
		}
		slices.SortFunc(in.MethodChanges, func(a, b StoreShippingMethodChange) int { return strings.Compare(a.MethodID, b.MethodID) })
		for i, change := range in.MethodChanges {
			if change.MethodID == "" || change.Enabled == nil || change.BaseVersion < 0 || i > 0 && in.MethodChanges[i-1].MethodID == change.MethodID {
				return StoreShippingDirectory{}, ErrInvalid
			}
		}
	} else if len(in.MethodChanges) != 0 {
		return StoreShippingDirectory{}, ErrInvalid
	}
	if in.Action == "packaging-fee" {
		return s.saveStorePackagingFee(ctx, a, in, key)
	}
	if in.PackagingFeeToman != nil || !slices.Contains([]string{"public", "enable", "disable", "set-enabled", "draft", "submit", "approve", "reject"}, in.Action) {
		return StoreShippingDirectory{}, ErrInvalid
	}
	if (in.Action == "draft") != (in.Method != nil) {
		return StoreShippingDirectory{}, ErrInvalid
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if utf8.RuneCountInString(in.Reason) > 1000 || (in.Action == "approve" || in.Action == "reject") && in.Reason == "" {
		return StoreShippingDirectory{}, shippingInvalid("reason", "برای تصمیم بررسی دلیل بنویسید.")
	}
	sort.Slice(in.Stores, func(i, j int) bool { return in.Stores[i].ID < in.Stores[j].ID })
	for i, st := range in.Stores {
		if st.ID == "" || st.Version < 0 || i > 0 && in.Stores[i-1].ID == st.ID {
			return StoreShippingDirectory{}, ErrInvalid
		}
	}
	if in.All && (a.Surface != identity.SurfaceBackoffice || in.Action == "approve" || in.Action == "reject") {
		return StoreShippingDirectory{}, ErrForbidden
	}
	err := s.updateWithoutBannerMedia(ctx, func(w *Workspace) error {
		actor, err := catalogActor(*w, a)
		if err != nil {
			return err
		}
		permission := StoresShippingWrite
		if in.Action == "approve" || in.Action == "reject" {
			permission = StoresShippingReview
		}
		for _, st := range in.Stores {
			if !storeShippingAllowed(*w, actor, st.ID, permission) {
				return ErrForbidden
			}
			if _, err = storeByID(w, st.ID); err != nil {
				return err
			}
		}
		fingerprint := axisHash(in)
		for _, event := range w.Audit {
			if event.ID == key {
				if event.Actor != actor.ID || event.Action != "stores.shipping."+in.Action || event.Fingerprint != fingerprint {
					return ErrConflict
				}
				return nil
			}
		}
		if in.All && len(in.Stores) != len(w.Stores) {
			return ErrConflict
		}
		if in.Action == "set-enabled" {
			target := in.Stores[0]
			changed, err := updateStoreShippingSelection(w, target, in.MethodChanges)
			if err != nil || !changed {
				return err
			}
			w.Audit = append(w.Audit, Audit{ID: key, Actor: actor.ID, Action: "stores.shipping." + in.Action, Target: target.ID, Fingerprint: fingerprint, At: s.clock.Now()})
			return nil
		}
		var base commerce.ShippingMethod
		found := false
		for _, m := range preparationSettings(*w).Shipping {
			if m.ID == in.MethodID {
				base = m
				found = true
			}
		}
		if !found {
			return ErrNotFound
		}
		if in.Action != "disable" && in.Action != "reject" && (!base.Active || base.Version != in.BaseVersion) {
			return ErrConflict
		}
		var method commerce.ShippingMethod
		if in.Method != nil {
			method, err = normalizeStoreShipping(*w, base, *in.Method)
			if err != nil {
				return err
			}
		}
		for _, st := range in.Stores {
			if len(base.StoreIDs) > 0 && !slices.Contains(base.StoreIDs, st.ID) && in.Action != "disable" && in.Action != "reject" {
				return ErrForbidden
			}
			p := storeShippingPolicy(*w, st.ID)
			if p.Version != st.Version {
				return ErrConflict
			}
			b := storeShippingBinding(p, base.ID)
			switch in.Action {
			case "public":
				b.Enabled = true
				b.Mode = "public"
				if b.Draft != nil {
					previous := *b.Draft
					previous.Status = "withdrawn"
					previous.Actor = actor.ID
					previous.At = s.clock.Now()
					b.History = append(b.History, previous)
					b.Draft = nil
				}
			case "disable":
				b.Enabled = false
			case "enable":
				b.Enabled = true
			case "draft":
				number := 1
				for _, r := range b.History {
					number = max(number, r.Number+1)
				}
				if b.Draft != nil {
					number = max(number, b.Draft.Number+1)
					b.History = append(b.History, *b.Draft)
				}
				if b.Live != nil {
					number = max(number, b.Live.Number+1)
				}
				b.Draft = &commerce.StoreShippingRevision{Number: number, Status: "draft", Base: base, Method: method, Actor: actor.ID, At: s.clock.Now()}
			case "submit", "approve", "reject":
				if b.Draft == nil {
					return ErrConflict
				}
				r := *b.Draft
				if in.Action == "submit" && r.Status != "draft" || in.Action != "submit" && r.Status != "submitted" {
					return ErrConflict
				}
				if in.Action != "reject" {
					if !reflect.DeepEqual(r.Base, base) {
						return ErrConflict
					}
					if _, err := normalizeStoreShipping(*w, base, shippingMethodInput(r.Method)); err != nil {
						return err
					}
				}
				r.Status = map[string]string{"submit": "submitted", "approve": "approved", "reject": "rejected"}[in.Action]
				r.Reason = in.Reason
				r.Actor = actor.ID
				r.At = s.clock.Now()
				b.Draft = &r
				b.History = append(b.History, r)
				if in.Action == "approve" {
					live := r
					b.Live = &live
					b.Mode = "custom"
				}
			}
			if len(b.History) > 2000 {
				return ErrInvalid
			}
			index := slices.IndexFunc(p.Bindings, func(v commerce.StoreShippingBinding) bool { return v.MethodID == base.ID })
			if index < 0 {
				p.Bindings = append(p.Bindings, b)
			} else {
				p.Bindings[index] = b
			}
			p.Version++
			putStoreShippingPolicy(w, p)
		}
		w.Audit = append(w.Audit, Audit{ID: key, Actor: actor.ID, Action: "stores.shipping." + in.Action, Target: in.MethodID, Fingerprint: fingerprint, Reason: in.Reason, At: s.clock.Now()})
		return nil
	})
	if err != nil {
		return StoreShippingDirectory{}, err
	}
	return s.ReadStoreShipping(ctx, a)
}

func updateStoreShippingSelection(w *Workspace, target StoreShippingTarget, changes []StoreShippingMethodChange) (bool, error) {
	policy := storeShippingPolicy(*w, target.ID)
	if policy.Version != target.Version {
		return false, ErrConflict
	}
	methods := make(map[string]commerce.ShippingMethod)
	for _, method := range preparationSettings(*w).Shipping {
		methods[method.ID] = method
	}
	changed := false
	// Copy the bindings so a validation error leaves the existing policy intact.
	policy.Bindings = slices.Clone(policy.Bindings)
	for _, change := range changes {
		method, found := methods[change.MethodID]
		if !found || !method.Active || method.Version != change.BaseVersion {
			return false, ErrConflict
		}
		if *change.Enabled && len(method.StoreIDs) > 0 && !slices.Contains(method.StoreIDs, target.ID) {
			return false, ErrForbidden
		}
		binding := storeShippingBinding(policy, change.MethodID)
		if binding.Enabled == *change.Enabled {
			continue
		}
		binding.Enabled = *change.Enabled
		index := slices.IndexFunc(policy.Bindings, func(b commerce.StoreShippingBinding) bool { return b.MethodID == binding.MethodID })
		if index < 0 {
			policy.Bindings = append(policy.Bindings, binding)
		} else {
			policy.Bindings[index] = binding
		}
		changed = true
	}
	if changed {
		policy.Version++
		putStoreShippingPolicy(w, policy)
	}
	return changed, nil
}
