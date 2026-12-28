package backoffice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
	"github.com/cherriva/marketplace/apps/api/internal/domain/shipping"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type QuoteInput struct {
	ShippingSelections map[string]shipping.DeliverySelection `json:"shipping_selections,omitempty"`
	ContractVersion    int                                   `json:"contract_version,omitempty"`
	CouponCode         string                                `json:"coupon_code,omitempty"`
	WalletToman        string                                `json:"wallet_toman,omitempty"`
	CartVersion        int                                   `json:"cart_version"`
	AddressID          string                                `json:"address_id"`
	Shipping           map[string]string                     `json:"shipping"`
	PaymentMethodID    string                                `json:"payment_method_id"`
	PurchaseID         string                                `json:"purchase_id,omitempty"`
}
type AcceptQuoteInput struct {
	TermsDigest        string `json:"terms_digest,omitempty"`
	QuoteID            string `json:"quote_id"`
	AcceptedTotalToman string `json:"accepted_total_toman"`
}
type QuoteLineView struct {
	Cancellation            *catalog.CancellationSnapshot `json:"cancellation,omitempty"`
	CashUnitPriceToman      string                        `json:"cash_unit_price_toman,omitempty"`
	Markup                  *commerce.MarkupSnapshot      `json:"markup,omitempty"`
	ReferenceUnitPriceToman string                        `json:"reference_unit_price_toman,omitempty"`
	DirectDiscountToman     string                        `json:"direct_discount_toman,omitempty"`
	OfferID                 string                        `json:"offer_id"`
	Quantity                int                           `json:"quantity"`
	ProductID               string                        `json:"product_id"`
	VariantID               string                        `json:"variant_id"`
	StoreID                 string                        `json:"store_id"`
	Name                    string                        `json:"name"`
	VariantLabel            string                        `json:"variant_label"`
	DisplayVariantLabel     string                        `json:"display_variant_label,omitempty"`
	ImageURL                string                        `json:"image_url"`
	UnitPriceToman          string                        `json:"unit_price_toman"`
	TotalToman              string                        `json:"total_toman"`
}
type ShipmentView struct {
	PackagingFeeToman string                 `json:"packaging_fee_toman"`
	Delivery          *shipping.DeliveryPlan `json:"delivery,omitempty"`
	CollectionMode    string                 `json:"collection_mode"`
	LeadDayBasis      shipping.DayBasis      `json:"lead_day_basis"`
	TransportDayBasis shipping.DayBasis      `json:"transport_day_basis"`
	ReadyAt           *time.Time             `json:"ready_at,omitempty"`
	StoreID           string                 `json:"store_id"`
	StoreName         string                 `json:"store_name"`
	MethodID          string                 `json:"method_id"`
	MethodName        string                 `json:"method_name"`
	FeeToman          string                 `json:"fee_toman"`
	LeadDays          int                    `json:"lead_days"`
	MinDays           int                    `json:"min_days"`
	MaxDays           int                    `json:"max_days"`
	DeliveryFrom      string                 `json:"delivery_from"`
	DeliveryTo        string                 `json:"delivery_to"`
}
type QuoteView struct {
	PackagingToman           string                `json:"packaging_toman"`
	CartID                   string                `json:"cart_id,omitempty"`
	CartVersion              int                   `json:"cart_version,omitempty"`
	CouponScopeNote          string                `json:"coupon_scope_note,omitempty"`
	ReferenceSubtotalToman   string                `json:"reference_subtotal_toman,omitempty"`
	SalesMethod              *commerce.SalesMethod `json:"sales_method,omitempty"`
	MarkupToman              string                `json:"markup_toman"`
	GatewayMarkupToman       string                `json:"gateway_markup_toman,omitempty"`
	TotalWithGatewayToman    string                `json:"total_with_gateway_toman,omitempty"`
	CashSubtotalToman        string                `json:"cash_subtotal_toman"`
	DirectDiscountToman      string                `json:"direct_discount_toman,omitempty"`
	SalesDirectDiscountToman string                `json:"sales_direct_discount_toman,omitempty"`
	TermsDigest              string                `json:"terms_digest,omitempty"`
	ContractVersion          int                   `json:"contract_version,omitempty"`
	CouponCode               string                `json:"coupon_code,omitempty"`
	DiscountToman            string                `json:"discount_toman"`
	WalletSelectedToman      string                `json:"wallet_selected_toman"`
	FundingToman             string                `json:"funding_toman"`
	Destination              commerce.Destination  `json:"destination"`
	ID                       string                `json:"id"`
	Status                   string                `json:"status"`
	Address                  commerce.Address      `json:"address"`
	Lines                    []QuoteLineView       `json:"lines"`
	Shipments                []ShipmentView        `json:"shipments"`
	PaymentMethod            PaymentMethodInput    `json:"payment_method"`
	SubtotalToman            string                `json:"subtotal_toman"`
	ShippingToman            string                `json:"shipping_toman"`
	TotalToman               string                `json:"total_toman"`
	ExpiresAt                time.Time             `json:"expires_at"`
	ReservedUntil            time.Time             `json:"reserved_until"`
	Currency                 string                `json:"currency"`
}
type VitrineOrderOrigin struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
	Host string `json:"host,omitempty"`
}

func purchaseOrigin(p commerce.Purchase) VitrineOrderOrigin {
	name := p.VitrineName
	if name == "" {
		name = "چریوا"
	}
	return VitrineOrderOrigin{ID: p.VitrineID, Name: name, Host: p.VitrineHost}
}

