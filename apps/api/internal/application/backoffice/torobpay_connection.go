package backoffice

import (
	"context"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

// TestTorobPayConnection checks saved merchant credentials without issuing a payment token.
func (s *Service) TestTorobPayConnection(ctx context.Context, actor identity.User) (GatewayConnectionCheck, error) {
	w, err := s.staffWorkspace(ctx, StaffStoreSettings)
	if err != nil {
		return GatewayConnectionCheck{}, err
	}
	if err = integrationAdmin(w, actor); err != nil {
		return GatewayConnectionCheck{}, err
	}
	settings, ok := configuredGateway(w, torobPayProvider)
	if !ok {
		return GatewayConnectionCheck{Message: "ابتدا اطلاعات اتصال ترب‌پی را وارد و ذخیره کنید."}, nil
	}
	credentials, err := s.readGatewayCredentials(settings)
	if err != nil {
		return GatewayConnectionCheck{}, err
	}
	if !torobPayCredentialsReady(credentials) {
		return GatewayConnectionCheck{Message: "شناسه و کلید پذیرنده و نام کاربری و رمز API را وارد و ذخیره کنید."}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, call, err := torobPayLogin(ctx, s.checkoutHTTP(), gatewayConnection{BaseURL: torobPayBaseURL, TorobCredentials: credentials})
	if err != nil {
		return GatewayConnectionCheck{Message: call.CustomerMessage, HTTPStatus: call.HTTPStatus}, nil
	}
	return GatewayConnectionCheck{Connected: true, Message: "احراز هویت ترب‌پی موفق بود.", HTTPStatus: call.HTTPStatus}, nil
}
