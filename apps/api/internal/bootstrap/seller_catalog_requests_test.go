package bootstrap_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
)

func TestSellerProposalHTTPMediaPrivacyAndDuplicateLink(t *testing.T) {
	h := bootstrap.NewHTTPHandler(config.Config{Environment: "test"})
	admin := login(t, h, "09000000001")
	seller := sellerLogin(t, h, "09120000012")
	other := sellerLogin(t, h, "09120000013")
	input := map[string]any{"action": "product.request.create", "store_id": "s1", "catalog": map[string]any{"name": "درخواست تکراری آزمون", "category_id": "c1", "model": "shared"}, "idempotency_key": "proposal"}
	productCall(t, h, "POST", "/seller/commands", seller, input, 204)
	var state backoffice.Workspace
	r := productCall(t, h, "GET", "/seller/workspace", seller, nil, 200)
	if err := json.Unmarshal(r.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	var id string
	for _, p := range state.Products {
		if p.RequestStoreID == "s1" {
			id = p.ID
		}
	}
	if id == "" {
		t.Fatal("missing draft")
	}
	productCall(t, h, "GET", "/seller/products/"+id+"/workspace", other, nil, 403)
	productCall(t, h, "GET", "/seller/products/"+id+"/workspace", admin, nil, 401)
	// Exercise the actual multipart seller route, not the backoffice upload route.
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("version", "1")
	_ = form.WriteField("idempotency_key", "photo")
	file, _ := form.CreateFormFile("file", "proposal.png")
	_, _ = file.Write(iconPNG(t, 8))
	_ = form.Close()
	req := httptest.NewRequest("POST", "/seller/catalog/product/"+id+"/icon", &body)
	req.Header.Set("Authorization", "Bearer "+seller)
	req.Header.Set("Content-Type", form.FormDataContentType())
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != 204 {
		t.Fatalf("upload: %d %s", res.Code, res.Body.String())
	}
	r = productCall(t, h, "GET", "/seller/products/"+id+"/workspace", seller, nil, 200)
	var pw backoffice.ProductWorkspace
	if err := json.Unmarshal(r.Body.Bytes(), &pw); err != nil {
		t.Fatal(err)
	}
	media := pw.Product.ImageID
	if media == "" {
		t.Fatal("missing image")
	}
	productCall(t, h, "GET", "/catalog/icons/"+media, "", nil, 404)
	productCall(t, h, "GET", "/seller/catalog/media/"+media, "", nil, 401)
	productCall(t, h, "GET", "/seller/catalog/media/"+media, other, nil, 403)
	preview := productCall(t, h, "GET", "/seller/catalog/media/"+media, seller, nil, 200)
	if preview.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("private media cached")
	}
	link := map[string]any{"action": "product.request.link", "target": id, "value": "p1", "reason": "همان محصول مشترک موجود", "version": pw.Product.Version, "idempotency_key": "link"}
	productCall(t, h, "POST", "/seller/commands", seller, link, 403)
	productCall(t, h, "POST", "/backoffice/commands", admin, link, 204)
	productCall(t, h, "POST", "/backoffice/commands", admin, link, 204)
	r = productCall(t, h, "GET", "/seller/products/"+id+"/workspace", seller, nil, 200)
	if err := json.Unmarshal(r.Body.Bytes(), &pw); err != nil {
		t.Fatal(err)
	}
	if pw.Product.LinkedProductID != "p1" || pw.Permissions.EditContent || len(pw.Permissions.CreateOfferStores) > 0 {
		t.Fatal("linked draft can be edited/sold", pw.Permissions)
	}
	productCall(t, h, "GET", "/catalog/icons/"+media, "", nil, 404)
}
