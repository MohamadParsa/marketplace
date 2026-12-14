package backoffice

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/support"
)

const SupportTicketsManage = "support.tickets.manage"
const ticketPageSize = 30

type CreateTicketInput struct {
	Subject    string `json:"subject"`
	Body       string `json:"body"`
	PurchaseID string `json:"purchase_id,omitempty"`
	ShipmentID string `json:"shipment_id,omitempty"`
	ItemID     string `json:"item_id,omitempty"`
}
type TicketReplyInput struct {
	Body    string `json:"body"`
	Version int    `json:"version"`
}
type TicketUpdateInput struct {
	Assignee string `json:"assignee"`
	Status   string `json:"status"`
	Version  int    `json:"version"`
}
type TicketMutationResult struct {
	support.TicketSummary
	Existing bool `json:"existing,omitempty"`
}
type TicketPage struct {
	Tickets    []support.TicketSummary `json:"tickets"`
	NextOffset int                     `json:"next_offset,omitempty"`
}
type TicketOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type TicketShipment struct {
	TicketOption
	Items []TicketOption `json:"items"`
}
type TicketOrderContext struct {
	PurchaseID     string                  `json:"purchase_id"`
	PurchaseNumber string                  `json:"purchase_number"`
	Shipments      []TicketShipment        `json:"shipments"`
	Tickets        []support.TicketSummary `json:"tickets"`
}
type TicketDetail struct {
	support.TicketSummary
	Messages   []support.TicketMessage `json:"messages"`
	NextBefore int                     `json:"next_before,omitempty"`
	Staff      []TicketOption          `json:"staff,omitempty"`
	Cases      []TicketOption          `json:"cases,omitempty"`
}

// The caller decides which surface applies. Only the owner sees a public-side ticket,
// and only a support-authorized staff account can access the backoffice inbox.
func authorizeTickets(w Workspace, a identity.User) error {
	if a.Surface == identity.SurfaceCustomer {
		return customerActor(w, a)
	}
	return requireCommerceAdmin(w, a, SupportTicketsManage)
}

func getTicket(w Workspace, id string) *support.Ticket {
	if w.Commerce != nil {
		for i := range w.Commerce.SupportTickets {
			if w.Commerce.SupportTickets[i].ID == id {
				return &w.Commerce.SupportTickets[i]
			}
		}
	}
	return nil
}

func authorizeTicket(w Workspace, a identity.User, id string) error {
	if err := authorizeTickets(w, a); err != nil {
		return err
	}
	t := getTicket(w, id)
	if t == nil || (a.Surface == identity.SurfaceCustomer && t.CustomerID != a.ID) {
		return ErrNotFound
	}
	return nil
}

func ticketSummary(w Workspace, t *support.Ticket, a identity.User) support.TicketSummary {
	view := t.TicketSummary
	if a.Surface == identity.SurfaceCustomer {
		view.Assignee = ""
		if view.DisplayRelatedLabel != "" {
			view.RelatedLabel = view.DisplayRelatedLabel
		} else if view.ItemID != "" {
			if display, ok := ticketRelatedLabel(ticketShipments(w, view.PurchaseID, true), view.ShipmentID, view.ItemID); ok {
				view.RelatedLabel = display
			} else {
				view.RelatedLabel = ""
			}
		}
		view.DisplayRelatedLabel = ""
	}
	return view
}

func validTicketStatus(status string) bool {
	switch status {
	case support.TicketNew, support.TicketInProgress, support.TicketWaiting, support.TicketClosed:
		return true
	}
	return false
}

