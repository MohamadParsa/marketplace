package backoffice

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"time"
)

type CartOwner struct {
	VitrineID  string
	Actor      identity.User
	GuestToken string
}
type cartStateLockKey struct{}

func withCartStateLock(ctx context.Context) context.Context {
	return context.WithValue(ctx, cartStateLockKey{}, true)
}

func NeedsCartStateLock(ctx context.Context) bool {
	locked, _ := ctx.Value(cartStateLockKey{}).(bool)
	return locked
}

type CartSelection struct {
	VitrineID                     string
	UserID, GuestHash, Scope, Key string
	OfferIDs                      []string
	Now                           time.Time
	CreateGuest                   bool
}

func (s *Service) cartSelection(owner CartOwner) CartSelection {
	q := CartSelection{VitrineID: owner.VitrineID, UserID: owner.Actor.ID, Now: s.clock.Now()}
	if q.UserID == "" && len(owner.GuestToken) >= 32 && len(owner.GuestToken) <= 128 {
		q.GuestHash = hashToken(owner.GuestToken)
	}
	return q
}

type InitialGuestCartInput struct {
	OfferID string `json:"offer_id"`
	Token   string `json:"cart_token"`
}
type CartMutation struct {
	ReviewVariantVersion *int   `json:"review_variant_version,omitempty"`
	OfferID              string `json:"offer_id"`
	NewOfferID           string `json:"new_offer_id,omitempty"`
	Quantity             int    `json:"quantity"`
	Version              int    `json:"version"`
	Action               string `json:"action"`
}
type CartItemView struct {
	Cancellation         *catalog.CancellationSnapshot `json:"cancellation,omitempty"`
	Inactive             bool                          `json:"inactive,omitempty"`
	Restricted           bool                          `json:"restricted,omitempty"`
	ReviewRequired       bool                          `json:"review_required,omitempty"`
	PreviousVariantLabel string                        `json:"previous_variant_label,omitempty"`
	VariantVersion       int                           `json:"variant_version,omitempty"`
	ProductURL           string                        `json:"product_url"`
	ProductID            string                        `json:"product_id"`
	VariantID            string                        `json:"variant_id"`
	OfferID              string                        `json:"offer_id"`
	StoreID              string                        `json:"store_id"`
	StoreName            string                        `json:"store_name"`
	Name                 string                        `json:"name"`
	CategoryName         string                        `json:"category_name,omitempty"`
	VariantLabel         string                        `json:"variant_label"`
	actualVariantLabel   string
	hasWarranty          bool
	ImageURL             string `json:"image_url"`
	Quantity             int    `json:"quantity"`
	UnitPriceToman       string `json:"unit_price_toman"`
	PreviousPriceToman   string `json:"previous_price_toman"`
	TotalToman           string `json:"total_toman"`
	Available            bool   `json:"available"`
	PriceChanged         bool   `json:"price_changed"`
	LeadDayBasis         string `json:"lead_day_basis"`
	LeadDays             int    `json:"lead_days"`
}
type CartView struct {
	ID            string         `json:"id"`
	Version       int            `json:"version"`
	Items         []CartItemView `json:"items"`
	SubtotalToman string         `json:"subtotal_toman"`
	ItemCount     int            `json:"item_count"`
	CanCheckout   bool           `json:"can_checkout"`
	Currency      string         `json:"currency"`
}

