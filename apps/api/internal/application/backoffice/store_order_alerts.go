package backoffice

import (
	"context"
	"encoding/json"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

type StoreOrderAlertMember struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Phone  string `json:"phone"`
}

type StoreOrderAlertView struct {
	commerce.StoreOrderAlertSettings
	Members      []StoreOrderAlertMember `json:"members"`
	CanWrite     bool                    `json:"can_write"`
	SMSAvailable bool                    `json:"sms_available"`
}

func storeOrderAlertSettings(w Workspace, storeID string) commerce.StoreOrderAlertSettings {
	if w.Commerce != nil && w.Commerce.Integrations != nil {
		return w.Commerce.Integrations.StoreOrderAlerts[storeID]
	}
	return commerce.StoreOrderAlertSettings{}
}

func validateStoreOrderAlertAccess(w Workspace, a identity.User, storeID string, write bool) (identity.User, error) {
	actor, err := storeAdmin(w, a, StoresRead)
	if err != nil || !allowsAction(actor, StoresMembersRead) || write && !allowsAction(actor, StoresWrite) {
		return identity.User{}, ErrForbidden
	}
	for _, store := range w.Stores {
		if store.ID == storeID {
			return actor, nil
		}
	}
	return identity.User{}, ErrNotFound
}

func storeOrderAlertMember(w Workspace, user User, storeID string) bool {
	return user.Active && accountPhone.MatchString(identity.NormalizePhone(user.Phone)) &&
		w.Access != nil && identity.AllowsStore(w.StoreMemberships, w.Access.Roles, w.Access.Grants, user.ID, storeID, "orders.read")
}

func (s *Service) storeOrderAlertView(w Workspace, actor identity.User, storeID string) StoreOrderAlertView {
	sms, smsErr := s.resolveSMSRuntime(smsSettings(w))
	policy := storeOrderAlertSettings(w, storeID)
	result := StoreOrderAlertView{
		StoreOrderAlertSettings: commerce.StoreOrderAlertSettings{Version: policy.Version, Recipients: []commerce.StoreOrderAlertRecipient{}},
		Members:                 []StoreOrderAlertMember{}, CanWrite: allowsAction(actor, StoresWrite),
		SMSAvailable: smsErr == nil && sms.APIKey != "" && orderSMSBinding(storedOrderSMSTemplates(w), sellerRegistrationSMS).TemplateID > 0,
	}
	members := make(map[string]bool)
	for _, membership := range w.StoreMemberships {
		if membership.StoreID == storeID {
			members[membership.UserID] = true
		}
	}
	for _, user := range w.Users {
		if members[user.ID] && storeOrderAlertMember(w, user, storeID) {
			result.Members = append(result.Members, StoreOrderAlertMember{user.ID, user.Name, identity.NormalizePhone(user.Phone)})
			if storeAlertIncludes(policy, user.ID) {
				result.Recipients = append(result.Recipients, commerce.StoreOrderAlertRecipient{UserID: user.ID, Channel: commerce.OrderAlertSMS})
			}
		}
	}
	sort.SliceStable(result.Members, func(i, j int) bool {
		return result.Members[i].Name < result.Members[j].Name
	})
	return result
}

func (s *Service) ReadStoreOrderAlerts(ctx context.Context, a identity.User, storeID string) (StoreOrderAlertView, error) {
	w, err := s.staffWorkspace(ctx, StaffStoreOrderAlerts)
	if err != nil {
		return StoreOrderAlertView{}, err
	}
	actor, err := validateStoreOrderAlertAccess(w, a, storeID, false)
	if err != nil {
		return StoreOrderAlertView{}, err
	}
	return s.storeOrderAlertView(w, actor, storeID), nil
}