type PurchaseView struct {
	Vitrine               VitrineOrderOrigin   `json:"vitrine,omitempty"`
	CanPrintInvoice       bool                 `json:"can_print_invoice,omitempty"`
	ReplacementFor        string               `json:"replacement_for,omitempty"`
	GatewayPayment        bool                 `json:"gateway_payment,omitempty"`
	GatewayErrorMessage   string               `json:"gateway_error_message,omitempty"`
	GatewayAttemptID      string               `json:"gateway_attempt_id,omitempty"`
	GatewayCanCheck       bool                 `json:"gateway_can_check,omitempty"`
	PaymentRefunds        []PaymentRefundView  `json:"payment_refunds,omitempty"`
	GatewayRetired        bool                 `json:"gateway_retired,omitempty"`
	WalletConsumedToman   string               `json:"wallet_consumed_toman"`
	PaymentAttempts       []PaymentAttemptView `json:"payment_attempts,omitempty"`
	PaymentStage          string               `json:"payment_stage"`
	CreditSources         []CreditSourceView   `json:"credit_sources,omitempty"`
	Number                string               `json:"number"`
	OrderStatus           string               `json:"order_status"`
	FulfillmentStatus     string               `json:"fulfillment_status,omitempty"`
	PaymentStatus         string               `json:"payment_status"`
	Events                []OrderEventView     `json:"events"`
	CancellationRequested bool                 `json:"cancellation_requested"`
	CancellationReason    string               `json:"cancellation_reason,omitempty"`
	ID                    string               `json:"id"`
	Status                string               `json:"status"`
	Version               int                  `json:"version"`
	Quote                 QuoteView            `json:"quote"`
	OrderIDs              []string             `json:"order_ids"`
	CreatedAt             time.Time            `json:"created_at"`
	ConfirmedAt           *time.Time           `json:"confirmed_at,omitempty"`
	WalletBalanceToman    string               `json:"wallet_balance_toman"`
	WalletAvailableToman  string               `json:"wallet_available_toman"`
	ShortfallToman        string               `json:"shortfall_toman"`
	Deposits              []DepositView        `json:"deposits"`
	Reason                string               `json:"reason,omitempty"`
}
type MethodEligibility struct {
	TotalToman  string                `json:"total_toman"`
	SalesMethod *commerce.SalesMethod `json:"sales_method,omitempty"`
	PaymentMethodInput
	Eligible bool   `json:"eligible"`
	Reason   string `json:"reason,omitempty"`
}
type PrepareView struct {
	Cart                 CartView              `json:"cart"`
	Addresses            []commerce.Address    `json:"addresses"`
	Shipping             []ShippingMethodInput `json:"shipping"`
	Methods              []PaymentMethodInput  `json:"methods"`
	WalletBalanceToman   string                `json:"wallet_balance_toman"`
	WalletAvailableToman string                `json:"wallet_available_toman"`
	Currency             string                `json:"currency"`
}

func quoteView(q commerce.Quote) QuoteView {
	v := QuoteView{PackagingToman: commerce.Toman(q.PackagingTotal), SalesMethod: q.SalesMethod, MarkupToman: commerce.Toman(q.MarkupTotal), CashSubtotalToman: commerce.Toman(q.CashSubtotal), Destination: q.Destination, ID: q.ID, Status: q.Status, Address: q.Address, Lines: []QuoteLineView{}, Shipments: []ShipmentView{}, PaymentMethod: methodInput(q.PaymentMethod), SubtotalToman: commerce.Toman(q.Subtotal), ShippingToman: commerce.Toman(q.ShippingTotal), TotalToman: commerce.Toman(q.Total), ExpiresAt: q.ExpiresAt, ReservedUntil: q.ReservedUntil, Currency: "toman"}
	v.CartID, v.CartVersion = q.CartID, q.CartVersion
	if q.ContractVersion == 2 {
		v.TermsDigest = hashToken(qComparable(q))
	}
	if q.CashSubtotal == 0 && q.MarkupTotal == 0 {
		v.CashSubtotalToman = commerce.Toman(q.Subtotal)
	}
	v.ContractVersion = q.ContractVersion
	v.CouponCode = q.CouponCode
	v.DiscountToman = "0"
	v.WalletSelectedToman = "0"
	v.FundingToman = commerce.Toman(q.Total)
	if q.Discount != nil {
		v.DiscountToman = commerce.Toman(q.Discount.Amount)
		if len(q.Discount.Coupon.StoreIDs) > 0 {
			v.CouponScopeNote = "تخفیف این کد فقط بر کالاها و/یا ارسال فروشگاه‌های مشمول، مطابق هدف کوپن، اعمال شده است."
		}
	}
	if q.Credit != nil {
		v.WalletSelectedToman = commerce.Toman(q.Credit.Requested)
		v.FundingToman = commerce.Toman(q.Total - q.Credit.Requested)
	}
	if q.GatewayMarkup > 0 {
		v.GatewayMarkupToman = commerce.Toman(q.GatewayMarkup)
		v.TotalWithGatewayToman = commerce.Toman(q.Total + q.GatewayMarkup)
		v.FundingToman = commerce.Toman(gatewayFunds(&q) + q.GatewayMarkup)
	}
	var directTotal commerce.Amount
	directValid := true
	for _, l := range q.Lines {
		if l.DirectDiscount != nil {
			n, e := commerce.Add(directTotal, *l.DirectDiscount)
			if e != nil {
				directValid = false
			} else {
				directTotal = n
			}
		}
	}
	if directValid && directTotal > 0 {
		v.DirectDiscountToman = commerce.Toman(directTotal)
		var salesDiscount commerce.Amount
		var err error
		for _, l := range q.Lines {
			if l.DirectDiscount == nil {
				continue
			}
			saving := *l.DirectDiscount
			if l.ReferenceUnitPrice != nil && l.Markup != nil && l.Markup.BPS > 0 {
				// Use the same per-unit rounding for the undiscounted reference as for
				// the charged sale price, without changing ledger or quote totals.
				referenceMarkup, e := commerce.Percent(*l.ReferenceUnitPrice, l.Markup.BPS)
				if e != nil {
					err = e
					break
				}
				unitSaving := *l.ReferenceUnitPrice + referenceMarkup - l.UnitPrice
				saving, err = commerce.Multiply(unitSaving, l.Quantity)
				if err != nil {
					break
				}
			}
			salesDiscount, err = commerce.Add(salesDiscount, saving)
			if err != nil {
				break
			}
		}
		if err == nil && salesDiscount != directTotal {
			v.SalesDirectDiscountToman = commerce.Toman(salesDiscount)
		}
	}
	if directValid {
		base := q.CashSubtotal
		if base == 0 && q.MarkupTotal == 0 {
			base = q.Subtotal
		}
		// Both components are bounded by MaxAmount; their display-only sum fits int64.
		// The pre-discount reference may exceed the payment limit without changing that limit.
		v.ReferenceSubtotalToman = commerce.Toman(base + directTotal)
	}
	for _, l := range q.Lines {
		total, _ := commerce.Multiply(l.UnitPrice, l.Quantity)
		lineView := QuoteLineView{Cancellation: l.Cancellation, OfferID: l.OfferID, Quantity: l.Quantity, ProductID: l.ProductID, VariantID: l.VariantID, StoreID: l.StoreID, Name: l.Name, VariantLabel: l.VariantLabel, DisplayVariantLabel: l.DisplayVariantLabel, ImageURL: l.ImageURL, UnitPriceToman: commerce.Toman(l.UnitPrice), TotalToman: commerce.Toman(total)}
		if l.CashUnitPrice != nil {
			lineView.CashUnitPriceToman = commerce.Toman(*l.CashUnitPrice)
		}
		lineView.Markup = l.Markup
		if l.ReferenceUnitPrice != nil {
			lineView.ReferenceUnitPriceToman = commerce.Toman(*l.ReferenceUnitPrice)
		}
		if l.DirectDiscount != nil {
			lineView.DirectDiscountToman = commerce.Toman(*l.DirectDiscount)
		}
		v.Lines = append(v.Lines, lineView)
	}
	for _, s := range q.Shipments {
		view := ShipmentView{PackagingFeeToman: commerce.Toman(s.PackagingFee), LeadDayBasis: shipping.WorkingDays, TransportDayBasis: shipping.WorkingDays, StoreID: s.StoreID, StoreName: s.StoreName, MethodID: s.Method.ID, MethodName: s.Method.Name, FeeToman: commerce.Toman(s.Method.Fee), LeadDays: s.LeadDays, MinDays: s.Method.MinDays, MaxDays: s.Method.MaxDays, DeliveryFrom: s.DeliveryFrom, DeliveryTo: s.DeliveryTo}
		if s.Preparation != nil {
			view.LeadDayBasis = s.Preparation.Policy.DayBasis
			view.TransportDayBasis = s.Preparation.TransportBasis
			view.ReadyAt = &s.Preparation.ReadyAt
		}
		view.CollectionMode = shippingMethodInput(s.Method).CollectionMode
		view.Delivery = s.Delivery
		if view.CollectionMode == "collect" {
			view.FeeToman = ""
		}
		v.Shipments = append(v.Shipments, view)
	}
	return v
}
func customerQuoteView(w Workspace, q QuoteView) QuoteView {
	defs := definitions(w)
	for i := range q.Lines {
		line := &q.Lines[i]
		if line.DisplayVariantLabel == "" {
			line.VariantLabel = historicalCustomerLabel(defs, line.VariantLabel)
		} else {
			line.VariantLabel = line.DisplayVariantLabel
		}
		line.DisplayVariantLabel = ""
	}
	return q
}

