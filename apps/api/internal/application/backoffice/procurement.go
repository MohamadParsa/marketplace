package backoffice

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
)

const (
	ProcurementRead   = "procurement.read"
	ProcurementWrite  = "procurement.write"
	ProcurementReport = "procurement.report"
	ProcurementPolicy = "procurement.policy"
)

var (
	ErrPurchaseCostRequired  = errors.New("purchase_cost_required")
	ErrProcurementIncomplete = errors.New("procurement_incomplete")
)

// ProcurementState is persisted with the transactional workspace and never projected
// into the common panel workspace, catalog, checkout, or seller order APIs.
type ProcurementState struct {
	RequireAtCheckout bool                         `json:"require_at_checkout"`
	PolicyVersion     int                          `json:"policy_version"`
	Offers            map[string]int64             `json:"offers,omitempty"`
	OfferHistory      map[string][]OfferCostChange `json:"offer_history,omitempty"`
	Pending           map[string]int64             `json:"pending,omitempty"`
	OrderLines        map[string][]ProcurementLine `json:"order_lines,omitempty"`
}

type OfferCostChange struct {
	Previous *int64    `json:"previous,omitempty"`
	Current  int64     `json:"current"`
	StoreID  string    `json:"store_id"`
	Version  int       `json:"offer_version"`
	Actor    string    `json:"actor"`
	Approver string    `json:"approver,omitempty"`
	At       time.Time `json:"at"`
}

type ProcurementLine struct {
	OrderID      string             `json:"order_id"`
	ItemID       string             `json:"item_id"`
	OfferID      string             `json:"offer_id"`
	OfferVersion int                `json:"offer_version,omitempty"`
	StoreID      string             `json:"store_id"`
	VariantID    string             `json:"variant_id"`
	Name         string             `json:"name"`
	Quantity     int                `json:"quantity"`
	PurchaseCost *int64             `json:"purchase_cost_rial"`
	Actual       []ActualSupplyCost `json:"actual,omitempty"`
}

type ActualSupplyCost struct {
	ID         string    `json:"id"`
	Quantity   int       `json:"quantity"`
	UnitCost   int64     `json:"unit_cost_rial"`
	SupplierID string    `json:"supplier_store_id"`
	Reason     string    `json:"reason"`
	Document   string    `json:"document_reference,omitempty"`
	ReplacesID string    `json:"replaces_id,omitempty"`
	Actor      string    `json:"actor"`
	At         time.Time `json:"at"`
}

type ProcurementInput struct {
	ItemID     string `json:"item_id"`
	Quantity   int    `json:"quantity"`
	UnitToman  string `json:"unit_cost_toman"`
	SupplierID string `json:"supplier_store_id"`
	Reason     string `json:"reason"`
	Document   string `json:"document_reference"`
	ReplacesID string `json:"replaces_id,omitempty"`
}

type ProcurementToggle struct {
	Version  int  `json:"version"`
	Required bool `json:"required"`
}

func procurement(w *Workspace) *ProcurementState {
	if w.Procurement == nil {
		w.Procurement = &ProcurementState{}
	}
	p := w.Procurement
	if p.Offers == nil {
		p.Offers = map[string]int64{}
	}
	if p.OfferHistory == nil {
		p.OfferHistory = map[string][]OfferCostChange{}
	}
	if p.Pending == nil {
		p.Pending = map[string]int64{}
	}
	if p.OrderLines == nil {
		p.OrderLines = map[string][]ProcurementLine{}
	}
	return p
}

func purchaseCost(w Workspace, offer string) *int64 {
	if w.Procurement != nil {
		if n := w.Procurement.Offers[offer]; n > 0 && n <= MaxOfferPrice {
			return &n
		}
	}
	return nil
}

func resolveOfferPurchaseCost(w Workspace, c Command) (*int64, error) {
	if c.Offer == nil {
		return nil, nil
	}
	in := c.Offer
	// Cost-only corrections go through the price permission by sending the
	// current sale price as well. A stock payload cannot carry cost.
	pricing := c.Action == "offer.create" || c.Action == "offer.price.update" || c.Action == "offer.update" && (in.Price != nil || in.RegularPrice != nil)
	if !pricing {
		if in.PurchaseCost != nil {
			return nil, ErrInvalid
		}
		return nil, nil
	}
	n := in.PurchaseCost
	if n != nil && (*n <= 0 || *n > MaxOfferPrice) {
		return nil, ErrPurchaseCostRequired
	}
	if n == nil && c.Action != "offer.create" {
		n = purchaseCost(w, c.Target)
	}
	if n == nil {
		return nil, ErrPurchaseCostRequired
	}
	return n, nil
}

