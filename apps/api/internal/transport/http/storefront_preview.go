package httptransport

import (
	"html"
	"net/http"
	"strings"
)

func previewDescription(value string) string {
	text := strings.Join(strings.Fields(value), " ")
	runes := []rune(text)
	if len(runes) > 160 {
		return strings.TrimSpace(string(runes[:159])) + "…"
	}
	return text
}

func previewBrandText(seo StorefrontSEO, title string) string {
	if seo.vitrine.ID != "" {
		return strings.ReplaceAll(title, "چریوا", seo.vitrine.Name)
	}
	return title
}

func (s StorefrontSEO) previewTags(path, title, description, image, pageType string) string {
	address := s.absolute(path)
	if address == "" || strings.TrimSpace(title) == "" {
		return ""
	}
	brand := s.vitrine.Name
	if brand == "" {
		brand = "چریوا"
	}
	var out strings.Builder
	add := func(attribute, field, content string) {
		if content != "" {
			out.WriteString("\n<meta " + attribute + "=\"" + field + "\" content=\"" + html.EscapeString(content) + "\">")
		}
	}
	description = previewDescription(description)
	add("property", "og:type", pageType)
	add("property", "og:locale", "fa_IR")
	add("property", "og:site_name", brand)
	add("property", "og:url", address)
	add("property", "og:title", title)
	add("property", "og:description", description)
	image = s.absolute(image)
	add("property", "og:image", image)
	if image != "" {
		add("property", "og:image:alt", title)
		add("name", "twitter:card", "summary_large_image")
	} else {
		add("name", "twitter:card", "summary")
	}
	add("name", "twitter:title", title)
	add("name", "twitter:description", description)
	add("name", "twitter:image", image)
	return out.String()
}

func writeStorefrontPage(w http.ResponseWriter, r *http.Request, status int, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Add("Vary", "Accept-Encoding")
	writePublicBody(w, status, []byte(body), len(body) >= 1024 && acceptsWorkspaceGzip(r.Header))
}