func customerPurchaseView(w Workspace, c *commerce.State, p commerce.Purchase) PurchaseView {
	view := purchaseView(c, p)
	view.Quote = customerQuoteView(w, view.Quote)
	return view
}

func purchaseView(c *commerce.State, p commerce.Purchase) PurchaseView {
	q := findQuote(c, p.QuoteID)
	orderStatus, paymentStatus := purchaseStatuses(p)
	v := PurchaseView{Vitrine: purchaseOrigin(p), Number: strconv.FormatInt(p.Number, 10), OrderStatus: orderStatus, PaymentStatus: paymentStatus, Events: []OrderEventView{}, CancellationRequested: p.CancellationRequested, CancellationReason: p.CancellationReason, ID: p.ID, Status: p.Status, Version: p.Version, OrderIDs: p.OrderIDs, CreatedAt: p.CreatedAt, ConfirmedAt: p.ConfirmedAt, Deposits: []DepositView{}, Reason: p.Reason}
	v.CanPrintInvoice = purchaseCanPrint(&p)
	if p.Replacement != nil {
		if source := findPurchase(c, p.Replacement.PurchaseID); source != nil {
			v.ReplacementFor = strconv.FormatInt(source.Number, 10)
		}
	}
	var consumed commerce.Amount
	for _, entry := range c.Entries {
		if entry.UserID == p.UserID && entry.Kind == "order-payment" && entry.Source == "order:"+p.ID && entry.Amount < 0 {
			consumed -= entry.Amount
		}
	}
	v.WalletConsumedToman = commerce.Toman(consumed)
	v.FulfillmentStatus = p.FulfillmentState
	v.PaymentAttempts, v.PaymentStage = paymentAttemptViews(c, p)
	for i, e := range p.Events {
		v.Events = append(v.Events, publicOrderEvent(p, e, i))
	}
	balance, held := walletAmounts(c, p.UserID)
	v.WalletBalanceToman = commerce.Toman(balance)
	v.WalletAvailableToman = commerce.Toman(balance - held)
	if q != nil {
		v.Quote = quoteView(*q)
		v.GatewayPayment = q.PaymentMethod.Kind == gatewayMethodKind && gatewayFunds(q) > 0
		if v.GatewayPayment {
			v.GatewayRetired = gatewayAdapters[q.PaymentMethod.GatewayProvider] == nil
			if a := currentGatewayAttempt(c, q.ID); a != nil {
				v.GatewayAttemptID = a.ID
				v.GatewayCanCheck = !v.GatewayRetired && a.Gateway.ResponseToken != "" && a.Gateway.VerifiedAt == nil &&
					(a.Status == "pending" || a.Status == "gateway-error") &&
					(a.Gateway.Provider != digipayProvider || a.Gateway.Connection.Values["environment"] != gatewayLocalLive || a.Gateway.TrackingCode != "")
				v.GatewayErrorMessage = gatewayCustomerMessage(*a)
			}
			if p.Status == "awaiting-confirmation" || (p.ConfirmedAt == nil && (gatewayOrderPaymentStatus(c, q.ID) == "paid-credit" || gatewayOrderPaymentStatus(c, q.ID) == "paid-external-review")) {
				v.PaymentStatus = gatewayOrderPaymentStatus(c, q.ID)
				v.PaymentStage = v.PaymentStatus
			}
		}
		v.CreditSources = creditSourceViews(c, q)
		short := q.Total - (balance - held)
		if q.ContractVersion == 2 && q.Credit != nil {
			short = q.Total - q.Credit.Requested - creditSum(q.Credit.Funding)
			if p.ConfirmedAt != nil {
				short = 0
			}
		}
		if short < 0 {
			short = 0
		}
		v.ShortfallToman = commerce.Toman(short)
	}
	for _, d := range c.Deposits {
		if d.UserID == p.UserID && d.PurchaseID == p.ID {
			v.Deposits = append(v.Deposits, depositView(d))
		}
	}
	return v
}
func buildQuote(w Workspace, a identity.User, in QuoteInput, id string, now time.Time) (commerce.Quote, error) {
	w.goldAt = now
	c := commerceState(&w)
	q := commerce.Quote{ID: id, VitrineID: w.commerceVitrine.ID, UserID: a.ID, Status: "preview", CreatedAt: now, ExpiresAt: now.Add(commerce.ReservationMinutes * time.Minute), Lines: []commerce.LineSnapshot{}, Shipments: []commerce.ShipmentSnapshot{}, ReplacesPurchaseID: in.PurchaseID}
	found := false
	for _, v := range c.Addresses {
		if v.ID == in.AddressID && v.UserID == a.ID {
			q.Address = v
			found = true
		}
	}
	if !found {
		return q, ErrNotFound
	}
	if err := validateCheckoutAddress(w, a, q.Address); err != nil {
		return q, err
	}
	if q.Address.RecipientSelf != nil && *q.Address.RecipientSelf {
		current := addressIdentity(w, a)
		q.Address.Recipient, q.Address.Phone, q.Address.RecipientNationalID = current.Name, current.Phone, current.NationalID
	}
	province, city, valid := canonicalDestination(c.Settings.Geography, q.Address.Province, q.Address.City)
	if !valid {
		return q, ErrAddressUnavailable
	}
	q.Address.Province, q.Address.City = province, city
	lines := []commerce.CartLine{}
	ownHeld := map[string]int{}
	if in.PurchaseID != "" {
		p := findPurchase(c, in.PurchaseID)
		if p == nil || p.UserID != a.ID || p.VitrineID != q.VitrineID {
			return q, ErrNotFound
		}
		if p.Status == "confirmed" || p.Status == "cancelled" {
			return q, ErrConflict
		}
		old := findQuote(c, p.QuoteID)
		if old == nil {
			return q, ErrConflict
		}
		for _, l := range old.Lines {
			lines = append(lines, commerce.CartLine{OfferID: l.OfferID, Quantity: l.Quantity, SeenPrice: l.UnitPrice})
			if old.Status == "reserved" && now.Before(old.ReservedUntil) {
				ownHeld[l.OfferID] += l.Quantity
			}
		}
	} else {
		i := cartIndex(c, CartOwner{Actor: a, VitrineID: q.VitrineID})
		if i < 0 {
			return q, ErrNotFound
		}
		cart := c.Carts[i]
		if cart.Version != in.CartVersion {
			return q, ErrCheckoutChanged
		}
		q.CartID = cart.ID
		q.CartVersion = cart.Version
		lines = cart.Lines
	}
	if len(lines) == 0 || len(lines) > 100 {
		return q, ErrInvalid
	}
	seen := map[string]bool{}
	for _, l := range lines {
		if l.ReviewRequired {
			return q, ErrCheckoutChanged
		}
		if seen[l.OfferID] || l.Quantity < 1 || l.Quantity > 99 {
			return q, ErrInvalid
		}
		seen[l.OfferID] = true
		o, e := findOffer(w, l.OfferID)
		if e != nil {
			return q, e
		}
		if !vitrineAllowsOffer(w, w.commerceVitrine, o) {
			return q, ErrNotFound
		}
		available := w
		if held := ownHeld[l.OfferID]; held != 0 {
			available.Offers = slices.Clone(w.Offers)
			for i := range available.Offers {
				if available.Offers[i].ID == l.OfferID {
					available.Offers[i].Reserved -= held
					break
				}
			}
		}
		item, e := cartItem(available, l)
		if e != nil {
			return q, ErrCheckoutChanged
		}
		if !item.Available {
			return q, ErrStock
		}
		p, e := findProduct(&w, o.ProductID)
		if e != nil {
			return q, ErrCheckoutChanged
		}
		o, gold := effectiveGoldOffer(w, p.CategoryID, o)
		price := commerce.Amount(o.Price)
		total, e := commerce.Multiply(price, l.Quantity)
		if e != nil {
			return q, ErrInvalid
		}
		q.Subtotal, e = commerce.Add(q.Subtotal, total)
		if e != nil {
			return q, ErrInvalid
		}
		var reference, direct *commerce.Amount
		if o.RegularPrice > o.Price && o.RegularPrice <= int64(commerce.MaxAmount) {
			discount, err := commerce.Multiply(commerce.Amount(o.RegularPrice-o.Price), l.Quantity)
			if err == nil {
				r := commerce.Amount(o.RegularPrice)
				reference = &r
				direct = &discount
			}
		}
		displayLabel := ""
		if item.hasWarranty {
			displayLabel = item.VariantLabel
		}
		q.Lines = append(q.Lines, commerce.LineSnapshot{GoldPricing: gold, Cancellation: quoteLineCancellation(w, in, o.ProductID, o.VariantID, o.ID), ReferenceUnitPrice: reference, DirectDiscount: direct, OfferID: o.ID, ProductID: o.ProductID, VariantID: o.VariantID, StoreID: o.StoreID, Name: item.Name, VariantLabel: item.actualVariantLabel, DisplayVariantLabel: displayLabel, ImageURL: item.ImageURL, UnitPrice: price, Quantity: l.Quantity, OfferVersion: o.Version})
	}
	if e := applySales(w, &q, in.PaymentMethodID); e != nil {
		return q, e
	}
	if e := applyStorePolicies(w, &q); e != nil {
		return q, e
	}
	stores := sortedStoreIDs(q.Lines)
	if len(in.Shipping) != len(stores) {
		return q, ErrInvalid
	}
	for storeID := range in.ShippingSelections {
		if _, ok := in.Shipping[storeID]; !ok {
			return q, ErrInvalid
		}
	}
	for _, storeID := range stores {
		found := false
		for _, st := range w.Stores {
			if st.ID != storeID || !st.Active {
				continue
			}
			for _, base := range c.Settings.Shipping {
				method, allowed := EffectiveStoreShipping(w, storeID, base)
				if allowed && method.ID == in.Shipping[storeID] && storeShippingEligible(w, base, method, q.Address, storeID, q.Lines) {
					preparation, from, to, err := shipmentPreparation(c.Settings, st, method, now)
					if err != nil {
						return q, err
					}
					availability, err := shippingAvailability(w, storeID, method, preparation, now, id, in.PurchaseID)
					if err != nil {
						return q, err
					}
					plan, err := selectedDelivery(availability, in.ShippingSelections[storeID], now)
					if err != nil {
						return q, err
					}
					from, to = plan.DeliveryFrom, plan.DeliveryTo
					packagingFee := storePackagingFee(w, st.ID)
					q.PackagingTotal, err = commerce.Add(q.PackagingTotal, packagingFee)
					if err != nil {
						return q, ErrInvalid
					}
					q.Shipments = append(q.Shipments, commerce.ShipmentSnapshot{PackagingFee: packagingFee, Delivery: &plan, Preparation: &preparation, StoreID: st.ID, StoreName: storeDisplayName(st, quoteDisplayMethod(q)), Method: method, LeadDays: st.LeadDays, DeliveryFrom: from, DeliveryTo: to})
					var e error
					q.ShippingTotal, e = commerce.Add(q.ShippingTotal, method.Fee)
					if e != nil {
						return q, ErrInvalid
					}
					found = true
					break
				}
			}
		}
		if !found {
			return q, ErrInvalid
		}
	}
	var e error
	q.Total, e = commerce.Add(q.Subtotal, q.ShippingTotal)
	if e != nil {
		return q, ErrInvalid
	}
	q.Total, e = commerce.Add(q.Total, q.PackagingTotal)
	if e != nil {
		return q, ErrInvalid
	}
	q.Destination = c.Settings.Destination
	if in.ContractVersion == 0 && (in.CouponCode != "" || (in.WalletToman != "" && in.WalletToman != "0")) {
		return q, ErrInvalid
	}
	if in.ContractVersion != 0 && in.ContractVersion != 2 {
		return q, ErrInvalid
	}
	if in.ContractVersion == 2 {
		q.ContractVersion = 2
		except := ""
		var ownCredit commerce.Amount
		if in.PurchaseID != "" {
			if p := findPurchase(c, in.PurchaseID); p != nil {
				if old := findQuote(c, p.QuoteID); old != nil {
					except = old.ID
					if old.Status == "reserved" && old.Credit != nil && old.Credit.Status == "held" {
						ownCredit = creditSum(old.Credit.Existing) + creditSum(old.Credit.Funding)
					}
				}
			}
		}
		for _, method := range checkoutPaymentMethods(w) {
			if method.ID == in.PaymentMethodID {
				q.PaymentMethod = method
				break
			}
		}
		q.Discount, e = evaluateCoupon(w, q, in.CouponCode, except, now)
		if e != nil {
			return q, e
		}
		if q.Discount != nil {
			q.CouponCode = q.Discount.Coupon.Code
			q.Total -= q.Discount.Amount
		}
		wallet := in.WalletToman
		if wallet == "" {
			wallet = "0"
		}
		selected, err := commerce.ParseToman(normalizeDigits(wallet))
		if err != nil {
			return q, ErrInvalid
		}
		selected = min(selected, q.Total)
		if (q.PaymentMethod.GatewayProvider == torobPayProvider || q.PaymentMethod.GatewayProvider == carbonProvider) && (selected != 0 || q.Total == 0) {
			return q, ErrInvalidMethod
		}
		balance, held := walletAmounts(c, a.ID)
		if selected > balance-held+ownCredit {
			return q, ErrInsufficientWallet
		}
		q.Credit = &commerce.CreditUsage{Requested: selected, Existing: []commerce.CreditAllocation{}, Funding: []commerce.CreditAllocation{}}
		if e := couponFundingIntent(q); e != nil {
			return q, e
		}
		if q.Total == selected {
			if in.PaymentMethodID != "" {
				valid := false
				for _, m := range checkoutPaymentMethods(w) {
					if m.ID == in.PaymentMethodID && m.Kind != "wallet" && checkoutMethodEligible(w, m, q) {
						q.PaymentMethod = m
						valid = true
						break
					}
				}
				if !valid {
					return q, ErrInvalidMethod
				}
			}
			return q, nil
		}
	}
	if in.PaymentMethodID == "" {
		return q, nil
	}
	for _, m := range checkoutPaymentMethods(w) {
		if m.ID == in.PaymentMethodID && (in.ContractVersion != 2 || m.Kind != "wallet") && (m.Kind != gatewayMethodKind || in.ContractVersion == 2) && checkoutMethodEligible(w, m, q) {
			if m.GatewayProvider == carbonProvider {
				g, _ := configuredGateway(w, carbonProvider)
				if _, ok := carbonPayer(&w, a.ID, g.Values); !ok {
					return q, ErrInvalidMethod
				}
			}
			q.PaymentMethod = m
			if m.Kind == gatewayMethodKind {
				gateway, _ := configuredGateway(w, m.GatewayProvider)
				q.GatewayMarkup, e = gatewayQuoteMarkup(gateway, gatewayFunds(&q))
				if e != nil {
					return q, e
				}
				if _, e = commerce.Add(q.Total, q.GatewayMarkup); e != nil {
					return q, ErrInvalidMethod
				}
			}
			return q, nil
		}
	}
	return q, ErrInvalidMethod
}
func (s *Service) PrepareCheckout(ctx context.Context, a identity.User) (PrepareView, error) {
	site := VitrineFromContext(ctx)
	owner := CartOwner{Actor: a, VitrineID: site.ID}
	w, available, e := s.scopedCheckout(ctx, owner, "")
	if e != nil {
		return PrepareView{}, e
	}
	var currentCart commerce.Cart
	if available {
		if e = customerActor(w, a); e != nil {
			return PrepareView{}, e
		}
		if index := cartIndex(w.Commerce, owner); index >= 0 {
			currentCart = w.Commerce.Carts[index]
		} else {
			available = false
		}
	}
	if !available {
		w, currentCart, e = s.readCart(ctx, owner)
		if e != nil {
			return PrepareView{}, e
		}
	}
	w.commerceVitrine = site
	cart := buildCart(w, currentCart)
	c := w.Commerce
	addresses := []commerce.Address{}
	for _, v := range c.Addresses {
		if v.UserID == a.ID {
			addresses = append(addresses, v)
		}
	}
	balance, held := walletAmounts(c, a.ID)
	storeIDs := map[string]bool{}
	for _, item := range cart.Items {
		storeIDs[item.StoreID] = true
	}
	methods := []PaymentMethodInput{}
	for _, m := range checkoutPaymentMethods(w) {
		if !m.Active || m.Kind == "wallet" || m.Kind == gatewayMethodKind && !s.gatewayMethodAvailable(w, m) {
			continue
		}
		allowed := true
		for _, line := range cart.Items {
			if !storeProductPaymentAllowed(w, line.StoreID, line.ProductID, m) {
				allowed = false
				break
			}
		}
		if allowed {
			methods = append(methods, methodInput(m))
		}
	}
	shipping := []ShippingMethodInput{}
	orderedStores := make([]string, 0, len(storeIDs))
	for id := range storeIDs {
		orderedStores = append(orderedStores, id)
	}
	sort.Strings(orderedStores)
	for _, storeID := range orderedStores {
		for _, base := range c.Settings.Shipping {
			m, allowed := EffectiveStoreShipping(w, storeID, base)
			if allowed && m.DeliveryMode != "slots" {
				row := shippingMethodInput(m)
				row.StoreIDs = []string{storeID}
				// Legacy checkout consumes city names; canonical checks remain on the server.
				for _, province := range c.Settings.Geography {
					for _, city := range province.Cities {
						for _, id := range row.CityIDs {
							if city.ID == id {
								row.Cities = append(row.Cities, city.Name)
							}
						}
					}
				}
				shipping = append(shipping, row)
			}
		}
	}
	return PrepareView{Cart: cart, Addresses: addresses, Shipping: shipping, Methods: methods, WalletBalanceToman: commerce.Toman(balance), WalletAvailableToman: commerce.Toman(balance - held), Currency: "toman"}, nil
}
func (s *Service) CreateQuote(ctx context.Context, a identity.User, in QuoteInput, key string) (json.RawMessage, error) {
	site := VitrineFromContext(ctx)
	return s.mutateCommerce(ctx, vitrineOperation("quote:"+a.ID, site.ID), key, in, func(w Workspace) error { return customerActor(w, a) }, func(w *Workspace, id string, now time.Time) (any, error) {
		w.commerceVitrine = site
		q, e := buildQuote(*w, a, in, id, now)
		if e != nil {
			return nil, e
		}
		if q.PaymentMethod.Kind == gatewayMethodKind && !s.gatewayMethodAvailable(*w, q.PaymentMethod) {
			return nil, ErrInvalidMethod
		}
		if q.PaymentMethod.ID == "" && (q.ContractVersion != 2 || q.Credit == nil || q.Total != q.Credit.Requested) {
			return nil, ErrInvalidMethod
		}
		c := commerceState(w)
		c.Quotes = append(c.Quotes, q)
		return customerQuoteView(*w, quoteView(q)), nil
	})
}
func qComparable(q commerce.Quote) string {
	q.ID = ""
	q.PaymentMethod.LogoID = ""
	q.CreatedAt = time.Time{}
	q.ExpiresAt = time.Time{}
	q.ReservedUntil = time.Time{}
	q.AcceptedAt = nil
	q.Lines = append([]commerce.LineSnapshot{}, q.Lines...)
	q.Shipments = append([]commerce.ShipmentSnapshot{}, q.Shipments...)
	for i := range q.Shipments {
		if q.Shipments[i].Preparation == nil {
			continue
		}
		copy := *q.Shipments[i].Preparation
		copy.SourceAt = time.Time{}
		copy.ReadyAt = shipping.AtTime(copy.ReadyAt, "00:00")
		q.Shipments[i].Preparation = &copy
	}
	for i := range q.Lines {
		q.Lines[i].OfferVersion = 0
		q.Lines[i].DisplayVariantLabel = ""
	}
	b, _ := json.Marshal(q)
	return string(b)
}
func quoteAsInput(q commerce.Quote) QuoteInput {
	in := QuoteInput{ContractVersion: q.ContractVersion, CouponCode: q.CouponCode, CartVersion: q.CartVersion, AddressID: q.Address.ID, Shipping: map[string]string{}, PaymentMethodID: q.PaymentMethod.ID, PurchaseID: q.ReplacesPurchaseID}
	if q.Credit != nil {
		in.WalletToman = commerce.Toman(q.Credit.Requested)
	}
	for _, v := range q.Shipments {
		in.Shipping[v.StoreID] = v.Method.ID
		if v.Delivery != nil && v.Delivery.Slot != nil {
			if in.ShippingSelections == nil {
				in.ShippingSelections = map[string]shipping.DeliverySelection{}
			}
			in.ShippingSelections[v.StoreID] = shipping.DeliverySelection{Date: v.Delivery.CapacityDay, WindowID: v.Delivery.Slot.WindowID}
		}
	}
	return in
}
func syncPurchaseOrders(w *Workspace, p *commerce.Purchase, q commerce.Quote, now time.Time) {
	previousOrders := append([]string{}, p.OrderIDs...)
	p.OrderIDs = []string{}
	for _, ship := range q.Shipments {
		id := p.ID + ":" + ship.StoreID
		order := orders.Order{DispatchIdentifier: ship.Method.DispatchIdentifier, Delivery: ship.Delivery, Preparation: ship.Preparation, StoreDisplayName: ship.StoreName, PurchaseNumber: strconv.FormatInt(p.Number, 10), ID: id, CheckoutID: p.ID, PurchaseID: p.ID, StoreID: ship.StoreID, City: q.Address.City, Status: "awaiting-payment", Payment: "unpaid", CreatedAt: now.Format(time.RFC3339), Version: 1, Packages: []string{}, ShippingFee: int64(ship.Method.Fee), PackagingFee: int64(ship.PackagingFee), ShippingMethod: ship.Method.Name, DeliveryFrom: ship.DeliveryFrom, DeliveryTo: ship.DeliveryTo, Items: []orders.Item{}}
		methodSnapshot := ship.Method
		order.ShippingTerms = &methodSnapshot
		for i, l := range q.Lines {
			if l.StoreID == ship.StoreID {
				order.Items = append(order.Items, orders.Item{GoldPricing: l.GoldPricing, Cancellation: l.Cancellation, VariantLabel: l.VariantLabel, DisplayVariantLabel: l.DisplayVariantLabel, ID: fmt.Sprintf("%s:%d", id, i), ProductID: l.ProductID, OfferID: l.OfferID, VariantID: l.VariantID, Name: l.Name, Quantity: l.Quantity, UnitPrice: int64(l.UnitPrice), Status: "awaiting-payment"})
			}
		}
		found := false
		for i := range w.Orders {
			if w.Orders[i].ID == id {
				order.Version = w.Orders[i].Version + 1
				order.CreatedAt = w.Orders[i].CreatedAt
				w.Orders[i] = order
				found = true
			}
		}
		if !found {
			w.Orders = append(w.Orders, order)
		}
		p.OrderIDs = append(p.OrderIDs, id)
	}
	for i := range w.Orders {
		if slices.Contains(previousOrders, w.Orders[i].ID) && !slices.Contains(p.OrderIDs, w.Orders[i].ID) {
			w.Orders[i].Status = "superseded"
			w.Orders[i].OrderStatus = "cancelled"
			w.Orders[i].Version++
		}
	}
	refreshPurchaseOrderState(w, p)
}
func (s *Service) AcceptQuote(ctx context.Context, a identity.User, in AcceptQuoteInput, key string) (json.RawMessage, error) {
	site := VitrineFromContext(ctx)
	return s.mutateCommerce(ctx, vitrineOperation("purchase:"+a.ID, site.ID), key, in, func(w Workspace) error { return customerActor(w, a) }, func(w *Workspace, id string, now time.Time) (any, error) {
		c := commerceState(w)
		q := findQuote(c, in.QuoteID)
		if q == nil || q.UserID != a.ID || q.VitrineID != site.ID {
			return nil, ErrNotFound
		}
		if q.ContractVersion == 2 && in.TermsDigest != hashToken(qComparable(*q)) && q.PurchaseID == "" {
			return nil, ErrCheckoutChanged
		}
		accepted, e := commerce.ParseToman(in.AcceptedTotalToman)
		if e != nil || accepted != q.Total {
			return nil, ErrCheckoutChanged
		}
		if q.PurchaseID != "" {
			p := findPurchase(c, q.PurchaseID)
			if p != nil && p.QuoteID == q.ID {
				return customerPurchaseView(*w, c, *p), nil
			}
			return nil, ErrConflict
		}
		if e := requirePurchaseAccess(*w, a.ID); e != nil {
			return nil, e
		}
		if q.Status != "preview" || !now.Before(q.ExpiresAt) {
			return nil, ErrCheckoutChanged
		}
		w.commerceVitrine = site
		current, e := buildQuote(*w, a, quoteAsInput(*q), q.ID, now)
		if e != nil {
			if errors.Is(e, ErrInvalid) || errors.Is(e, ErrNotFound) || errors.Is(e, ErrStock) && slices.ContainsFunc(q.Lines, func(line commerce.LineSnapshot) bool { return line.GoldPricing != nil }) {
				return nil, ErrCheckoutChanged
			}
			return nil, e
		}
		if q.PaymentMethod.Kind == gatewayMethodKind && !s.gatewayMethodAvailable(*w, q.PaymentMethod) {
			return nil, ErrInvalidMethod
		}
		if qComparable(current) != qComparable(*q) {
			return nil, ErrCheckoutChanged
		}
		var p *commerce.Purchase
		if q.ReplacesPurchaseID != "" {
			p = findPurchase(c, q.ReplacesPurchaseID)
			if p == nil || p.UserID != a.ID || p.Status == "confirmed" || p.Status == "cancelled" {
				return nil, ErrConflict
			}
			old := findQuote(c, p.QuoteID)
			if old != nil {
				releaseQuote(w, old, now)
				old.Status = "replaced"
			}
			closeGatewayAttempts(c, p.ID, "", "quote_replaced", now)
			p.PreviousQuotes = append(p.PreviousQuotes, p.QuoteID)
			p.QuoteID = q.ID
			p.Status = "awaiting-confirmation"
			p.Version++
		} else {
			pending := 0
			for _, v := range c.Purchases {
				if v.UserID == a.ID && v.Status == "awaiting-confirmation" {
					pending++
				}
			}
			if pending >= 10 {
				return nil, ErrConflict
			}
			host := site.RequestHost
			if host == "" {
				host = site.CanonicalHost
			}
			if host == "" {
				if origin, err := url.Parse(s.gatewayPublicBaseURL); err == nil {
					host = origin.Hostname()
				}
			}
			name := site.Name
			if name == "" {
				name = "چریوا"
			}
			c.Purchases = append(c.Purchases, commerce.Purchase{Number: c.NextPurchaseNumber, ID: id, VitrineID: site.ID, VitrineName: name, VitrineHost: host, UserID: a.ID, QuoteID: q.ID, Status: "awaiting-confirmation", Version: 1, CreatedAt: now, PreviousQuotes: []string{}})
			c.NextPurchaseNumber++
			p = &c.Purchases[len(c.Purchases)-1]
			w.Purchases = append(w.Purchases, PurchaseOwner{PurchaseID: id, UserID: a.ID})
		}
		capturePurchaseCosts(w, p, current, q.ReplacesPurchaseID == "")
		for _, l := range q.Lines {
			found := false
			for i := range w.Offers {
				o := &w.Offers[i]
				if o.ID == l.OfferID {
					if o.Stock-o.Reserved < l.Quantity {
						return nil, ErrStock
					}
					o.Reserved += l.Quantity
					o.Version++
					found = true
				}
			}
			if !found {
				return nil, ErrStock
			}
		}
		if e := holdShipping(w, q, p.ID, now); e != nil {
			return nil, e
		}
		if e := reserveCredit(c, q, now); e != nil {
			return nil, e
		}
		q.Status = "reserved"
		q.AcceptedAt = &now
		q.ReservedUntil = now.Add(commerce.ReservationMinutes * time.Minute)
		q.ExpiresAt = q.ReservedUntil
		q.PurchaseID = p.ID
		if q.CartID != "" {
			for i := range c.Carts {
				if c.Carts[i].ID == q.CartID && c.Carts[i].UserID == a.ID {
					c.Carts[i].Lines = []commerce.CartLine{}
					c.Carts[i].Version++
					c.Carts[i].UpdatedAt = now
				}
			}
		}
		syncPurchaseOrders(w, p, *q, now)
		if q.PaymentMethod.Kind != gatewayMethodKind || gatewayFunds(q) == 0 {
			requestOrderPayment(c, p, q, now)
		}
		recordPurchaseFinancialBasis(w, *p, now)
		recordPurchaseEvent(p, a, "order.accepted", now)
		commerceAudit(w, id+":audit", a, "purchase.accept", p.ID, "", now)
		if q.Total == 0 || q.ContractVersion == 2 && q.Credit != nil && q.Credit.Requested == q.Total {
			result, err := finalizePurchase(w, a, PurchaseAdminInput{ID: p.ID, Version: p.Version}, id+":auto-paid", now)
			if err != nil {
				return nil, err
			}
			if p.Status != "confirmed" {
				return nil, ErrCheckoutChanged
			}
			return result, nil
		}
		return customerPurchaseView(*w, c, *p), nil
	})
}
func (s *Service) ReadPurchases(ctx context.Context, a identity.User, id string) ([]PurchaseView, error) {
	if e := s.ReleaseExpiredCommerce(ctx); e != nil {
		return nil, e
	}
	w, e := s.repository.Snapshot(ctx)
	if e != nil {
		return nil, e
	}
	if e = customerActor(w, a); e != nil {
		return nil, e
	}
	c := commerceState(&w)
	out := []PurchaseView{}
	for _, p := range c.Purchases {
		if p.UserID == a.ID && vitrineMayReadPurchase(ctx, p.VitrineID) && (id == "" || p.ID == id || strconv.FormatInt(p.Number, 10) == id) {
			view := customerPurchaseView(w, c, p)
			if id != "" {
				for _, f := range c.PaymentRefunds {
					if f.PurchaseID == p.ID {
						view.PaymentRefunds = append(view.PaymentRefunds, paymentRefundView(f))
					}
				}
			}
			if p.ConfirmedAt != nil {
				view.Reason = ""
			}
			out = append(out, view)
		}
	}
	if id != "" && len(out) == 0 {
		return nil, ErrNotFound
	}
	return out, nil
}
func (s *Service) CancelPurchase(ctx context.Context, a identity.User, id, reason, key string) (json.RawMessage, error) {
	return s.mutateCommerce(ctx, "purchase-cancel:"+a.ID, key, struct{ ID, Reason string }{id, reason}, func(w Workspace) error { return customerActor(w, a) }, func(w *Workspace, op string, now time.Time) (any, error) {
		if !textBound(reason, 1000) {
			return nil, ErrInvalid
		}
		c := commerceState(w)
		p := findPurchase(c, id)
		if p == nil || p.UserID != a.ID || !vitrineMayReadPurchase(ctx, p.VitrineID) {
			return nil, ErrNotFound
		}
		if p.Status == "confirmed" {
			if strings.TrimSpace(reason) == "" || !textBound(reason, 1000) {
				return nil, ErrInvalid
			}
			if err := createRemainingOrderRequests(w, a, p, reason, op, "legacy-cancel", now); err != nil {
				return nil, err
			}
			commerceAudit(w, op, a, "purchase.cancel.request", p.ID, "", now)
			return customerPurchaseView(*w, c, *p), nil
		}
		if p.Status == "cancelled" {
			return customerPurchaseView(*w, c, *p), nil
		}
		if purchaseWithdrawalRestricted(*w, *p) {
			return nil, ErrCancellationRestricted
		}
		if q := findQuote(c, p.QuoteID); q != nil {
			releaseQuote(w, q, now)
			q.Status = "cancelled"
		}
		p.Status = "cancelled"
		updateOrderPayment(c, p.QuoteID, "failed", "customer_cancelled", now)
		closeGatewayAttempts(c, p.ID, "", "customer_cancelled", now)
		p.Reason = strings.TrimSpace(reason)
		p.CancelledAt = &now
		p.Version++
		for i := range w.Orders {
			if w.Orders[i].CheckoutID == p.ID {
				w.Orders[i].Status = "cancelled"
				w.Orders[i].Version++
			}
		}
		refreshPurchaseOrderState(w, p)
		recordPurchaseEvent(p, a, "order.cancelled", now)
		commerceAudit(w, op, a, "purchase.cancel", p.ID, "", now)
		return customerPurchaseView(*w, c, *p), nil
	})
}

