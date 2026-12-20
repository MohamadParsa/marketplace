package backoffice

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type OrderWorkspaceQuery struct {
	Search, Store, Order, Payment, Fulfillment, Mobile, Number, Vitrine, From, To string
	Page, Size                                                                    int
	CountsOnly                                                                    bool
}
type OrderWorkspaceRow struct {
	Vitrine           VitrineOrderOrigin `json:"vitrine,omitempty"`
	CanPrintInvoice   bool               `json:"can_print_invoice,omitempty"`
	ID                string             `json:"id"`
	Number            string             `json:"number"`
	Customer          string             `json:"customer"`
	Stores            []string           `json:"stores"`
	TotalToman        string             `json:"total_toman"`
	OrderStatus       string             `json:"order_status"`
	PaymentStatus     string             `json:"payment_status"`
	FulfillmentStatus string             `json:"fulfillment_status"`
	CreatedAt         time.Time          `json:"created_at,omitzero"`
	Groups            int                `json:"groups"`
	Legacy            bool               `json:"legacy"`
}
type OrderStoreOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type OrderWorkspaceQueues struct {
	AwaitingSupply  int `json:"awaiting_supply"`
	ReadyToShip     int `json:"ready_to_ship"`
	AwaitingPayment int `json:"awaiting_payment"`
}
type OrderWorkspacePage struct {
	Queues       OrderWorkspaceQueues `json:"queues"`
	StatusCounts map[string]int       `json:"status_counts"`
	Items        []OrderWorkspaceRow  `json:"items"`
	Stores       []OrderStoreOption   `json:"stores"`
	Vitrines     []OrderStoreOption   `json:"vitrines"`
	Total        int                  `json:"total"`
	Page         int                  `json:"page"`
	Size         int                  `json:"size"`
}
type OrderWorkspaceItem struct {
	Name      string `json:"name"`
	ImageURL  string `json:"image_url,omitempty"`
	Variant   string `json:"variant"`
	Store     string `json:"store"`
	Quantity  int    `json:"quantity"`
	UnitToman string `json:"unit_toman"`
}

type OrderWorkspaceDetail struct {
	Items              []OrderWorkspaceItem `json:"items,omitempty"`
	Purchase           *AdminPurchaseView   `json:"purchase,omitempty"`
	Permissions        map[string]bool      `json:"permissions"`
	Legacy             bool                 `json:"legacy"`
	CancellationAction string               `json:"cancellation_action,omitempty"`
}

