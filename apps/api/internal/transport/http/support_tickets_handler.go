package httptransport

import (
	"net/http"
	"strconv"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func (h *CommerceHandler) CustomerTickets(w http.ResponseWriter, r *http.Request) {
	h.supportTickets(w, r, identity.SurfaceCustomer)
}

func (h *CommerceHandler) StaffTickets(w http.ResponseWriter, r *http.Request) {
	h.supportTickets(w, r, identity.SurfaceBackoffice)
}

func (h *CommerceHandler) supportTickets(w http.ResponseWriter, r *http.Request, surface identity.Surface) {
	w.Header().Set("Cache-Control", "private, no-store")
	a, ok := h.actor(w, r, surface)
	if !ok {
		return
	}
	ctx := r.Context()
	id := r.PathValue("ticket")
	if r.Method == http.MethodGet {
		query := r.URL.Query()
		if purchase := r.PathValue("purchase"); purchase != "" {
			result, err := h.service.ReadTicketOrder(ctx, a, purchase)
			commerceResult(w, r, result, err)
			return
		}
		if id == "" {
			offset, err := ticketPageNumber(query.Get("offset"))
			if err != nil {
				commerceResult(w, r, nil, err)
				return
			}
			result, err := h.service.ListTickets(ctx, a, query.Get("status"), query.Get("kind"), query.Get("q"), offset)
			commerceResult(w, r, result, err)
			return
		}
		before, err := ticketPageNumber(query.Get("before"))
		if err != nil {
			commerceResult(w, r, nil, err)
			return
		}
		result, err := h.service.ReadTicket(ctx, a, id, before)
		commerceResult(w, r, result, err)
		return
	}
	key := r.Header.Get("Idempotency-Key")
	switch {
	case r.Method == http.MethodPatch:
		var in backoffice.TicketUpdateInput
		if commerceBody(w, r, &in) {
			result, err := h.service.UpdateTicket(ctx, a, id, in, key)
			commerceResult(w, r, result, err)
		}
	case id == "":
		var in backoffice.CreateTicketInput
		if commerceBody(w, r, &in) {
			result, err := h.service.CreateTicket(ctx, a, in, key)
			commerceResult(w, r, result, err)
		}
	default:
		var in backoffice.TicketReplyInput
		if commerceBody(w, r, &in) {
			result, err := h.service.ReplyTicket(ctx, a, id, in, key)
			commerceResult(w, r, result, err)
		}
	}
}

func ticketPageNumber(raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, backoffice.ErrInvalid
	}
	return value, nil
}