func (s *Service) SaveStoreOrderAlerts(ctx context.Context, a identity.User, storeID string, in commerce.StoreOrderAlertSettings, key string) (json.RawMessage, error) {
	if in.Recipients == nil || in.Version < 0 {
		return nil, ErrInvalid
	}
	return s.mutateCommerceState(ctx, "store-order-alerts:"+a.ID+":"+storeID, key, in, func(w Workspace) error {
		_, err := validateStoreOrderAlertAccess(w, a, storeID, true)
		return err
	}, func(w *Workspace, id string, now time.Time) (any, error) {
		actor, _ := currentActor(*w, a)
		view := s.storeOrderAlertView(*w, actor, storeID)
		if view.Version != in.Version {
			return nil, ErrConflict
		}
		allowed := make(map[string]bool, len(view.Members))
		for _, member := range view.Members {
			allowed[member.UserID] = true
		}
		seen := make(map[string]bool, len(in.Recipients))
		for _, recipient := range in.Recipients {
			if seen[recipient.UserID] || !allowed[recipient.UserID] || recipient.Channel != commerce.OrderAlertSMS {
				return nil, ErrInvalid
			}
			seen[recipient.UserID] = true
		}
		if view.Version > 0 && slices.Equal(storeOrderAlertSettings(*w, storeID).Recipients, in.Recipients) {
			return view.StoreOrderAlertSettings, nil
		}
		settings := integrations(w)
		if settings.StoreOrderAlerts == nil {
			settings.StoreOrderAlerts = make(map[string]commerce.StoreOrderAlertSettings)
		}
		view.StoreOrderAlertSettings = commerce.StoreOrderAlertSettings{Version: in.Version + 1, Recipients: in.Recipients}
		settings.StoreOrderAlerts[storeID] = view.StoreOrderAlertSettings
		w.Audit = append(w.Audit, Audit{ID: id, Actor: a.ID, Target: storeID, Action: "store.order-alerts", At: now})
		return view.StoreOrderAlertSettings, nil
	}, nil, false)
}

func enqueueSellerOrderAlerts(w *Workspace, p commerce.Purchase, event commerce.OrderEvent, now time.Time) {
	if event.Action != "order.accepted" {
		return
	}
	first := slices.IndexFunc(p.Events, func(item commerce.OrderEvent) bool { return item.Action == "order.accepted" })
	if first < 0 || p.Events[first].ID != event.ID {
		return
	}
	seenStores := make(map[string]bool)
	for _, order := range w.Orders {
		if order.PurchaseID != p.ID || order.StoreID == "" || seenStores[order.StoreID] {
			continue
		}
		seenStores[order.StoreID] = true
		policy := storeOrderAlertSettings(*w, order.StoreID)
		name := order.StoreDisplayName
		if name == "" {
			for _, store := range w.Stores {
				if store.ID == order.StoreID {
					name = store.Name
					break
				}
			}
		}
		snapshot := orderSMSSnapshot(sellerRegistrationSMS, map[string]string{
			"site_name": smsSiteName(p), "order_number": strconv.FormatInt(p.Number, 10), "store_name": name,
		})
		seenPhones := make(map[string]bool)
		for _, member := range w.StoreMemberships {
			if member.StoreID != order.StoreID || !storeAlertIncludes(policy, member.UserID) {
				continue
			}
			for _, user := range w.Users {
				if user.ID != member.UserID || !storeOrderAlertMember(*w, user, order.StoreID) {
					continue
				}
				phone := identity.NormalizePhone(user.Phone)
				if seenPhones[phone] {
					break
				}
				seenPhones[phone] = true
				enqueueMessage(w, commerce.Message{
					ID: hashToken(p.ID + ":accepted:seller:" + order.StoreID + ":" + user.ID), Event: event.Action,
					PurchaseNumber: p.Number, Channel: commerce.OrderAlertSMS, Recipient: phone,
					RecipientUserID: user.ID, StoreID: order.StoreID, StoreOrderAlert: true, SMS: snapshot, CreatedAt: now,
				})
				break
			}
		}
	}
}

func storeAlertIncludes(policy commerce.StoreOrderAlertSettings, userID string) bool {
	return policy.Version == 0 || slices.ContainsFunc(policy.Recipients, func(r commerce.StoreOrderAlertRecipient) bool {
		return r.UserID == userID && (r.Channel == commerce.OrderAlertSMS || r.Channel == commerce.OrderAlertBale)
	})
}

func storeOrderAlertMaySend(w Workspace, m commerce.Message, user User) bool {
	return m.Event == "order.accepted" && m.Channel == commerce.OrderAlertSMS && !m.FallbackFromBale &&
		storeOrderAlertMember(w, user, m.StoreID) && storeAlertIncludes(storeOrderAlertSettings(w, m.StoreID), user.ID)
}
