package backoffice

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/operationlog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

var ErrGatewayStartUnavailable = errors.New("gateway_start_unavailable")
var sqlStateCode = regexp.MustCompile("^[A-Z0-9]{5}$")

type GatewayStartFailure struct {
	At        time.Time `json:"at"`
	Stage     string    `json:"stage"`
	Code      string    `json:"code"`
	RequestID string    `json:"request_id,omitempty"`
}

type OrderPaymentFlowView struct {
	PlacedAt      time.Time             `json:"placed_at"`
	StartFailures []GatewayStartFailure `json:"start_failures"`
}

type gatewayPhaseError struct {
	phase string
	cause error
}

func (e *gatewayPhaseError) Error() string { return e.cause.Error() }
func (e *gatewayPhaseError) Unwrap() error { return e.cause }

func (s *Service) observeGatewayStartFailure(ctx context.Context, actor identity.User, purchaseID, stage string, err error) error {
	if err == nil {
		return nil
	}
	var sales *SalesRestrictionError
	switch {
	case errors.As(err, &sales), errors.Is(err, ErrInvalidMethod), errors.Is(err, ErrInvalid), errors.Is(err, ErrForbidden),
		errors.Is(err, ErrNotFound), errors.Is(err, ErrConflict):
		return err
	}
	var phase *gatewayPhaseError
	if errors.As(err, &phase) {
		stage = phase.phase
	}
	code := "operation_failed"
	var sqlError interface{ SQLState() string }
	switch {
	case errors.As(err, &sqlError) && sqlStateCode.MatchString(sqlError.SQLState()):
		code = "sqlstate_" + sqlError.SQLState()
	case errors.Is(err, context.DeadlineExceeded):
		code = "deadline_exceeded"
	case errors.Is(err, context.Canceled):
		code = "request_cancelled"
	case errors.Is(err, ErrGatewayKeyUnavailable):
		code = "gateway_key_unavailable"
	case errors.Is(err, ErrGatewayCallbackUnavailable):
		code = "gateway_callback_not_configured"
	}
	failure := GatewayStartFailure{At: s.clock.Now(), Stage: stage, Code: code, RequestID: operationlog.Context(ctx).RequestID}
	operationlog.Record(ctx, operationlog.Event{EventName: "gateway.payment-start.failed", Type: "technical", Severity: "error", Outcome: "failed",
		Stage: stage, EntityType: "purchase", EntityID: purchaseID, PurchaseID: purchaseID, ErrorCode: code})
	if repo, ok := s.repository.(interface {
		RecordGatewayStartFailure(context.Context, string, string, GatewayStartFailure) error
	}); ok {
		writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 750*time.Millisecond)
		defer cancel()
		// If storage is unavailable, the independent technical event remains available.
		_ = repo.RecordGatewayStartFailure(writeCtx, purchaseID, actor.ID, failure)
	}
	if errors.Is(err, ErrGatewayKeyUnavailable) || errors.Is(err, ErrGatewayCallbackUnavailable) {
		return err
	}
	return ErrGatewayStartUnavailable
}

func (s *Service) OrderPaymentFlow(ctx context.Context, actor identity.User, order string) (OrderPaymentFlowView, error) {
	w, err := s.snapshotWithoutBannerMedia(ctx)
	if err != nil {
		return OrderPaymentFlowView{}, err
	}
	a, err := orderWorkspaceActor(w, actor)
	if err != nil {
		return OrderPaymentFlowView{}, err
	}
	if !allowsAction(a, CommerceDepositsRead) {
		return OrderPaymentFlowView{}, ErrForbidden
	}
	p, err := requestPurchase(&w, order)
	if err != nil {
		return OrderPaymentFlowView{}, err
	}
	out := OrderPaymentFlowView{PlacedAt: p.CreatedAt, StartFailures: []GatewayStartFailure{}}
	if repo, ok := s.repository.(interface {
		GatewayStartFailures(context.Context, string) ([]GatewayStartFailure, error)
	}); ok {
		out.StartFailures, err = repo.GatewayStartFailures(ctx, p.ID)
	}
	return out, err
}