func cartIndex(c *commerce.State, o CartOwner) int {
	for i, v := range c.Carts {
		if v.MergedInto != "" || v.VitrineID != o.VitrineID {
			continue
		}
		if o.Actor.ID != "" && v.UserID == o.Actor.ID {
			return i
		}
		if o.Actor.ID == "" && o.GuestToken != "" && v.GuestHash == hashToken(o.GuestToken) {
			return i
		}
	}
	return -1
}
func cartGuard(w Workspace, o CartOwner) error {
	if o.Actor.ID != "" {
		return customerActor(w, o.Actor)
	}
	if len(o.GuestToken) < 32 || len(o.GuestToken) > 128 || w.Commerce == nil || cartIndex(w.Commerce, o) < 0 {
		return ErrForbidden
	}
	return nil
}
func cartScope(o CartOwner) string {
	if o.Actor.ID != "" {
		return vitrineOperation("cart:user:"+o.Actor.ID, o.VitrineID)
	}
	return vitrineOperation("cart:guest:"+hashToken(o.GuestToken), o.VitrineID)
}
func findOffer(w Workspace, id string) (catalog.Offer, error) {
	for _, o := range w.Offers {
		if o.ID == id {
			return o, nil
		}
	}
	return catalog.Offer{}, ErrNotFound
}
func cartItem(w Workspace, l commerce.CartLine) (CartItemView, error) {
	o, e := findOffer(w, l.OfferID)
	if e != nil {
		return CartItemView{OfferID: l.OfferID, Quantity: l.Quantity, Name: "کالای در دسترس نیست"}, e
	}
	if !vitrineAllowsOffer(w, w.commerceVitrine, o) {
		return CartItemView{OfferID: l.OfferID, Quantity: l.Quantity, Name: "کالای در دسترس نیست"}, ErrNotFound
	}
	p, e := publicProduct(w, o.ProductID)
	if e != nil {
		return CartItemView{ProductID: o.ProductID, VariantID: o.VariantID, OfferID: o.ID, StoreID: o.StoreID, Quantity: l.Quantity, Name: "کالای در دسترس نیست"}, e
	}
	o, _ = effectiveGoldOffer(w, p.CategoryID, o)
	if o.Price <= 0 && (o.Gold != nil || goldPolicyFor(w, p.CategoryID, o.StoreID).Mode == goldFormula) {
		return CartItemView{OfferID: o.ID, ProductID: p.ID, ProductURL: ProductURL(p), VariantID: o.VariantID, StoreID: o.StoreID, Name: p.Name, Quantity: l.Quantity}, nil
	}
	d, e := BuildProductDetail(w, p.ID, o.VariantID, o.ID)
	if e != nil {
		return CartItemView{ProductID: p.ID, VariantID: o.VariantID, OfferID: o.ID, Quantity: l.Quantity, Name: p.Name}, e
	}
	var ov *PublicProductOffer
	for i := range d.Offers {
		if d.Offers[i].ID == o.ID {
			ov = &d.Offers[i]
		}
	}
	if ov == nil {
		return CartItemView{}, ErrNotFound
	}
	v := CartItemView{Inactive: !p.IsActive(), Restricted: ov.Restricted, ProductURL: ProductURL(p), ProductID: p.ID, VariantID: o.VariantID, OfferID: o.ID, StoreID: o.StoreID, StoreName: ov.StoreName, Name: p.Name, Quantity: l.Quantity, Available: o.Stock-o.Reserved >= l.Quantity && ov.Available, LeadDayBasis: ov.LeadDayBasis, LeadDays: ov.LeadDays, PreviousPriceToman: commerce.Toman(l.SeenPrice), PriceChanged: l.SeenPrice != commerce.Amount(o.Price)}
	v.CategoryName = d.Category.Name
	v.Cancellation = offerCancellation(w, p.ID, o.VariantID)
	for _, variant := range d.Variants {
		if variant.ID == o.VariantID {
			v.actualVariantLabel, v.VariantLabel, v.hasWarranty = variantLabels(w, variant.Values)
			for _, raw := range w.Variants {
				if raw.ID == o.VariantID {
					v.VariantVersion = raw.Version
					break
				}
			}
			v.ReviewRequired = l.ReviewRequired
			if l.PreviousVariantLabel != "" {
				v.PreviousVariantLabel = historicalCustomerLabel(definitions(w), l.PreviousVariantLabel)
			}
		}
	}
	if len(d.Gallery) > 0 {
		v.ImageURL = d.Gallery[0]
	}
	if !p.IsActive() {
		v.PreviousPriceToman = ""
		v.PriceChanged = false
		return v, nil
	}
	v.UnitPriceToman = commerce.Toman(commerce.Amount(o.Price))
	total, e := commerce.Multiply(commerce.Amount(o.Price), l.Quantity)
	if e != nil {
		return v, ErrInvalid
	}
	v.TotalToman = commerce.Toman(total)
	return v, nil
}
func buildCart(w Workspace, c commerce.Cart) CartView {
	v := CartView{ID: c.ID, Version: c.Version, Items: []CartItemView{}, CanCheckout: len(c.Lines) > 0, Currency: "toman"}
	var subtotal commerce.Amount
	for _, l := range c.Lines {
		item, e := cartItem(w, l)
		if e != nil || !item.Available || item.ReviewRequired {
			v.CanCheckout = false
		}
		v.Items = append(v.Items, item)
		v.ItemCount += l.Quantity
		if item.TotalToman != "" {
			t, _ := commerce.ParseToman(item.TotalToman)
			next, e := commerce.Add(subtotal, t)
			if e != nil {
				v.CanCheckout = false
			} else {
				subtotal = next
			}
		}
	}
	v.SubtotalToman = commerce.Toman(subtotal)
	return v
}
func (s *Service) CreateGuestCart(ctx context.Context) (map[string]any, error) {
	token, e := s.identifiers.Token()
	if e != nil {
		return nil, e
	}
	id, e := s.identifiers.Token()
	if e != nil {
		return nil, e
	}
	cart := commerce.Cart{ID: id, VitrineID: VitrineFromContext(ctx).ID, GuestHash: hashToken(token), Version: 1, Lines: []commerce.CartLine{}, UpdatedAt: s.clock.Now()}
	result := map[string]any{"cart_token": token, "cart": buildCart(Workspace{}, cart)}
	if repo, ok := s.repository.(interface {
		InsertGuestCart(context.Context, commerce.Cart) (bool, error)
	}); ok {
		if inserted, err := repo.InsertGuestCart(ctx, cart); inserted || err != nil {
			return result, err
		}
	}
	e = s.repository.Update(withCartStateLock(ctx), func(w *Workspace) error {
		c := w.Commerce
		if c == nil {
			c = commerceState(w)
		}
		if len(c.Carts) > 10000 {
			return ErrConflict
		}
		c.Carts = append(c.Carts, cart)
		return nil
	})
	return result, e
}