func orderWorkspaceActor(w Workspace, a identity.User) (identity.User, error) {
	if a.Surface != identity.SurfaceBackoffice {
		return a, ErrForbidden
	}
	current, e := currentActor(w, a)
	if e != nil {
		return a, e
	}
	if current.Surface != identity.SurfaceBackoffice || !allowsAction(current, CommerceOrdersRead) {
		return a, ErrForbidden
	}
	return current, nil
}
func (s *Service) QueryOrderWorkspace(ctx context.Context, a identity.User, q OrderWorkspaceQuery) (OrderWorkspacePage, error) {
	result := OrderWorkspacePage{Items: []OrderWorkspaceRow{}, Stores: []OrderStoreOption{}, Page: q.Page, Size: q.Size, StatusCounts: map[string]int{}}
	from, to, err := orderWorkspaceDateRange(q.From, q.To)
	if err != nil {
		return result, err
	}
	q.Number = strings.TrimSpace(normalizeDigits(q.Number))
	if !textBound(q.Number, 64) || !textBound(q.Vitrine, 128) {
		return result, ErrInvalid
	}
	if q.Mobile != "" {
		q.Mobile = identity.NormalizePhone(q.Mobile)
		if len(q.Mobile) != 11 || !strings.HasPrefix(q.Mobile, "09") || strings.IndexFunc(q.Mobile, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
			return result, ErrInvalid
		}
	}
	if q.Page < 0 || q.Page > 1000000 || q.Size < 1 || q.Size > 100 || !textBound(q.Search, 150) || !textBound(q.Store, 128) {
		return result, ErrInvalid
	}
	if q.Order != "" && !slices.Contains([]string{"placed", "processing", "completed", "cancelled"}, q.Order) || q.Payment != "" && !slices.Contains([]string{"unpaid", "pending", "paid", "paid-credit", "returned-to-wallet", "authorized", "failed", "gateway-error", "not-required"}, q.Payment) || q.Fulfillment != "" && !slices.Contains([]string{"awaiting-payment", "awaiting-supply", "supplied", "packing", "shipped", "delivered", "cancelled", "mixed", "on-hold", "ready-to-ship", "awaiting-dispatch", "supply-confirmed", "order-processing", "awaiting-shipment"}, q.Fulfillment) {
		return result, ErrInvalid
	}
	if !q.CountsOnly {
		if e := s.ReleaseExpiredCommerce(ctx); e != nil {
			return result, e
		}
	}
	w, e := s.snapshotWithoutBannerMedia(ctx)
	if e != nil {
		return result, e
	}
	if _, e = orderWorkspaceActor(w, a); e != nil {
		return result, e
	}
	for _, store := range w.Stores {
		result.Stores = append(result.Stores, OrderStoreOption{store.ID, store.Name})
	}
	storeName := func(id string) string {
		for _, store := range w.Stores {
			if store.ID == id {
				return store.Name
			}
		}
		return "فروشگاه سابق"
	}
	originChoices := map[string]string{"main": "چریوا"}
	needle := strings.ToLower(strings.TrimSpace(normalizeDigits(q.Search)))
	phoneQuery := identity.NormalizePhone(needle)
	ready := func(state string) bool {
		return state == "packing" || state == "ready-to-ship" || state == "awaiting-dispatch"
	}
	awaitingPayment := func(row OrderWorkspaceRow) bool {
		return row.FulfillmentStatus == "awaiting-payment" || row.FulfillmentStatus == "" && row.OrderStatus == "placed" && slices.Contains([]string{"unpaid", "pending", "failed", "gateway-error", "authorized"}, row.PaymentStatus)
	}
	statusMatches := func(row OrderWorkspaceRow, status string) bool {
		if row.OrderStatus == "cancelled" || row.FulfillmentStatus == "cancelled" {
			return status == "cancelled"
		}
		switch status {
		case "awaiting-payment":
			return awaitingPayment(row)
		case "ready-to-ship":
			return ready(row.FulfillmentStatus)
		case "supply-confirmed":
			return row.FulfillmentStatus == "supplied" || row.FulfillmentStatus == "confirmed"
		case "order-processing":
			return row.FulfillmentStatus == "packing" || row.FulfillmentStatus == "preparing"
		case "awaiting-shipment":
			return row.FulfillmentStatus == "ready-to-ship" || row.FulfillmentStatus == "awaiting-dispatch"
		case "on-hold":
			return row.FulfillmentStatus == "on-hold" || row.FulfillmentStatus == "supply-exception"
		default:
			return row.FulfillmentStatus == status
		}
	}
	matches := func(row OrderWorkspaceRow, storeIDs []string, mobile string) bool {
		for _, status := range []string{"awaiting-payment", "awaiting-supply", "supply-confirmed", "order-processing", "awaiting-shipment", "shipped", "delivered", "on-hold", "mixed", "cancelled"} {
			if statusMatches(row, status) {
				result.StatusCounts[status]++
			}
		}
		if q.CountsOnly {
			return false
		}
		if row.Vitrine.ID != "" {
			originChoices[row.Vitrine.ID] = row.Vitrine.Name
		}
		switch {
		case row.FulfillmentStatus == "awaiting-supply":
			result.Queues.AwaitingSupply++
		case ready(row.FulfillmentStatus):
			result.Queues.ReadyToShip++
		case awaitingPayment(row):
			result.Queues.AwaitingPayment++
		}
		if q.Vitrine != "" && !(q.Vitrine == "main" && row.Vitrine.ID == "" || q.Vitrine == row.Vitrine.ID) {
			return false
		}
		if q.Number != "" && !strings.Contains(row.Number, q.Number) {
			return false
		}
		if (!from.IsZero() || !to.IsZero()) && (row.CreatedAt.IsZero() || !from.IsZero() && row.CreatedAt.Before(from) || !to.IsZero() && !row.CreatedAt.Before(to)) {
			return false
		}
		if q.Mobile != "" && q.Mobile != identity.NormalizePhone(mobile) {
			return false
		}
		if q.Store != "" && !slices.Contains(storeIDs, q.Store) {
			return false
		}
		if q.Order != "" && row.OrderStatus != q.Order || q.Payment != "" && row.PaymentStatus != q.Payment {
			return false
		}
		if q.Fulfillment != "" && !statusMatches(row, q.Fulfillment) {
			return false
		}
		phone := identity.NormalizePhone(mobile)
		if len(phoneQuery) == 11 && strings.HasPrefix(phoneQuery, "09") && phoneQuery == phone {
			return true
		}
		return needle == "" || strings.Contains(strings.ToLower(row.Number+" "+row.Customer+" "+strings.Join(row.Stores, " ")+" "+row.Vitrine.Name+" "+row.Vitrine.Host), needle)
	}
	rows := []OrderWorkspaceRow{}
	c := commerceState(&w)
	for _, p := range c.Purchases {
		mobile := ""
		order, payment := purchaseStatuses(p)
		row := OrderWorkspaceRow{Vitrine: purchaseOrigin(p), ID: p.ID, CreatedAt: p.CreatedAt, Number: strconv.FormatInt(p.Number, 10), OrderStatus: order, PaymentStatus: payment, FulfillmentStatus: p.FulfillmentState, Groups: len(p.OrderIDs), Stores: []string{}}
		if q.CountsOnly {
			matches(row, nil, "")
			continue
		}
		row.CanPrintInvoice = purchaseCanPrint(&p)
		for _, user := range w.Users {
			if user.ID == p.UserID {
				row.Customer = user.Name
				mobile = user.Phone
			}
		}
		ids := []string{}
		for _, id := range p.OrderIDs {
			o, _, err := liveOrder(&w, id)
			if err == nil && !slices.Contains(ids, o.StoreID) {
				ids = append(ids, o.StoreID)
				row.Stores = append(row.Stores, storeName(o.StoreID))
			}
		}
		if quote := findQuote(c, p.QuoteID); quote != nil {
			row.TotalToman = commerce.Toman(quote.Total)
			if quote.PaymentMethod.Kind == gatewayMethodKind && p.Status == "awaiting-confirmation" && gatewayFunds(quote) > 0 {
				row.PaymentStatus = gatewayOrderPaymentStatus(c, quote.ID)
			}
		}
		if matches(row, ids, mobile) {
			rows = append(rows, row)
		}
	}
	for _, o := range w.Orders {
		if o.Status == "superseded" || o.CheckoutID != "" && findPurchase(c, o.CheckoutID) != nil {
			continue
		}
		row := OrderWorkspaceRow{Vitrine: purchaseOrigin(commerce.Purchase{}), ID: o.ID, Number: strconv.FormatInt(recordNumber(&w, "order", o.ID), 10), Customer: "سابقه قدیمی", Stores: []string{storeName(o.StoreID)}, TotalToman: commerce.Toman(commerce.Amount(o.Total() + o.ShippingFee)), OrderStatus: orderLifecycle(o), PaymentStatus: o.Payment, FulfillmentStatus: o.Status, Groups: 1, Legacy: true}
		row.CreatedAt, _ = time.Parse(time.RFC3339, o.CreatedAt)
		if matches(row, []string{o.StoreID}, "") {
			rows = append(rows, row)
		}
	}
	result.Vitrines = make([]OrderStoreOption, 0, len(originChoices))
	for id, name := range originChoices {
		result.Vitrines = append(result.Vitrines, OrderStoreOption{id, name})
	}
	sort.Slice(result.Vitrines, func(i, j int) bool {
		return result.Vitrines[i].Name < result.Vitrines[j].Name || result.Vitrines[i].Name == result.Vitrines[j].Name && result.Vitrines[i].ID < result.Vitrines[j].ID
	})
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Legacy != rows[j].Legacy {
			return !rows[i].Legacy
		}
		a, _ := strconv.ParseInt(rows[i].Number, 10, 64)
		b, _ := strconv.ParseInt(rows[j].Number, 10, 64)
		return a > b
	})
	result.Total = len(rows)
	start := min(q.Page*q.Size, len(rows))
	end := min(start+q.Size, len(rows))
	result.Items = rows[start:end]
	return result, nil
}

