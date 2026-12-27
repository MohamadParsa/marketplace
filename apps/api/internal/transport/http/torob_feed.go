package httptransport

import (
	"crypto/ed25519"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/golang-jwt/jwt/v5"
)

const torobFeedPath = "/torob/feed/products"
const torobFeedBodyLimit = 256 << 10
const torobLookupLimit = 500
const torobFeedPublicKey = `-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEAt6Mu4T0pBORY11W+QeM35UsmLO3vsf+6yKpFDEImFk0=
-----END PUBLIC KEY-----`

var productCampaignValue = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,120}$`)

func productCampaignParameter(name string) bool {
	return name == "utm_source" || name == "utm_medium" || name == "utm_campaign"
}

type torobFeedHandler struct {
	service *backoffice.Service
	seo     StorefrontSEO
	key     ed25519.PublicKey
}

func (h *ProductDetailHandler) torobFeed() http.Handler {
	parsed, _ := jwt.ParseEdPublicKeyFromPEM([]byte(torobFeedPublicKey))
	key, _ := parsed.(ed25519.PublicKey)
	return torobFeedHandler{service: h.service, seo: h.seo, key: key}
}

func torobFeedError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func (h torobFeedHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		torobFeedError(w, http.StatusMethodNotAllowed, "use POST for the Torob products feed")
		return
	}
	seo := h.seo.scoped(r.Context())
	if len(h.key) != ed25519.PublicKeySize || seo.origin == nil {
		torobFeedError(w, http.StatusServiceUnavailable, "product feed is unavailable")
		return
	}
	if !strings.EqualFold(r.Host, seo.origin.Host) || !validTorobFeedToken(r, h.key) {
		torobFeedError(w, http.StatusUnauthorized, "invalid Torob token")
		return
	}
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" || r.URL.RawQuery != "" {
		torobFeedError(w, http.StatusBadRequest, "send feed parameters as a JSON request body")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, torobFeedBodyLimit)
	query, message := readTorobFeedQuery(r.Body, seo.origin.Host)
	if message != "" {
		torobFeedError(w, http.StatusBadRequest, message)
		return
	}
	data, err := h.service.ReadTorobFeed(r.Context(), query)
	if err != nil {
		torobFeedError(w, http.StatusServiceUnavailable, "catalog is temporarily unavailable")
		return
	}
	data.Products = slices.Clone(data.Products)
	for i := range data.Products {
		p := &data.Products[i]
		p.URL = torobCampaignURL(seo.absolute(p.URL))
		p.Images = slices.Clone(p.Images)
		for j, image := range p.Images {
			p.Images[j] = seo.absolute(image)
		}
	}
	writeJSON(w, http.StatusOK, data)
}

func validTorobFeedToken(r *http.Request, key ed25519.PublicKey) bool {
	raw := r.Header.Values("X-Torob-Token")
	if len(raw) != 1 || raw[0] == "" || len(raw[0]) > 4096 {
		return false
	}
	for _, name := range []string{"X-Torob-Token-Version", "C-Torob-Token-Version"} {
		if values := r.Header.Values(name); len(values) > 0 && (len(values) != 1 || values[0] != "1") {
			return false
		}
	}
	claims := &jwt.RegisteredClaims{}
	token, err := jwt.ParseWithClaims(raw[0], claims, func(t *jwt.Token) (any, error) {
		return key, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}), jwt.WithAudience(r.Host),
		jwt.WithExpirationRequired(), jwt.WithNotBeforeRequired(), jwt.WithStrictDecoding())
	return err == nil && token.Valid && token.Header["v"] == float64(1) && len(claims.Audience) == 1
}

func readTorobFeedQuery(body io.Reader, host string) (backoffice.TorobFeedQuery, string) {
	var request map[string]json.RawMessage
	var q backoffice.TorobFeedQuery
	dec := json.NewDecoder(body)
	if err := dec.Decode(&request); err != nil || len(request) == 0 || dec.Decode(new(any)) != io.EOF {
		return q, "expected one non-empty JSON object"
	}
	if len(request) == 1 && request["page_uniques"] != nil {
		if json.Unmarshal(request["page_uniques"], &q.UniqueIDs) != nil || !validTorobLookup(q.UniqueIDs, 200) {
			return q, "page_uniques must be a non-empty list of product identifiers"
		}
		return q, ""
	}
	if len(request) == 1 && request["page_urls"] != nil {
		var links []string
		if json.Unmarshal(request["page_urls"], &links) != nil || !validTorobLookup(links, 1500) {
			return q, "page_urls must be a non-empty list of product URLs"
		}
		q.ProductPaths = []string{}
		for _, link := range links {
			path, valid := torobLookupPath(link, host)
			if !valid {
				return q, "page_urls must contain absolute HTTP or HTTPS URLs"
			}
			if path != "" {
				q.ProductPaths = append(q.ProductPaths, path)
			}
		}
		return q, ""
	}
	if json.Unmarshal(request["sort"], &q.Sort) != nil || q.Sort == "" {
		return q, "sort parameter is required for catalog pagination"
	}
	switch q.Sort {
	case backoffice.TorobDateAddedSort:
		if len(request) == 2 && json.Unmarshal(request["page"], &q.Page) == nil && q.Page > 0 {
			return q, ""
		}
		return q, "page and date_added_desc must be sent together"
	case backoffice.TorobProductIDSort:
		if len(request) == 1 {
			return q, ""
		}
		if len(request) == 2 && json.Unmarshal(request["cursor"], &q.Cursor) == nil && validTorobLookup([]string{q.Cursor}, 200) {
			return q, ""
		}
		return q, "product_id_desc accepts only an optional cursor"
	default:
		return q, "sort must be date_added_desc or product_id_desc"
	}
}

func validTorobLookup(values []string, maxLength int) bool {
	if len(values) == 0 || len(values) > torobLookupLimit {
		return false
	}
	for _, value := range values {
		if strings.TrimSpace(value) == "" || len(value) > maxLength {
			return false
		}
	}
	return true
}

func torobLookupPath(raw, host string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", false
	}
	if !strings.EqualFold(u.Host, host) || !strings.HasPrefix(u.Path, "/product/") {
		return "", true
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", false
	}
	for name := range q {
		if productCampaignParameter(name) {
			q.Del(name)
		}
	}
	if len(q) > 0 && (len(q) != 1 || len(q["variant"]) != 1 || q.Get("variant") == "") {
		return "", true
	}
	return projectCatalogURL((&url.URL{Path: strings.TrimSuffix(u.Path, "/"), RawQuery: q.Encode()}).String()), true
}

func torobCampaignURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() {
		return ""
	}
	q := u.Query()
	q.Set("utm_source", "torob")
	q.Set("utm_medium", "referral")
	q.Set("utm_campaign", "torob_product_feed")
	u.RawQuery = q.Encode()
	return u.String()
}