func (s *Service) ListTickets(ctx context.Context, a identity.User, status, kind, query string, offset int) (TicketPage, error) {
	out := TicketPage{Tickets: []support.TicketSummary{}}
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return out, err
	}
	if err = authorizeTickets(w, a); err != nil {
		return out, err
	}
	if offset < 0 || !textBound(query, 120) || (status != "" && !validTicketStatus(status)) ||
		(kind != "" && kind != support.TicketGeneral && kind != support.TicketOrder) {
		return out, ErrInvalid
	}
	if w.Commerce == nil {
		return out, nil
	}
	query = strings.ToLower(normalizeDigits(query))
	var matches []support.TicketSummary
	for i := range w.Commerce.SupportTickets {
		t := &w.Commerce.SupportTickets[i]
		if (a.Surface == identity.SurfaceCustomer && t.CustomerID != a.ID) || (status != "" && t.Status != status) || (kind != "" && t.Kind != kind) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(t.Subject), query) && !strings.Contains(t.PurchaseNumber, query) && !strings.HasPrefix(t.ID, query) {
			continue
		}
		matches = append(matches, ticketSummary(w, t, a))
	}
	slices.SortFunc(matches, func(a, b support.TicketSummary) int {
		if order := b.UpdatedAt.Compare(a.UpdatedAt); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	if offset < len(matches) {
		end := min(offset+ticketPageSize, len(matches))
		out.Tickets = matches[offset:end]
		if end < len(matches) {
			out.NextOffset = end
		}
	}
	return out, nil
}

func ticketAssignees(w Workspace) []TicketOption {
	var staff []TicketOption
	for _, u := range w.Users {
		if a, ok := w.BackofficeIdentity(u); ok && u.Active && allowsAction(a, SupportTicketsManage) {
			staff = append(staff, TicketOption{ID: u.ID, Name: u.Name})
		}
	}
	slices.SortFunc(staff, func(a, b TicketOption) int { return strings.Compare(a.Name, b.Name) })
	return staff
}

func (s *Service) ReadTicket(ctx context.Context, a identity.User, id string, before int) (TicketDetail, error) {
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return TicketDetail{}, err
	}
	if err = authorizeTicket(w, a, id); err != nil {
		return TicketDetail{}, err
	}
	t := getTicket(w, id)
	end := len(t.Messages)
	if before < 0 || before > end {
		return TicketDetail{}, ErrInvalid
	}
	if before > 0 {
		end = before
	}
	start := max(0, end-ticketPageSize)
	view := TicketDetail{TicketSummary: ticketSummary(w, t, a), Messages: t.Messages[start:end], NextBefore: start}
	if a.Surface == identity.SurfaceBackoffice && before == 0 {
		view.Staff = ticketAssignees(w)
		if t.PurchaseID != "" {
			orders := map[string]bool{}
			for _, o := range w.Orders {
				if o.PurchaseID == t.PurchaseID && (t.ShipmentID == "" || o.ID == t.ShipmentID) {
					orders[o.ID] = true
				}
			}
			for _, c := range w.Cases {
				if orders[c.OrderID] && (t.ItemID == "" || c.ItemID == t.ItemID) {
					view.Cases = append(view.Cases, TicketOption{ID: c.ID, Name: c.Kind})
				}
			}
		}
	}
	return view, nil
}

func ticketPurchase(c *commerce.State, customer, identifier string) *commerce.Purchase {
	if c != nil && identifier != "" {
		for i := range c.Purchases {
			p := &c.Purchases[i]
			if p.UserID == customer && (p.ID == identifier || strconv.FormatInt(p.Number, 10) == identifier) {
				return p
			}
		}
	}
	return nil
}

func ticketShipments(w Workspace, purchase string, customer bool) []TicketShipment {
	out := []TicketShipment{}
	defs := definitions(w)
	for _, o := range w.Orders {
		if o.PurchaseID != purchase {
			continue
		}
		name := o.StoreDisplayName
		if name == "" {
			name = "مرسوله " + strconv.Itoa(len(out)+1)
		}
		row := TicketShipment{TicketOption: TicketOption{ID: o.ID, Name: name}, Items: []TicketOption{}}
		for _, line := range o.Items {
			title := line.Name
			if title == "" {
				title = "قلم سفارش"
			}
			label := line.VariantLabel
			if customer {
				label = line.DisplayVariantLabel
				if label == "" {
					label = historicalCustomerLabel(defs, line.VariantLabel)
				}
			}
			if label != "" {
				title += " · " + label
			}
			row.Items = append(row.Items, TicketOption{ID: line.ID, Name: title})
		}
		out = append(out, row)
	}
	return out
}