func (s *Service) CreateFilledGuestCart(ctx context.Context, in InitialGuestCartInput, key string) (json.RawMessage, error) {
	raw, err := hex.DecodeString(in.Token)
	if err != nil || len(raw) != 32 || hex.EncodeToString(raw) != in.Token || in.OfferID == "" || len(in.OfferID) > 128 {
		return nil, ErrInvalid
	}
	site := VitrineFromContext(ctx)
	owner := CartOwner{GuestToken: in.Token, VitrineID: site.ID}
	q := s.cartSelection(owner)
	q.Scope, q.Key = cartScope(owner), key
	q.OfferIDs = []string{in.OfferID}
	q.CreateGuest = true
	// Scope contains the hashed credential. The raw credential is never persisted.
	input := struct{ OfferID string }{in.OfferID}
	return s.mutateCommerceWorkspace(ctx, q.Scope, key, input, func(Workspace) error { return nil }, func(w *Workspace, id string, now time.Time) (any, error) {
		c := w.Commerce
		for _, existing := range c.Carts {
			if existing.GuestHash == q.GuestHash {
				return nil, ErrConflict
			}
		}
		if len(c.Carts) > 10000 {
			return nil, ErrConflict
		}
		c.Carts = append(c.Carts, commerce.Cart{ID: id, VitrineID: site.ID, GuestHash: q.GuestHash, Version: 1, Lines: []commerce.CartLine{}, UpdatedAt: now})
		w.commerceVitrine = site
		return applyCartMutation(w, owner, CartMutation{Action: "add", OfferID: in.OfferID, Quantity: 1, Version: 1}, now)
	}, &q)
}

func (s *Service) ReadCart(ctx context.Context, o CartOwner) (CartView, error) {
	site := VitrineFromContext(ctx)
	o.VitrineID = site.ID
	if repo, ok := s.repository.(interface {
		CartSnapshot(context.Context, CartSelection) (Workspace, bool, error)
	}); ok {
		w, available, err := repo.CartSnapshot(ctx, s.cartSelection(o))
		if err != nil {
			return CartView{}, err
		}
		if available {
			w.goldAt = s.clock.Now()
			w.commerceVitrine = site
			if err := cartGuard(w, o); err != nil {
				return CartView{}, err
			}
			if i := cartIndex(w.Commerce, o); i >= 0 {
				return buildCart(w, w.Commerce.Carts[i]), nil
			}
		}
	}
	w, cart, err := s.readCart(ctx, o)
	if err != nil {
		return CartView{}, err
	}
	w.goldAt = s.clock.Now()
	w.commerceVitrine = site
	return buildCart(w, cart), nil
}