func orderWorkspaceDateRange(first, last string) (from, to time.Time, err error) {
	if first == "" && last == "" {
		return
	}
	location, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		return from, to, err
	}
	if first != "" {
		from, err = time.ParseInLocation(time.DateOnly, first, location)
		if err != nil {
			return from, to, ErrInvalid
		}
	}
	if last != "" {
		to, err = time.ParseInLocation(time.DateOnly, last, location)
		if err != nil || !from.IsZero() && to.Before(from) {
			return from, to, ErrInvalid
		}
		to = to.AddDate(0, 0, 1)
	}
	return
}

func workspacePurchase(w *Workspace, a identity.User, p commerce.Purchase) AdminPurchaseView {
	c := w.Commerce
	v := purchaseView(c, p)
	if !allowsAction(a, CommerceDepositsRead) {
		v.Deposits = []DepositView{}
		v.PaymentAttempts = nil
		v.Quote.Destination = commerce.Destination{}
		v.Quote.PaymentMethod.Instructions = ""
	}
	if allowsAction(a, CommerceDepositsRead) {
		addGatewayPaymentDetails(c, p, &v)
	}
	if !allowsAction(a, CommerceOrdersConfirm) {
		v.WalletBalanceToman = ""
		v.WalletConsumedToman = ""
		v.WalletAvailableToman = ""
		v.ShortfallToman = ""
		v.CreditSources = nil
	}
	entry := AdminPurchaseView{PurchaseView: v, UserID: p.UserID}
	for _, u := range w.Users {
		if u.ID == p.UserID {
			entry.CustomerName = u.Name
			entry.CustomerPhone = u.Phone
		}
	}
	if q := findQuote(c, p.QuoteID); q != nil {
		if q.Discount != nil && allowsAction(a, CouponsRead) {
			var platform, seller commerce.Amount
			for _, allocation := range q.Discount.Allocations {
				platform += allocation.Platform
				seller += allocation.Seller
			}
			entry.DiscountFunding = &DiscountFundingView{commerce.Toman(platform), commerce.Toman(seller), q.Discount.Coupon.Version}
		}
		if q.Credit != nil && allowsAction(a, CommerceOrdersConfirm) {
			entry.CreditSources = creditSourceViews(c, q)
		}
	}
	return entry
}
func (s *Service) ReadOrderWorkspace(ctx context.Context, a identity.User, id string) (OrderWorkspaceDetail, error) {
	return s.readOrderWorkspace(ctx, a, id, false)
}

