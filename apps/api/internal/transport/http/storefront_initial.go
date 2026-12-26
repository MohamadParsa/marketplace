package httptransport

import (
	"html/template"
	"net/url"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
)

const initialContentMarker = "<!--cherriva-initial-content-->"
const mainHomeTitle = "خرید آنلاین کالای دیجیتال و طلا | چریوا"
const mainHomeDescription = "در چریوا کالاهای دیجیتال، لوازم جانبی و طلا را ببینید و قیمت، موجودی و شرایط فروشنده‌ها را مقایسه کنید."

type initialLink struct {
	Name string
	Path string
}

type initialContent struct {
	Title, Description, Image, Availability string
	Links, Products                         []initialLink
}

var initialTemplate = template.Must(template.New("initial-storefront").Parse(`<main class="sf-initial">
  <header><a href="/">خانهٔ فروشگاه</a></header>
  <article>
    <h1>{{.Title}}</h1>
    {{if .Image}}<figure><img src="{{.Image}}" alt="{{.Title}}" width="480" height="360" fetchpriority="high" decoding="async"></figure>{{end}}
    {{if .Description}}<p class="sf-initial-description">{{.Description}}</p>{{end}}
    {{if .Availability}}<p>{{.Availability}}</p>{{end}}
  </article>
  {{if .Links}}<nav aria-label="دسته‌ها و راهنمای خرید"><ul>{{range .Links}}<li><a href="{{.Path}}">{{.Name}}</a></li>{{end}}</ul></nav>{{end}}
  {{if .Products}}<section aria-label="محصولات"><h2>محصولات</h2><ul>{{range .Products}}<li><a href="{{.Path}}">{{.Name}}</a></li>{{end}}</ul></section>{{end}}
</main>`))

func renderInitialContent(body string, view initialContent) string {
	if !strings.Contains(body, initialContentMarker) {
		return body
	}
	var content strings.Builder
	if err := initialTemplate.Execute(&content, view); err != nil {
		return body
	}
	return strings.Replace(body, initialContentMarker, content.String(), 1)
}

func initialPath(path string) string {
	u, err := url.Parse(projectCatalogURL(path))
	if err != nil || u.Host != "" || u.IsAbs() || !strings.HasPrefix(u.Path, "/") ||
		strings.HasPrefix(u.Path, "//") || strings.Contains(u.Path, "\\") {
		return ""
	}
	return u.RequestURI()
}

func appendInitialLink(links []initialLink, title, path string) []initialLink {
	if path = initialPath(path); path != "" && strings.TrimSpace(title) != "" {
		return append(links, initialLink{Name: title, Path: path})
	}
	return links
}

func initialCategories(categories []backoffice.CatalogNav) []initialLink {
	var links []initialLink
	for _, category := range categories {
		if category.ParentID == "" {
			links = appendInitialLink(links, category.Name, category.URL)
		}
	}
	return links
}

func initialListing(d backoffice.ListingResult) initialContent {
	view := initialContent{Title: d.Title}
	if d.Category != nil {
		view.Description = d.Category.Description
	}
	for _, category := range d.Children {
		view.Links = appendInitialLink(view.Links, category.Name, category.URL)
	}
	for _, card := range d.Products {
		path, _, _ := strings.Cut(card.URL, "?")
		view.Products = appendInitialLink(view.Products, card.Name, path)
	}
	return view
}

func initialProduct(d backoffice.ProductDetail) initialContent {
	view := initialContent{Title: d.Name, Description: d.Content.ShortDescription}
	if strings.TrimSpace(view.Description) == "" {
		view.Description = d.Content.SEO.MetaDescription
	}
	if len(d.Gallery) > 0 {
		view.Image = initialPath(d.Gallery[0])
	}
	view.Links = appendInitialLink(view.Links, d.Category.Name, d.Category.URL)
	if d.Active {
		view.Availability = "فعلاً ناموجود"
		for _, offer := range d.Offers {
			if offer.ID == d.SelectedOfferID && offer.Available && !offer.Restricted && offer.Price != nil {
				view.Availability = "موجود"
				break
			}
		}
	}
	return view
}