func setOfferPurchaseCost(w *Workspace, offerID string, cost int64, actor, approver string, now time.Time) {
	previous := purchaseCost(*w, offerID)
	if previous != nil && *previous == cost {
		return
	}
	for _, o := range w.Offers {
		if o.ID != offerID {
			continue
		}
		p := procurement(w)
		p.Offers[o.ID] = cost
		p.OfferHistory[o.ID] = append(p.OfferHistory[o.ID], OfferCostChange{Previous: previous, Current: cost, StoreID: o.StoreID, Version: o.Version, Actor: actor, Approver: approver, At: now})
		return
	}
}

func offerCostAfterCommand(w *Workspace, c Command, id string, cost *int64, actor string, now time.Time) {
	if c.Action == "offer.review.approve" || c.Action == "offer.review.reject" {
		if w.Procurement == nil {
			return
		}
		for _, revision := range w.OfferRevisions {
			if revision.ID != c.Target {
				continue
			}
			if n, ok := w.Procurement.Pending[revision.ID]; ok && revision.State == "approved" {
				setOfferPurchaseCost(w, revision.OfferID, n, revision.SubmittedBy, actor, now)
			}
			// Keep proposed cost on the private revision for review history.
			return
		}
	}
	if cost == nil {
		return
	}
	for _, r := range w.OfferRevisions {
		if r.ID == id {
			procurement(w).Pending[id] = *cost
			if r.State == "pending" {
				return
			}
			break
		}
	}
	offer := c.Target
	if c.Action == "offer.create" {
		offer = id
	}
	setOfferPurchaseCost(w, offer, *cost, actor, "", now)
}

func capturePurchaseCosts(w *Workspace, p *commerce.Purchase, q commerce.Quote, isNew bool) error {
	// Payment retry must not fill or replace past cost.
	if !isNew {
		return nil
	}
	lines := make([]ProcurementLine, 0, len(q.Lines))
	for i, l := range q.Lines {
		cost := purchaseCost(*w, l.OfferID)
		if cost == nil && w.Procurement != nil && w.Procurement.RequireAtCheckout {
			return ErrStock
		}
		orderID := p.ID + ":" + l.StoreID
		lines = append(lines, ProcurementLine{OrderID: orderID, ItemID: orderID + ":" + strconv.Itoa(i), OfferID: l.OfferID, OfferVersion: l.OfferVersion,
			StoreID: l.StoreID, VariantID: l.VariantID, Name: l.Name, Quantity: l.Quantity, PurchaseCost: cost})
	}
	procurement(w).OrderLines[p.ID] = lines
	return nil
}

type MissingCostQuery struct {
	StoreID, CategoryID, Active string
	Offset, Limit               int
}
type MissingCostRow struct {
	OfferID    string `json:"offer_id"`
	ProductID  string `json:"product_id"`
	Product    string `json:"product"`
	VariantID  string `json:"variant_id"`
	StoreID    string `json:"store_id"`
	Store      string `json:"store"`
	CategoryID string `json:"category_id"`
	Category   string `json:"category"`
	Active     bool   `json:"active"`
}
type ProcurementOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type MissingCostPage struct {
	Items           []MissingCostRow    `json:"items"`
	Stores          []ProcurementOption `json:"stores"`
	Categories      []ProcurementOption `json:"categories"`
	Total           int                 `json:"total"`
	ActiveMissing   int                 `json:"active_missing"`
	Required        bool                `json:"required"`
	PolicyVersion   int                 `json:"policy_version"`
	CanChangePolicy bool                `json:"can_change_policy"`
}