func orderWorkspaceCatalogPhoto(w Workspace, product *catalog.Product) string {
	if image := productPhotoURL(w, product.ImageID); image != "" {
		return image
	}
	for _, id := range product.GalleryIDs {
		if image := productPhotoURL(w, id); image != "" {
			return image
		}
	}
	return ""
}

func (s *Service) ReadOrderWorkspaceItems(ctx context.Context, a identity.User, id string) ([]OrderWorkspaceItem, error) {
	result, err := s.readOrderWorkspace(ctx, a, id, true)
	return result.Items, err
}

func (s *Service) readOrderWorkspace(ctx context.Context, a identity.User, id string, itemsOnly bool) (OrderWorkspaceDetail, error) {
	result := OrderWorkspaceDetail{Permissions: map[string]bool{}, Items: []OrderWorkspaceItem{}}
	if !itemsOnly {
		if e := s.ReleaseExpiredCommerce(ctx); e != nil {
			return result, e
		}
	}
	w, e := s.snapshotWithoutBannerMedia(ctx)
	if e != nil {
		return result, e
	}
	a, e = orderWorkspaceActor(w, a)
	if e != nil {
		return result, e
	}
	for _, action := range []string{CommerceOrdersConfirm, CommerceDepositsRead, CommerceRefundsResolve, ProcurementRead, ProcurementWrite} {
		result.Permissions[action] = allowsAction(a, action)
	}
	p, e := requestPurchase(&w, id)
	if e != nil {
		for _, o := range w.Orders {
			if o.ID != id {
				continue
			}
			if o.CheckoutID == "" || findPurchase(w.Commerce, o.CheckoutID) == nil {
				result.Legacy = true
				if itemsOnly {
					name := o.StoreDisplayName
					if name == "" {
						for _, store := range w.Stores {
							if store.ID == o.StoreID {
								name = store.Name
								break
							}
						}
					}
					for _, item := range o.Items {
						row := OrderWorkspaceItem{Name: item.Name, Variant: item.VariantLabel, Store: name,
							Quantity: item.Quantity, UnitToman: commerce.Toman(commerce.Amount(item.UnitPrice))}
						if product, err := findProduct(&w, item.ProductID); err == nil {
							if row.Name == "" {
								row.Name = product.Name
							}
							row.ImageURL = orderWorkspaceCatalogPhoto(w, product)
						}
						result.Items = append(result.Items, row)
					}
				}
				return result, nil
			}
			p, e = requestPurchase(&w, o.CheckoutID)
			break
		}
	}
	if e != nil {
		return result, e
	}
	if itemsOnly {
		if q := findQuote(w.Commerce, p.QuoteID); q != nil {
			names := make(map[string]string)
			for _, shipment := range q.Shipments {
				names[shipment.StoreID] = shipment.StoreName
			}
			for _, item := range q.Lines {
				image := item.ImageURL
				if image == "" {
					if product, err := findProduct(&w, item.ProductID); err == nil {
						image = orderWorkspaceCatalogPhoto(w, product)
					}
				}
				result.Items = append(result.Items, OrderWorkspaceItem{Name: item.Name, Variant: item.VariantLabel, Store: names[item.StoreID], Quantity: item.Quantity, UnitToman: commerce.Toman(item.UnitPrice), ImageURL: image})
			}
		}
		return result, nil
	}
	view := workspacePurchase(&w, a, *p)
	view.Events = []OrderEventView{}
	result.Purchase = &view
	if p.Status != "cancelled" && allowsAction(a, CommerceOrdersConfirm) {
		switch {
		case p.ConfirmedAt == nil:
			result.CancellationAction = "cancel"
		case adminCancellationNeedsCase(w, *p):
			if p.Replacement == nil && allowsAction(a, OrdersRequestsWrite) {
				result.CancellationAction = "request"
			}
		case allowsAction(a, CommerceRefundsResolve):
			result.CancellationAction = "cancel"
		}
	}
	return result, nil
}