type CheckoutPreview struct {
	Quote   QuoteView           `json:"quote"`
	Methods []MethodEligibility `json:"methods"`
}

type checkoutSnapshotRepository interface {
	CheckoutSnapshot(context.Context, CartSelection, string) (Workspace, bool, error)
}

func (s *Service) scopedCheckout(ctx context.Context, owner CartOwner, addressID string) (Workspace, bool, error) {
	started := time.Now()
	if repo, ok := s.repository.(checkoutSnapshotRepository); ok {
		owner.VitrineID = VitrineFromContext(ctx).ID
		w, found, err := repo.CheckoutSnapshot(ctx, s.cartSelection(owner), addressID)
		w.commerceVitrine = VitrineFromContext(ctx)
		s.operationFinish(ctx, "checkout.read-scoped", started, err, false)
		return w, found, err
	}
	return Workspace{}, false, nil
}

func (s *Service) checkoutRead(ctx context.Context, actor identity.User, addressID string, historical bool) (Workspace, error) {
	if !historical {
		w, available, err := s.scopedCheckout(ctx, CartOwner{Actor: actor}, addressID)
		if available || err != nil {
			return w, err
		}
	}
	started := time.Now()
	w, err := s.repository.Snapshot(ctx)
	w.commerceVitrine = VitrineFromContext(ctx)
	if _, ok := s.repository.(checkoutSnapshotRepository); ok {
		s.operationFinish(ctx, "checkout.read-full", started, err, false)
	}
	return w, err
}