func missingCosts(w Workspace, f MissingCostQuery) MissingCostPage {
	result := MissingCostPage{Items: []MissingCostRow{}, Stores: []ProcurementOption{}, Categories: []ProcurementOption{}}
	if w.Procurement != nil {
		result.Required, result.PolicyVersion = w.Procurement.RequireAtCheckout, w.Procurement.PolicyVersion
	}
	products := make(map[string]catalog.Product, len(w.Products))
	for _, p := range w.Products {
		products[p.ID] = p
	}
	stores := make(map[string]int, len(w.Stores))
	for i, st := range w.Stores {
		stores[st.ID] = i
		result.Stores = append(result.Stores, ProcurementOption{st.ID, st.Name})
	}
	names, parents := map[string]string{}, map[string]string{}
	for _, c := range w.Categories {
		names[c.ID], parents[c.ID] = c.Name, c.ParentID
		result.Categories = append(result.Categories, ProcurementOption{c.ID, c.Name})
	}
	inCategory := func(id string) bool {
		for depth := 0; id != "" && depth < len(parents)+1; depth++ {
			if id == f.CategoryID {
				return true
			}
			id = parents[id]
		}
		return f.CategoryID == ""
	}
	for _, o := range w.Offers {
		if purchaseCost(w, o.ID) != nil {
			continue
		}
		p, hasProduct := products[o.ProductID]
		si, hasStore := stores[o.StoreID]
		if !hasProduct || !hasStore {
			continue
		}
		st := w.Stores[si]
		active := st.Active && p.Status == "published" && p.IsActive() && o.Price > 0 && storeHasSale(st, w, p.CategoryID)
		if active {
			result.ActiveMissing++
		}
		if f.StoreID != "" && f.StoreID != st.ID || !inCategory(p.CategoryID) ||
			f.Active == "active" && !active || f.Active == "inactive" && active {
			continue
		}
		result.Total++
		if result.Total <= f.Offset || len(result.Items) >= f.Limit {
			continue
		}
		result.Items = append(result.Items, MissingCostRow{o.ID, p.ID, p.Name, o.VariantID, st.ID, st.Name, p.CategoryID, names[p.CategoryID], active})
	}
	return result
}

func procurementActor(w Workspace, a identity.User, action string) (identity.User, error) {
	if a.Surface != identity.SurfaceBackoffice {
		return a, ErrForbidden
	}
	current, e := currentActor(w, a)
	if e != nil {
		return a, e
	}
	if current.Surface != identity.SurfaceBackoffice || !allowsAction(current, action) {
		return a, ErrForbidden
	}
	return current, nil
}

func (s *Service) MissingOfferCosts(ctx context.Context, a identity.User, f MissingCostQuery) (MissingCostPage, error) {
	if f.Offset < 0 || f.Limit < 1 || f.Limit > 100 || !textBound(f.StoreID, 128) || !textBound(f.CategoryID, 128) || !slices.Contains([]string{"", "active", "inactive"}, f.Active) {
		return MissingCostPage{}, ErrInvalid
	}
	w, e := s.repository.Snapshot(ctx)
	if e != nil {
		return MissingCostPage{}, e
	}
	a, e = procurementActor(w, a, ProcurementReport)
	if e != nil {
		return MissingCostPage{}, e
	}
	result := missingCosts(w, f)
	result.CanChangePolicy = allowsAction(a, ProcurementPolicy)
	return result, nil
}

func (s *Service) SetProcurementPolicy(ctx context.Context, a identity.User, in ProcurementToggle, key string) (json.RawMessage, error) {
	return s.mutateCommerce(ctx, "procurement-policy:"+a.ID, key, in, func(w Workspace) error {
		_, e := procurementActor(w, a, ProcurementPolicy)
		return e
	}, func(w *Workspace, id string, now time.Time) (any, error) {
		p := procurement(w)
		if in.Version != p.PolicyVersion {
			return nil, ErrConflict
		}
		if in.Required && missingCosts(*w, MissingCostQuery{}).ActiveMissing > 0 {
			return nil, ErrProcurementIncomplete
		}
		p.RequireAtCheckout = in.Required
		p.PolicyVersion++
		commerceAudit(w, id, a, "procurement.policy", strconv.FormatBool(in.Required), "", now)
		return ProcurementToggle{p.PolicyVersion, p.RequireAtCheckout}, nil
	})
}

type ProcurementOrderView struct {
	PurchaseID string              `json:"purchase_id"`
	Lines      []ProcurementLine   `json:"lines"`
	Stores     []ProcurementOption `json:"stores,omitempty"`
	CanWrite   bool                `json:"can_write"`
}

