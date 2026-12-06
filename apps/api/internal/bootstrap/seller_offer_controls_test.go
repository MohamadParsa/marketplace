package bootstrap_test

import (
	"encoding/json"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
)

func TestSellerOfferReviewHTTPPermissionsAndCurrentEvaluation(t *testing.T) {
	h := bootstrap.NewHTTPHandler(config.Config{Environment: "test"})
	admin := login(t, h, "09000000001")
	viewer := login(t, h, "09000000005")
	seller := sellerLogin(t, h, "09120000012")
	other := sellerLogin(t, h, "09120000013")
	settings := map[string]any{"action": "settings.seller-offers.set", "version": 0, "seller_offer_controls": map[string]int{"price_tolerance_bps": 1000, "discount_tolerance_bps": 200}, "idempotency_key": "controls"}
	productCall(t, h, "POST", "/seller/commands", seller, settings, 403)
	productCall(t, h, "POST", "/backoffice/commands", viewer, settings, 403)
	productCall(t, h, "POST", "/backoffice/commands", seller, settings, 401)
	productCall(t, h, "POST", "/backoffice/commands", admin, settings, 204)
	productCall(t, h, "POST", "/seller/commands", seller, map[string]any{"action": "offer.price.update", "target": "mob-a-black", "version": 1, "offer": map[string]int{"price": 150000000, "purchase_cost_rial": 90000000}, "idempotency_key": "propose"}, 204)
	r := productCall(t, h, "GET", "/backoffice/workspace", admin, nil, 200)
	var w backoffice.Workspace
	if err := json.Unmarshal(r.Body.Bytes(), &w); err != nil {
		t.Fatal(err)
	}
	if len(w.OfferRevisions) != 1 || w.OfferRevisions[0].CurrentEvaluation == nil {
		t.Fatal("missing review preview")
	}
	proposal := w.OfferRevisions[0]
	var pw backoffice.ProductWorkspace
	r = productCall(t, h, "GET", "/seller/products/mobile-sample/workspace", other, nil, 200)
	if err := json.Unmarshal(r.Body.Bytes(), &pw); err != nil {
		t.Fatal(err)
	}
	if len(pw.OfferRevisions) != 0 {
		t.Fatal("other seller request leaked")
	}
	approve := map[string]any{"action": "offer.review.approve", "target": proposal.ID, "version": 1, "value": proposal.CurrentEvaluation.Fingerprint, "reason": "تأیید قیمت با بررسی مرجع", "idempotency_key": "review"}
	productCall(t, h, "POST", "/seller/commands", seller, approve, 403)
	productCall(t, h, "POST", "/backoffice/commands", viewer, approve, 403)
	productCall(t, h, "POST", "/backoffice/commands", admin, approve, 204)
	productCall(t, h, "POST", "/backoffice/commands", admin, approve, 204)
	r = productCall(t, h, "GET", "/seller/products/mobile-sample/workspace", seller, nil, 200)
	if err := json.Unmarshal(r.Body.Bytes(), &pw); err != nil {
		t.Fatal(err)
	}
	if len(pw.OfferRevisions) != 1 || pw.OfferRevisions[0].State != "approved" {
		t.Fatal("review result missing")
	}
	for _, o := range pw.Offers {
		if o.ID == "mob-a-black" && o.Price != 150000000 {
			t.Fatal("price not applied")
		}
	}
}