func (s *Service) ReadTicketOrder(ctx context.Context, a identity.User, identifier string) (TicketOrderContext, error) {
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return TicketOrderContext{}, err
	}
	if err = customerActor(w, a); err != nil {
		return TicketOrderContext{}, err
	}
	p := ticketPurchase(w.Commerce, a.ID, identifier)
	if p == nil {
		return TicketOrderContext{}, ErrNotFound
	}
	view := TicketOrderContext{PurchaseID: p.ID, PurchaseNumber: strconv.FormatInt(p.Number, 10),
		Shipments: ticketShipments(w, p.ID, true), Tickets: []support.TicketSummary{}}
	for i := range w.Commerce.SupportTickets {
		t := &w.Commerce.SupportTickets[i]
		if t.CustomerID == a.ID && t.PurchaseID == p.ID {
			view.Tickets = append(view.Tickets, ticketSummary(w, t, a))
		}
	}
	return view, nil
}

func (s *Service) CreateTicket(ctx context.Context, a identity.User, in CreateTicketInput, key string) (json.RawMessage, error) {
	in.Subject = strings.Join(strings.Fields(in.Subject), " ")
	in.Body = strings.TrimSpace(in.Body)
	if in.Subject == "" || !textBound(in.Subject, 120) || in.Body == "" || !textBound(in.Body, 2500) {
		return nil, ErrInvalid
	}
	authorize := func(w Workspace) error {
		if err := customerActor(w, a); err != nil {
			return err
		}
		if in.PurchaseID != "" && ticketPurchase(w.Commerce, a.ID, in.PurchaseID) == nil {
			return ErrNotFound
		}
		return nil
	}
	return s.mutateCommerceState(ctx, "support-create:"+a.ID, key, in, authorize, func(w *Workspace, id string, now time.Time) (any, error) {
		t := support.Ticket{CustomerID: a.ID, TicketSummary: support.TicketSummary{
			ID: id, Kind: support.TicketGeneral, Subject: in.Subject, Status: support.TicketNew, Version: 1, UpdatedAt: now,
		}}
		if in.PurchaseID == "" {
			if in.ShipmentID != "" || in.ItemID != "" {
				return nil, ErrInvalid
			}
		} else {
			p := ticketPurchase(w.Commerce, a.ID, in.PurchaseID)
			t.Kind, t.PurchaseID, t.PurchaseNumber = support.TicketOrder, p.ID, strconv.FormatInt(p.Number, 10)
			if in.ShipmentID != "" || in.ItemID != "" {
				label, ok := ticketRelatedLabel(ticketShipments(*w, p.ID, false), in.ShipmentID, in.ItemID)
				if !ok {
					return nil, ErrNotFound
				}
				t.ShipmentID, t.ItemID, t.RelatedLabel = in.ShipmentID, in.ItemID, label
				if in.ItemID != "" {
					public, _ := ticketRelatedLabel(ticketShipments(*w, p.ID, true), in.ShipmentID, in.ItemID)
					if public != label {
						t.DisplayRelatedLabel = public
					}
				}
			}
			for i := range w.Commerce.SupportTickets {
				existing := &w.Commerce.SupportTickets[i]
				if existing.CustomerID == a.ID && existing.PurchaseID == p.ID && existing.ShipmentID == t.ShipmentID &&
					existing.ItemID == t.ItemID && existing.Status != support.TicketClosed && strings.EqualFold(existing.Subject, t.Subject) {
					return TicketMutationResult{TicketSummary: ticketSummary(*w, existing, a), Existing: true}, nil
				}
			}
		}
		t.Messages = []support.TicketMessage{{ID: id, Author: "customer", Body: in.Body, CreatedAt: now}}
		w.Commerce.SupportTickets = append(w.Commerce.SupportTickets, t)
		commerceAudit(w, id, a, "support.ticket.created", t.ID, "", now)
		enqueueTicketNotice(w, t, id, false, now)
		return TicketMutationResult{TicketSummary: ticketSummary(*w, &t, a)}, nil
	}, nil, false)
}