func (s *Service) readCart(ctx context.Context, o CartOwner) (Workspace, commerce.Cart, error) {
	o.VitrineID = VitrineFromContext(ctx).ID
	w, e := s.repository.Snapshot(ctx)
	if e != nil {
		return Workspace{}, commerce.Cart{}, e
	}
	if o.Actor.ID != "" {
		if e = customerActor(w, o.Actor); e != nil {
			return Workspace{}, commerce.Cart{}, e
		}
	} else if e = cartGuard(w, o); e != nil {
		return Workspace{}, commerce.Cart{}, e
	}
	changed := expireCommerce(&w, s.clock.Now())
	c := commerceState(&w)
	if changed || o.Actor.ID != "" && cartIndex(c, o) < 0 {
		e = s.repository.Update(withCartStateLock(ctx), func(w *Workspace) error {
			if o.Actor.ID != "" {
				if e := customerActor(*w, o.Actor); e != nil {
					return e
				}
			} else if e := cartGuard(*w, o); e != nil {
				return e
			}
			expireCommerce(w, s.clock.Now())
			c := w.Commerce
			if c == nil {
				c = commerceState(w)
			}
			if cartIndex(c, o) < 0 {
				if o.Actor.ID == "" {
					return ErrForbidden
				}
				id, e := s.identifiers.Token()
				if e != nil {
					return e
				}
				c.Carts = append(c.Carts, commerce.Cart{ID: id, VitrineID: o.VitrineID, UserID: o.Actor.ID, Version: 1, Lines: []commerce.CartLine{}, UpdatedAt: s.clock.Now()})
			}
			return nil
		})
		if e != nil {
			return Workspace{}, commerce.Cart{}, e
		}
		w, e = s.repository.Snapshot(ctx)
		if e != nil {
			return Workspace{}, commerce.Cart{}, e
		}
	}
	if e = cartGuard(w, o); e != nil {
		return Workspace{}, commerce.Cart{}, e
	}
	i := cartIndex(w.Commerce, o)
	if i < 0 {
		return Workspace{}, commerce.Cart{}, ErrNotFound
	}
	return w, w.Commerce.Carts[i], nil
}
func (s *Service) MutateCart(ctx context.Context, o CartOwner, in CartMutation, key string) (json.RawMessage, error) {
	site := VitrineFromContext(ctx)
	o.VitrineID = site.ID
	q := s.cartSelection(o)
	q.Scope, q.Key = cartScope(o), key
	q.OfferIDs = []string{in.OfferID, in.NewOfferID}
	return s.mutateCommerceWorkspace(ctx, q.Scope, key, in, func(w Workspace) error { return cartGuard(w, o) }, func(w *Workspace, _ string, now time.Time) (any, error) {
		w.commerceVitrine = site
		return applyCartMutation(w, o, in, now)
	}, &q)
}