func procurementOrderView(w *Workspace, p commerce.Purchase, canWrite bool) ProcurementOrderView {
	result := ProcurementOrderView{PurchaseID: p.ID, Lines: []ProcurementLine{}, CanWrite: canWrite}
	if canWrite {
		for _, st := range w.Stores {
			result.Stores = append(result.Stores, ProcurementOption{st.ID, st.Name})
		}
	}
	lines := slices.Clone(procurement(w).OrderLines[p.ID])
	if len(lines) > 0 {
		result.Lines = lines
		return result
	}
	// Historical orders have no implied purchase price. Still allow recording
	// a documented actual cost against a known historical item.
	for _, o := range w.Orders {
		if o.CheckoutID != p.ID || !slices.Contains(p.OrderIDs, o.ID) {
			continue
		}
		for _, l := range o.Items {
			result.Lines = append(result.Lines, ProcurementLine{OrderID: o.ID, ItemID: l.ID, OfferID: l.OfferID, StoreID: o.StoreID, VariantID: l.VariantID, Name: l.Name, Quantity: l.Quantity})
		}
	}
	return result
}

func (s *Service) ReadOrderProcurement(ctx context.Context, a identity.User, id string) (ProcurementOrderView, error) {
	w, e := s.repository.Snapshot(ctx)
	if e != nil {
		return ProcurementOrderView{}, e
	}
	a, e = procurementActor(w, a, ProcurementRead)
	if e != nil {
		return ProcurementOrderView{}, e
	}
	p, e := requestPurchase(&w, id)
	if e != nil {
		return ProcurementOrderView{}, e
	}
	return procurementOrderView(&w, *p, allowsAction(a, ProcurementWrite)), nil
}

func (s *Service) RecordActualSupplyCost(ctx context.Context, a identity.User, id string, in ProcurementInput, key string) (json.RawMessage, error) {
	in.Reason, in.Document = strings.TrimSpace(in.Reason), strings.TrimSpace(in.Document)
	unit, e := commerce.ParseToman(in.UnitToman)
	if e != nil || unit <= 0 || in.Quantity < 1 || in.Quantity > 99 || in.Reason == "" || !textBound(in.Reason, 1000) || !textBound(in.Document, 220) ||
		in.ItemID == "" || !textBound(in.ItemID, 260) || in.SupplierID == "" || !textBound(in.SupplierID, 128) || !textBound(in.ReplacesID, 128) {
		return nil, ErrInvalid
	}
	if _, e := commerce.Multiply(unit, in.Quantity); e != nil {
		return nil, ErrInvalid
	}
	return s.mutateCommerce(ctx, "procurement-order:"+a.ID+":"+id, key, in, func(w Workspace) error {
		current, e := procurementActor(w, a, ProcurementWrite)
		if e == nil && !allowsAction(current, ProcurementRead) {
			return ErrForbidden
		}
		return e
	}, func(w *Workspace, eventID string, now time.Time) (any, error) {
		p, e := requestPurchase(w, id)
		if e != nil {
			return nil, e
		}
		if !slices.ContainsFunc(w.Stores, func(st store.Store) bool { return st.ID == in.SupplierID }) {
			return nil, ErrInvalid
		}
		view := procurementOrderView(w, *p, true)
		for i := range view.Lines {
			l := &view.Lines[i]
			if l.ItemID != in.ItemID {
				continue
			}
			superseded := map[string]bool{}
			for _, r := range l.Actual {
				if r.ReplacesID != "" {
					superseded[r.ReplacesID] = true
				}
			}
			used, replaced := 0, in.ReplacesID == ""
			for _, r := range l.Actual {
				if superseded[r.ID] {
					continue
				}
				if r.ID == in.ReplacesID {
					replaced = true
					continue
				}
				used += r.Quantity
			}
			if !replaced || used+in.Quantity > l.Quantity {
				return nil, ErrConflict
			}
			row := ActualSupplyCost{ID: eventID, Quantity: in.Quantity, UnitCost: int64(unit), SupplierID: in.SupplierID, Reason: in.Reason, Document: in.Document, ReplacesID: in.ReplacesID, Actor: a.ID, At: now}
			l.Actual = append(slices.Clone(l.Actual), row)
			procurement(w).OrderLines[p.ID] = view.Lines
			commerceAudit(w, eventID, a, "procurement.actual.record", l.ItemID, "", now)
			return row, nil
		}
		return nil, ErrNotFound
	})
}