func (s *Service) PreviewCheckout(ctx context.Context, a identity.User, in QuoteInput) (result CheckoutPreview, resultErr error) {
	ctx = s.observeContext(ctx)
	started := time.Now()
	defer func() { s.operationFinish(ctx, "checkout.preview", started, resultErr, false) }()
	if e := s.ReleaseExpiredCommerce(ctx); e != nil {
		return CheckoutPreview{}, e
	}
	// Replacement orders and coupon limits can depend on broader shared history.
	w, e := s.checkoutRead(ctx, a, in.AddressID, in.PurchaseID != "" || strings.TrimSpace(in.CouponCode) != "")
	if e != nil {
		return CheckoutPreview{}, e
	}
	if e = customerActor(w, a); e != nil {
		return CheckoutPreview{}, e
	}
	q, e := buildQuote(w, a, in, "", s.clock.Now())
	if e != nil {
		return CheckoutPreview{}, e
	}
	if q.PaymentMethod.GatewayProvider == digipayProvider && !s.gatewayMethodAvailable(w, q.PaymentMethod) {
		return CheckoutPreview{}, ErrInvalidMethod
	}
	v := CheckoutPreview{Quote: customerQuoteView(w, quoteView(q)), Methods: []MethodEligibility{}}
	for _, m := range checkoutPaymentMethods(w) {
		if !m.Active || (m.Kind == gatewayMethodKind && !s.gatewayMethodAvailable(w, m)) {
			continue
		}
		if m.Kind == "wallet" {
			continue
		}
		if slices.ContainsFunc(q.Lines, func(line commerce.LineSnapshot) bool {
			return !gatewayProductAllowed(w, line.StoreID, line.ProductID, m) || (m.GatewayProvider == carbonProvider && !storePaymentAllowed(w, line.StoreID, m))
		}) {
			continue
		}
		candidate := in
		candidate.PaymentMethodID = m.ID
		candidate.WalletToman = "0"
		priced, err := buildQuote(w, a, candidate, "", s.clock.Now())
		eligible := err == nil && checkoutMethodEligible(w, m, priced)
		if q.Credit != nil && q.Credit.Requested == q.Total {
			eligible = false
		}
		reason := ""
		if !eligible {
			reason = "این روش برای همه اقلام سفارش مجاز نیست."
			if q.Total < m.Min {
				reason = "مبلغ سفارش از حداقل این روش کمتر است."
			}
			if m.Max > 0 && q.Total > m.Max {
				reason = "مبلغ کل سفارش از سقف این روش بیشتر است."
			}
			if !paymentAllowsShipping(m.ShippingMethodIDs, q.Shipments) {
				reason = "این روش پرداخت برای یکی از روش‌های ارسال انتخاب‌شده در دسترس نیست."
			}
			if slices.ContainsFunc(q.Lines, func(line commerce.LineSnapshot) bool { return !storePaymentAllowed(w, line.StoreID, m) }) {
				reason = "یکی از فروشگاه‌های این سبد از این روش پرداخت استفاده نمی‌کند."
			}
			if m.GatewayProvider == carbonProvider {
				if g, found := configuredGateway(w, carbonProvider); found {
					if _, ok := carbonPayer(&w, a.ID, g.Values); !ok {
						reason = "برای پرداخت با کربن، اطلاعات حساب خریدار را در پروفایل تکمیل کنید."
					}
				}
			}
		}
		v.Methods = append(v.Methods, MethodEligibility{PaymentMethodInput: methodInput(m), Eligible: eligible, Reason: reason, TotalToman: commerce.Toman(priced.Total + priced.GatewayMarkup), SalesMethod: priced.SalesMethod})
	}
	return v, nil
}
func (s *Service) PublicCommerceConfig(ctx context.Context) (map[string]any, error) {
	var settings commerce.Settings
	var e error
	if repo, ok := s.repository.(interface {
		CheckoutSettings(context.Context) (commerce.Settings, error)
	}); ok {
		settings, e = repo.CheckoutSettings(ctx)
	} else {
		var w Workspace
		w, e = s.repository.Snapshot(ctx)
		settings = commerceState(&w).Settings
	}
	if e != nil {
		return nil, e
	}
	methods := []PaymentMethodInput{}
	destination := commerce.Destination{}
	for _, m := range settings.Methods {
		if m.Active && m.Kind != "wallet" {
			methods = append(methods, methodInput(m))
			if m.Kind == "card-transfer" {
				destination = settings.Destination
			}
		}
	}
	loc, _ := time.LoadLocation("Asia/Tehran")
	if loc == nil {
		loc = time.FixedZone("Tehran", 12600)
	}
	return map[string]any{"geography": publicGeography(settings.Geography), "methods": methods, "destination": destination, "business": publicBusiness(settings.Business), "currency": "toman", "reservation_minutes": commerce.ReservationMinutes, "server_date": s.clock.Now().In(loc).Format("2006-01-02")}, nil
}
