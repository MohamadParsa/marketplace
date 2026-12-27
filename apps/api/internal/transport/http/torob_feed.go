package httptransport

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/application/operationlog"
	"github.com/golang-jwt/jwt/v5"
)

const torobFeedPath = "/torob/feed/products"
const torobFeedBodyLimit = 256 << 10
const torobLookupLimit = 500
const torobKeyRefreshInterval = 15 * time.Second

var productCampaignValue = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,120}$`)

func productCampaignParameter(name string) bool {
	switch name {
	case "utm_source", "utm_medium", "utm_campaign", "utm_id", "utm_content", "utm_term":
		return true
	default:
		return false
	}
}

// WithTorobFeedAlias uses the non-www companion only when it is already
// registered as a main storefront host.
func (s StorefrontSEO) WithTorobFeedAlias(mainHosts string) StorefrontSEO {
	if s.origin == nil || s.origin.Scheme != "https" || s.origin.Port() != "" {
		return s
	}
	apex, hasWWW := strings.CutPrefix(strings.ToLower(s.origin.Hostname()), "www.")
	if !hasWWW || apex == "" {
		return s
	}
	for _, host := range strings.Split(mainHosts, ",") {
		if backoffice.VitrineHost(host) == apex {
			s.torobFeedAliasHost = apex
			break
		}
	}
	return s
}

// RedirectTorobFeedAlias keeps the public site canonical while exposing the
// feed directly on both registered hosts.
func (s StorefrontSEO) RedirectTorobFeedAlias(next http.Handler) http.Handler {
	if s.torobFeedAliasHost == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.EqualFold(r.Host, s.torobFeedAliasHost) || r.URL.Path == torobFeedPath {
			next.ServeHTTP(w, r)
			return
		}
		target := url.URL{Scheme: s.origin.Scheme, Host: s.origin.Host, Path: r.URL.Path,
			RawPath: r.URL.RawPath, RawQuery: r.URL.RawQuery, ForceQuery: r.URL.ForceQuery}
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, target.String(), http.StatusFound)
	})
}

type torobFeedHandler struct {
	service *backoffice.Service
	seo     StorefrontSEO
	loadKey func(context.Context) (ed25519.PublicKey, error)
	logAuth func(context.Context, string, int)
}

func (h *ProductDetailHandler) torobFeed() http.Handler {
	return torobFeedHandler{
		service: h.service, seo: h.seo,
		loadKey: cachedTorobFeedKey(h.service.TorobFeedVerificationKey),
		logAuth: newTorobFeedAuthLogger(slog.New(slog.NewJSONHandler(os.Stderr, nil))),
	}
}

func cachedTorobFeedKey(load func(context.Context) (ed25519.PublicKey, error)) func(context.Context) (ed25519.PublicKey, error) {
	var lock sync.Mutex
	var key ed25519.PublicKey
	var loadErr error
	var nextRefresh time.Time
	return func(ctx context.Context) (ed25519.PublicKey, error) {
		lock.Lock()
		defer lock.Unlock()
		if time.Now().Before(nextRefresh) {
			return key, loadErr
		}
		timeout, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		key, loadErr = load(timeout)
		nextRefresh = time.Now().Add(torobKeyRefreshInterval)
		if loadErr != nil {
			nextRefresh = time.Now().Add(time.Second)
		}
		return key, loadErr
	}
}

func newTorobFeedAuthLogger(console *slog.Logger) func(context.Context, string, int) {
	var lock sync.Mutex
	last := map[string]time.Time{}
	return func(ctx context.Context, reason string, status int) {
		event := operationlog.Event{
			EventName: "torob.feed.authentication", Type: "security", Severity: "warn", Outcome: "rejected",
			Provider: "torob", ProviderOperation: "product-feed", ErrorCode: reason, HTTPStatus: status,
		}
		if status >= 500 {
			event.Severity, event.Outcome = "error", "failed"
		}
		operationlog.Record(ctx, event)

		// The hosting console has a separate sink from the private operation log.
		lock.Lock()
		now := time.Now()
		if now.Sub(last[reason]) < time.Minute {
			lock.Unlock()
			return
		}
		last[reason] = now
		lock.Unlock()
		console.WarnContext(ctx, event.EventName, "error_code", event.ErrorCode,
			"http_status", status, "request_id", operationlog.Context(ctx).RequestID)
	}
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
	if seo.origin == nil {
		h.recordAuthFailure(r.Context(), "feed_origin_unavailable", http.StatusServiceUnavailable)
		torobFeedError(w, http.StatusServiceUnavailable, "product feed is unavailable")
		return
	}
	allowedHost := seo.origin.Host
	if seo.torobFeedAliasHost != "" && strings.EqualFold(r.Host, seo.torobFeedAliasHost) {
		allowedHost = seo.torobFeedAliasHost
	}
	token, reason := torobFeedCredentials(r, allowedHost)
	if reason != "" {
		h.recordAuthFailure(r.Context(), reason, http.StatusUnauthorized)
		torobFeedError(w, http.StatusUnauthorized, "invalid Torob token")
		return
	}
	key, err := h.loadKey(r.Context())
	if err != nil || len(key) != ed25519.PublicKeySize {
		h.recordAuthFailure(r.Context(), "verification_key_unavailable", http.StatusServiceUnavailable)
		torobFeedError(w, http.StatusServiceUnavailable, "product feed is unavailable")
		return
	}
	// The configured storefront must own the request host. Torob's signed
	// audience identifies the exact Host received on that request.
	if reason := torobFeedTokenFailure(token, r.Host, key); reason != "" {
		h.recordAuthFailure(r.Context(), reason, http.StatusUnauthorized)
		torobFeedError(w, http.StatusUnauthorized, "invalid Torob token")
		return
	}
	if kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); kind != "application/json" || r.URL.RawQuery != "" {
		torobFeedError(w, http.StatusBadRequest, "send feed parameters as a JSON request body")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, torobFeedBodyLimit)
	query, message := readTorobFeedQuery(r.Body, seo.origin.Host, seo.torobFeedAliasHost)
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
		p.URL = marketplaceCampaignURL(seo.absolute(p.URL), "torob")
		p.Images = slices.Clone(p.Images)
		for j, image := range p.Images {
			p.Images[j] = seo.absolute(image)
		}
	}
	writeMarketplaceFeedJSON(w, r, data)
}

func (h torobFeedHandler) recordAuthFailure(ctx context.Context, reason string, status int) {
	if h.logAuth != nil {
		h.logAuth(ctx, reason, status)
	}
}

func torobFeedCredentials(r *http.Request, host string) (string, string) {
	raw := r.Header.Values("X-Torob-Token")
	if len(raw) == 0 || len(raw) == 1 && raw[0] == "" {
		if len(r.Header.Values("X-Torob-Token-Version")) > 0 || len(r.Header.Values("C-Torob-Token-Version")) > 0 {
			return "", "token_missing_with_version_header"
		}
		return "", "token_header_missing"
	}
	if !strings.EqualFold(r.Host, host) {
		return "", "request_host_mismatch"
	}
	if len(raw) != 1 || len(raw[0]) > 4096 || strings.Count(raw[0], ".") != 2 {
		return "", "invalid_token_header"
	}
	for _, name := range []string{"X-Torob-Token-Version", "C-Torob-Token-Version"} {
		if values := r.Header.Values(name); len(values) > 0 && (len(values) != 1 || values[0] != "1") {
			return "", "unsupported_version_header"
		}
	}
	return raw[0], ""
}

func torobFeedTokenFailure(raw, host string, key ed25519.PublicKey) string {
	claims := &jwt.RegisteredClaims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(_ *jwt.Token) (any, error) {
		return key, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}), jwt.WithAudience(host),
		jwt.WithExpirationRequired(), jwt.WithNotBeforeRequired(), jwt.WithStrictDecoding())
	switch {
	case errors.Is(err, jwt.ErrTokenSignatureInvalid):
		return "signature_or_algorithm_invalid"
	case errors.Is(err, jwt.ErrTokenInvalidAudience):
		if len(claims.Audience) == 1 {
			if apex, hasWWW := strings.CutPrefix(host, "www."); hasWWW && claims.Audience[0] == apex {
				return "audience_apex_for_www"
			}
			if !strings.HasPrefix(host, "www.") && claims.Audience[0] == "www."+host {
				return "audience_www_for_apex"
			}
		}
		return "audience_mismatch"
	case errors.Is(err, jwt.ErrTokenExpired):
		return "token_expired"
	case errors.Is(err, jwt.ErrTokenNotValidYet):
		return "token_not_yet_valid"
	case errors.Is(err, jwt.ErrTokenRequiredClaimMissing):
		return "required_claim_missing"
	case err != nil || !token.Valid:
		return "invalid_token"
	case token.Header["v"] != float64(1):
		return "unsupported_token_version"
	case len(claims.Audience) != 1:
		return "audience_mismatch"
	default:
		return ""
	}
}

func readTorobFeedQuery(body io.Reader, host string, aliases ...string) (backoffice.TorobFeedQuery, string) {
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
			path, valid := torobLookupPath(link, host, aliases...)
			if !valid {
				return q, "page_urls must contain absolute HTTP or HTTPS URLs"
			}
			if path != "" {
				q.ProductPaths = append(q.ProductPaths, path)
			}
		}
		return q, ""
	}
	if len(request) == 1 && request["page"] != nil {
		q.Sort = backoffice.TorobDateAddedSort
	} else if json.Unmarshal(request["sort"], &q.Sort) != nil || q.Sort == "" {
		return q, "sort parameter is required for catalog pagination"
	}
	switch q.Sort {
	case backoffice.TorobDateAddedSort:
		if (len(request) == 1 || len(request) == 2) && json.Unmarshal(request["page"], &q.Page) == nil && q.Page > 0 {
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

func torobLookupPath(raw, host string, aliases ...string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", false
	}
	matchesHost := strings.EqualFold(u.Host, host) || slices.ContainsFunc(aliases, func(alias string) bool {
		return alias != "" && strings.EqualFold(u.Host, alias)
	})
	if !matchesHost || !strings.HasPrefix(u.Path, "/product/") {
		return "", true
	}
	q, err := url.ParseQuery(normalizeProductFeedQuery(u.RawQuery))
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

func marketplaceCampaignURL(raw, source string) string {
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() {
		return ""
	}
	q := u.Query()
	q.Set("utm_source", source)
	q.Set("utm_medium", "referral")
	q.Set("utm_campaign", source+"_product_feed")
	u.RawQuery = q.Encode()
	return u.String()
}