func ticketRelatedLabel(shipments []TicketShipment, shipment, item string) (string, bool) {
	for _, row := range shipments {
		if row.ID != shipment {
			continue
		}
		if item == "" {
			return row.Name, true
		}
		for _, line := range row.Items {
			if line.ID == item {
				return row.Name + " · " + line.Name, true
			}
		}
	}
	return "", false
}

func (s *Service) ReplyTicket(ctx context.Context, a identity.User, ticket string, in TicketReplyInput, key string) (json.RawMessage, error) {
	in.Body = strings.TrimSpace(in.Body)
	if in.Body == "" || !textBound(in.Body, 2500) {
		return nil, ErrInvalid
	}
	return s.mutateCommerceState(ctx, "support-reply:"+string(a.Surface)+":"+a.ID+":"+ticket, key, in,
		func(w Workspace) error { return authorizeTicket(w, a, ticket) }, func(w *Workspace, id string, now time.Time) (any, error) {
			t := getTicket(*w, ticket)
			if t.Status == support.TicketClosed || t.Version != in.Version {
				return nil, ErrConflict
			}
			author := "support"
			if a.Surface == identity.SurfaceCustomer {
				author = "customer"
				if t.Status == support.TicketWaiting {
					t.Status = support.TicketInProgress
					enqueueTicketNotice(w, *t, id, true, now)
				}
			} else {
				t.Status = support.TicketWaiting
			}
			t.Messages = append(t.Messages, support.TicketMessage{ID: id, Author: author, Body: in.Body, CreatedAt: now})
			t.Version++
			t.UpdatedAt = now
			commerceAudit(w, id, a, "support.ticket.replied", t.ID, "", now)
			return TicketMutationResult{TicketSummary: ticketSummary(*w, t, a)}, nil
		}, nil, false)
}

func (s *Service) UpdateTicket(ctx context.Context, a identity.User, ticket string, in TicketUpdateInput, key string) (json.RawMessage, error) {
	if !validTicketStatus(in.Status) {
		return nil, ErrInvalid
	}
	return s.mutateCommerceState(ctx, "support-update:"+a.ID+":"+ticket, key, in, func(w Workspace) error {
		if err := requireCommerceAdmin(w, a, SupportTicketsManage); err != nil {
			return err
		}
		return authorizeTicket(w, a, ticket)
	}, func(w *Workspace, id string, now time.Time) (any, error) {
		t := getTicket(*w, ticket)
		if t.Status == support.TicketClosed || t.Version != in.Version {
			return nil, ErrConflict
		}
		if in.Assignee != "" && !slices.ContainsFunc(ticketAssignees(*w), func(u TicketOption) bool { return u.ID == in.Assignee }) {
			return nil, ErrInvalid
		}
		t.Assignee, t.Status = in.Assignee, in.Status
		t.UpdatedAt = now
		t.Version++
		commerceAudit(w, id, a, "support.ticket.updated", t.ID, t.Status, now)
		return TicketMutationResult{TicketSummary: ticketSummary(*w, t, a)}, nil
	}, nil, false)
}

func enqueueTicketNotice(w *Workspace, t support.Ticket, eventID string, reply bool, now time.Time) {
	event, title := BaleGeneralTicket, "تیکت جدید پشتیبانی"
	if t.Kind == support.TicketOrder {
		event, title = BaleOrderTicket, "تیکت جدید پیگیری سفارش"
	}
	if reply {
		if t.Kind == support.TicketOrder {
			event, title = BaleOrderReply, "پاسخ مشتری در پیگیری سفارش"
		} else {
			event, title = BaleGeneralReply, "پاسخ مشتری در تیکت پشتیبانی"
		}
	}
	enqueueBaleNotice(w, eventID, event, "چریوا\n"+title+"\nتیکت: "+t.ID, "/support-tickets/"+url.PathEscape(t.ID), 0, now)
}
