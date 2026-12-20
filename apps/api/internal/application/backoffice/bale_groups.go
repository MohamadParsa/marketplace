package backoffice

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

const (
	BaleGeneralTicket   = "support.ticket.created"
	BaleOrderTicket     = "support.ticket.order-created"
	BaleGeneralReply    = "support.ticket.customer-replied"
	BaleOrderReply      = "support.ticket.order-customer-replied"
	BaleStockStoreZero  = "stock.store-zero"
	BaleStockGlobalZero = "stock.global-zero"
	BalePriceHigh       = "offer.price-high"
	BalePriceLow        = "offer.price-low"
	BaleDiscountOutlier = "offer.discount-outlier"
	BaleSettlementDue   = "finance.seller-settlement-due"
)

var baleChatIDPattern = regexp.MustCompile(`^-?[1-9][0-9]{0,19}$`)

type BaleGroupChange struct {
	Version int                `json:"version"`
	Group   commerce.BaleGroup `json:"group"`
	Remove  bool               `json:"remove,omitempty"`
}
type BaleGroupResult struct {
	Version int                `json:"version"`
	Group   commerce.BaleGroup `json:"group"`
	Removed bool               `json:"removed,omitempty"`
}

func legacyBaleGroupID(chatID string) string { return hashToken("bale-legacy:" + chatID) }

func effectiveBaleGroups(v *commerce.Integrations) []commerce.BaleGroup {
	if v.BaleGroups != nil {
		return v.BaleGroups
	}
	b := v.Bale
	if b.ChatID == "" {
		return []commerce.BaleGroup{}
	}
	events := append([]string{}, b.Events...)
	// Before group routing, these preferences included tickets of both kinds.
	if slices.Contains(events, BaleGeneralTicket) && !slices.Contains(events, BaleOrderTicket) {
		events = append(events, BaleOrderTicket)
	}
	if slices.Contains(events, BaleGeneralReply) && !slices.Contains(events, BaleOrderReply) {
		events = append(events, BaleOrderReply)
	}
	return []commerce.BaleGroup{{ID: legacyBaleGroupID(b.ChatID), Title: "گروه اطلاع‌رسانی فعلی", ChatID: b.ChatID, Events: events, Enabled: b.Enabled}}
}

func validBaleEvents(events []string) bool {
	seen := map[string]bool{}
	for _, event := range events {
		if seen[event] || !slices.Contains(BaleEventTypes, event) {
			return false
		}
		seen[event] = true
	}
	return true
}

func (s *Service) ChangeBaleGroup(ctx context.Context, a identity.User, in BaleGroupChange, key string) (json.RawMessage, error) {
	return s.mutateCommerceState(ctx, "bale-group:"+a.ID, key, in, func(w Workspace) error { return integrationAdmin(w, a) },
		func(w *Workspace, id string, now time.Time) (any, error) {
			v := integrations(w)
			if v.Version != in.Version {
				return nil, ErrConflict
			}
			groups := slices.Clone(effectiveBaleGroups(v))
			row := in.Group
			i := slices.IndexFunc(groups, func(g commerce.BaleGroup) bool { return g.ID == row.ID })
			if row.ID != "" && i < 0 || in.Remove && i < 0 {
				return nil, ErrNotFound
			}
			if in.Remove {
				row = groups[i]
				groups = slices.Delete(groups, i, i+1)
			} else {
				row.Title = strings.TrimSpace(row.Title)
				row.ChatID = strings.TrimSpace(row.ChatID)
				row.Events = append([]string{}, row.Events...)
				if row.Title == "" || !textBound(row.Title, 100) || !baleChatIDPattern.MatchString(row.ChatID) || !validBaleEvents(row.Events) {
					return nil, ErrInvalid
				}
				if row.Enabled && (v.Bale.EncryptedToken == "" || v.Bale.BackofficeURL == "" || len(row.Events) == 0) {
					return nil, ErrInvalid
				}
				for _, g := range groups {
					if g.ID == row.ID {
						continue
					}
					if g.ChatID == row.ChatID || slices.ContainsFunc(row.Events, func(event string) bool { return slices.Contains(g.Events, event) }) {
						return nil, ErrConflict
					}
				}
				if i < 0 || groups[i].ChatID != row.ChatID {
					row.ID = hashToken("bale-group:" + id)
				}
				if i < 0 {
					groups = append(groups, row)
				} else {
					groups[i] = row
				}
			}
			v.BaleGroups = groups
			if v.BaleGroups == nil {
				v.BaleGroups = []commerce.BaleGroup{}
			}
			v.Version++
			cancelObsoleteBaleMessages(w.Commerce.Messages, v, now)
			w.Audit = append(w.Audit, Audit{ID: id, Actor: a.ID, Action: "integrations.bale.group", Target: row.ID, At: now})
			return BaleGroupResult{Version: v.Version, Group: row, Removed: in.Remove}, nil
		}, nil, false)
}

func validBaleMessage(v *commerce.Integrations, m commerce.Message) bool {
	for _, g := range effectiveBaleGroups(v) {
		routeID := m.BaleGroupID
		if routeID == "" {
			routeID = legacyBaleGroupID(m.Recipient)
		}
		if g.Enabled && g.ID == routeID && g.ChatID == m.Recipient && slices.Contains(g.Events, m.Event) {
			return true
		}
	}
	return false
}

func cancelObsoleteBaleMessages(messages []commerce.Message, v *commerce.Integrations, now time.Time) {
	for i := range messages {
		m := &messages[i]
		if m.Channel == "bale" && (m.Status == "pending" || m.Status == "retry") && !validBaleMessage(v, *m) {
			m.Status = "cancelled"
			m.History = append(m.History, commerce.MessageAttempt{At: now, Outcome: "cancelled"})
		}
	}
}

func baleEventEnabled(w *Workspace, event string) bool {
	if w.Commerce == nil || w.Commerce.Integrations == nil {
		return false
	}
	for _, g := range effectiveBaleGroups(w.Commerce.Integrations) {
		if g.Enabled && slices.Contains(g.Events, event) {
			return true
		}
	}
	return false
}

func enqueueBaleNotice(w *Workspace, eventID, event, body, path string, purchase int64, now time.Time) {
	if w.Commerce == nil || w.Commerce.Integrations == nil {
		return
	}
	v := w.Commerce.Integrations
	for _, g := range effectiveBaleGroups(v) {
		if !g.Enabled || !slices.Contains(g.Events, event) {
			continue
		}
		enqueueMessage(w, commerce.Message{
			ID: hashToken(eventID + ":bale:" + g.ChatID), BaleGroupID: g.ID, Event: event, PurchaseNumber: purchase,
			Channel: "bale", Recipient: g.ChatID, Text: body + "\n" + v.Bale.BackofficeURL + path, CreatedAt: now,
		})
	}
}