func applyCartMutation(w *Workspace, o CartOwner, in CartMutation, now time.Time) (CartView, error) {
	w.goldAt = now
	c := w.Commerce
	i := cartIndex(c, o)
	if i < 0 {
		return CartView{}, ErrNotFound
	}
	cart := &c.Carts[i]
	if in.Version != cart.Version {
		return CartView{}, ErrConflict
	}
	index := -1
	for i, l := range cart.Lines {
		if l.OfferID == in.OfferID {
			index = i
		}
	}
	if in.Action == "review" {
		if index < 0 {
			return CartView{}, ErrNotFound
		}
		line := &cart.Lines[index]
		view, e := cartItem(*w, *line)
		if e != nil {
			return CartView{}, e
		}
		if in.ReviewVariantVersion == nil || *in.ReviewVariantVersion != view.VariantVersion {
			return CartView{}, ErrCheckoutChanged
		}
		if !view.Available {
			return CartView{}, ErrStock
		}
		line.ReviewRequired = false
		line.PreviousVariantLabel = ""
	} else if in.Action == "remove" {
		if index < 0 {
			return CartView{}, ErrNotFound
		}
		cart.Lines = append(cart.Lines[:index], cart.Lines[index+1:]...)
	} else {
		if in.Action != "add" && in.Action != "set" && in.Action != "replace" || in.Quantity < 1 || in.Quantity > 99 {
			return CartView{}, ErrInvalid
		}
		target := in.OfferID
		if in.Action == "replace" {
			if index < 0 || in.NewOfferID == "" {
				return CartView{}, ErrInvalid
			}
			before, e := findOffer(*w, in.OfferID)
			if e != nil {
				return CartView{}, e
			}
			after, e := findOffer(*w, in.NewOfferID)
			if e != nil || after.ProductID != before.ProductID {
				return CartView{}, ErrInvalid
			}
			target = in.NewOfferID
		}
		view, e := cartItem(*w, commerce.CartLine{OfferID: target, Quantity: in.Quantity})
		if e != nil {
			return CartView{}, e
		}
		if !view.Available {
			return CartView{}, ErrStock
		}
		price, _ := commerce.ParseToman(view.UnitPriceToman)
		if in.Action == "add" && index >= 0 {
			qty := cart.Lines[index].Quantity + in.Quantity
			if qty > 99 {
				return CartView{}, ErrInvalid
			}
			test, e := cartItem(*w, commerce.CartLine{OfferID: target, Quantity: qty})
			if e != nil || !test.Available {
				return CartView{}, ErrStock
			}
			cart.Lines[index].Quantity = qty
			cart.Lines[index].SeenPrice = price
		} else if in.Action == "set" {
			if index < 0 {
				return CartView{}, ErrNotFound
			}
			cart.Lines[index].OfferID = target
			cart.Lines[index].Quantity = in.Quantity
			cart.Lines[index].SeenPrice = price
		} else if in.Action == "replace" {
			destination := -1
			for i, l := range cart.Lines {
				if l.OfferID == target && i != index {
					destination = i
				}
			}
			if destination >= 0 {
				qty := cart.Lines[destination].Quantity + in.Quantity
				if qty > 99 {
					return CartView{}, ErrInvalid
				}
				test, e := cartItem(*w, commerce.CartLine{OfferID: target, Quantity: qty})
				if e != nil || !test.Available {
					return CartView{}, ErrStock
				}
				cart.Lines[destination].Quantity = qty
				cart.Lines[destination].SeenPrice = price
				if cart.Lines[index].ReviewRequired {
					cart.Lines[destination].ReviewRequired = true
					cart.Lines[destination].PreviousVariantLabel = cart.Lines[index].PreviousVariantLabel
				}
				cart.Lines = append(cart.Lines[:index], cart.Lines[index+1:]...)
			} else {
				cart.Lines[index].OfferID = target
				cart.Lines[index].Quantity = in.Quantity
				cart.Lines[index].SeenPrice = price
			}
		} else {
			if len(cart.Lines) >= 100 {
				return CartView{}, ErrInvalid
			}
			cart.Lines = append(cart.Lines, commerce.CartLine{OfferID: target, Quantity: in.Quantity, SeenPrice: price})
		}
	}
	cart.Version++
	cart.UpdatedAt = now
	return buildCart(*w, *cart), nil
}
func (s *Service) MergeCart(ctx context.Context, a identity.User, guest, key string) (json.RawMessage, error) {
	site := VitrineFromContext(ctx)
	return s.mutateCommerceWorkspace(ctx, vitrineOperation("cart-merge:"+a.ID, site.ID), key, struct{ Guest string }{hashToken(guest)}, func(w Workspace) error { return customerActor(w, a) }, func(w *Workspace, id string, now time.Time) (any, error) {
		w.commerceVitrine = site
		c := w.Commerce
		guestIndex := -1
		for i, cart := range c.Carts {
			if cart.VitrineID == site.ID && cart.GuestHash == hashToken(guest) && cart.GuestHash != "" {
				guestIndex = i
			}
		}
		if guestIndex < 0 {
			return nil, ErrNotFound
		}
		if c.Carts[guestIndex].MergedInto != "" {
			if c.Carts[guestIndex].MergedInto != a.ID {
				return nil, ErrForbidden
			}
			i := cartIndex(c, CartOwner{Actor: a, VitrineID: site.ID})
			if i < 0 {
				return nil, ErrNotFound
			}
			return buildCart(*w, c.Carts[i]), nil
		}
		i := cartIndex(c, CartOwner{Actor: a, VitrineID: site.ID})
		if i < 0 {
			c.Carts = append(c.Carts, commerce.Cart{ID: id, VitrineID: site.ID, UserID: a.ID, Version: 1, Lines: []commerce.CartLine{}})
			i = len(c.Carts) - 1
		}
		cart := &c.Carts[i]
		for _, line := range c.Carts[guestIndex].Lines {
			if offer, err := findOffer(*w, line.OfferID); err != nil || !vitrineAllowsOffer(*w, site, offer) {
				continue
			}
			found := false
			for j := range cart.Lines {
				if cart.Lines[j].OfferID == line.OfferID {
					if cart.Lines[j].Quantity+line.Quantity > 99 {
						return nil, ErrConflict
					}
					cart.Lines[j].Quantity += line.Quantity
					if line.ReviewRequired {
						cart.Lines[j].ReviewRequired = true
						cart.Lines[j].PreviousVariantLabel = line.PreviousVariantLabel
					}
					found = true
				}
			}
			if !found {
				if len(cart.Lines) >= 100 {
					return nil, ErrConflict
				}
				cart.Lines = append(cart.Lines, line)
			}
		}
		cart.Version++
		cart.UpdatedAt = now
		c.Carts[guestIndex].MergedInto = a.ID
		return buildCart(*w, *cart), nil
	}, nil)
}
