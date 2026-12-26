package httptransport

import (
	"html"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
)

type publicInformation struct {
	slug, label, text string
}

func informationPages(b commerce.Business) []publicInformation {
	return []publicInformation{
		{"about", "آشنایی با چریوا", b.About},
		{"contact", "تماس با ما", b.Contact},
		{"shipping", "شرایط ارسال", b.ShippingPolicy},
		{"returns", "شرایط بازگشت", b.ReturnPolicy},
		{"terms", "قوانین خرید", b.Terms},
		{"privacy", "حریم خصوصی", b.Privacy},
	}
}

func (h *HomeHandler) Information(w http.ResponseWriter, r *http.Request) {
	business, err := h.service.PublicBusinessContent(r.Context())
	if err != nil {
		http.Error(w, "Storefront information unavailable", http.StatusServiceUnavailable)
		return
	}
	for _, page := range informationPages(business) {
		if page.slug == r.PathValue("slug") && strings.TrimSpace(page.text) != "" {
			h.serveInformation(w, r, page)
			return
		}
	}
	serveStorefrontShellStatus(w, r, h.root, http.StatusNotFound)
}

func (h *HomeHandler) serveInformation(w http.ResponseWriter, r *http.Request, page publicInformation) {
	raw, err := os.ReadFile(filepath.Join(h.root, "index.html"))
	if err != nil {
		http.Error(w, "Storefront build unavailable", http.StatusServiceUnavailable)
		return
	}
	body := string(vitrineHTML(r.Context(), raw))
	seo := h.seo.scoped(r.Context())
	title := previewBrandText(seo, page.label)
	description := previewDescription(page.text)
	path := "/info/" + page.slug
	meta := "<title>" + html.EscapeString(title) + "</title>\n<meta name=\"description\" content=\"" + html.EscapeString(description) + "\">"
	if address := seo.absolute(path); address != "" {
		meta += "\n<link rel=\"canonical\" href=\"" + html.EscapeString(address) + "\">"
		meta += seo.previewTags(path, title, description, "", "website")
	}
	if !h.review && h.seo.isCanonicalHost(r.Host) && r.URL.RequestURI() == path {
		body = robotsMeta.ReplaceAllString(body, "")
		meta += "\n" + storefrontIndexMeta
	}
	const start, end = "<!--cherriva-page-meta:start-->", "<!--cherriva-page-meta:end-->"
	a, z := strings.Index(body, start), strings.Index(body, end)
	if a < 0 || z < a {
		http.Error(w, "Storefront metadata template unavailable", http.StatusServiceUnavailable)
		return
	}
	body = body[:a] + meta + body[z+len(end):]
	view := initialContent{Title: title, Description: page.text}
	if page.slug == "contact" {
		view.Links = appendInitialLink(view.Links, "ثبت تیکت پشتیبانی", "/account/support")
	}
	body = renderInitialContent(body, view)
	writeStorefrontPage(w, r, http.StatusOK, body)
}
