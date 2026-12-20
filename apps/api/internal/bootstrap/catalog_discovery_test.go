package bootstrap_test

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/bootstrap"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
)

func TestIranMarketCatalogDiscoveryAndProductMetadata(t *testing.T) {
	w := listingFacetFixture(t)
	w.Products[0].Name = "گوشی \"آزمون\" <مدل>"
	w.Products[0].PublicCode = "chr-5555"
	w.Categories[0].Bindings = append(w.Categories[0].Bindings, catalog.AttributeBinding{AttributeID: "warranty", Axis: true, Position: 5})
	w.Attributes = append(w.Attributes, catalog.AttributeDefinition{ID: "warranty", Name: "گارانتی", Kind: "enum",
		Options: []string{"ضمانت شرکت آزمایشی"}, Groups: []catalog.AttributeValueGroup{{ID: "group", Name: "گارانتی ۱۲ ماهه", Values: []string{"ضمانت شرکت آزمایشی"}, Active: true}}})
	w.Variants[0].Values = append(w.Variants[0].Values, catalog.AttributeValue{AttributeID: "warranty", Value: "ضمانت شرکت آزمایشی"})
	w.Offers[0].Price, w.Offers[0].RegularPrice = 8000000, 10000000
	// Make the selected variant unambiguous in this fixture.
	for i := range w.Offers {
		if w.Offers[i].ProductID == "mobile" && w.Offers[i].VariantID != w.Variants[0].ID {
			w.Offers[i].Stock = 0
		}
	}
	w.Products = append(w.Products, catalog.Product{ID: "exclude-seo", Name: "کالای پنهان", CategoryID: "mobile", Status: "published", Content: &catalog.ProductContent{NoIndex: true}})
	for i := range 201 {
		w.Products = append(w.Products, catalog.Product{ID: fmt.Sprintf("archive-%03d", i), CategoryID: "mobile", Status: "published", Name: "کالا"})
	}
	root := t.TempDir()
	html := "<!doctype html><html><head><!--cherriva-page-meta:start--><!--cherriva-page-meta:end--></head><body></body></html>"
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte(html), 0600); err != nil {
		t.Fatal(err)
	}
	h := bootstrap.NewHTTPHandlerWithRepository(config.Config{Environment: "production", WebRoot: root, WebSurface: "storefront",
		StorefrontPublicBaseURL: schemaTestOrigin}, backofficememory.New(w))

	_, sitemap := readSEOSchema(t, h, "/sitemap.xml", 200)
	var doc struct {
		XMLName xml.Name `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
		URLs    []string `xml:"url>loc"`
	}
	if err := xml.Unmarshal([]byte(sitemap), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.URLs) <= 201 || !strings.Contains(sitemap, schemaTestOrigin+"/product/unavailable") ||
		!strings.Contains(sitemap, schemaTestOrigin+"/product/chr-5555") ||
		strings.Contains(sitemap, "/product/draft") || strings.Contains(sitemap, "/product/exclude-seo") {
		t.Fatal("incorrect sitemap product scope")
	}
	_, archive := readSEOSchema(t, h, "/products/archive", 200)
	if !strings.Contains(archive, "href=\"/products/archive?page=2\"") || strings.Contains(archive, "<script") {
		t.Fatal("archive needs a crawlable next page")
	}
	_, next := readSEOSchema(t, h, "/products/archive?page=2", 200)
	if !strings.Contains(next, "href=\"/product/chr-5555\"") || !strings.Contains(next, "&lt;مدل&gt;") {
		t.Fatal("archive omitted trailing products or failed to escape text")
	}
	readSEOSchema(t, h, "/products/archive?page=99999999", 404)
	_, robots := readSEOSchema(t, h, "/robots.txt", 200)
	if !strings.Contains(robots, "Sitemap: "+schemaTestOrigin+"/sitemap.xml") {
		t.Fatal(robots)
	}
	_, page := readSEOSchema(t, h, "/product/chr-5555", 200)
	for tag, value := range map[string]string{
		"product_title": "گوشی &#34;آزمون&#34; &lt;مدل&gt;", "product_id": "chr-5555",
		"product_price": "1000000", "product_off": "20", "product_available": "1",
		"product_category": "کالای دیجیتال,موبایل", "product_image": schemaTestOrigin + "/catalog/icons/" + backoffice.PublicReference("m", "home-photo"),
		"product_guarantee": "گارانتی ۱۲ ماهه",
	} {
		if !strings.Contains(page, "<meta property=\""+tag+"\" content=\""+value+"\">") {
			t.Errorf("missing metadata %s with value %s", tag, value)
		}
	}
	_, unavailable := readSEOSchema(t, h, "/product/unavailable", 200)
	if !strings.Contains(unavailable, "<meta property=\"product_available\" content=\"0\">") ||
		!strings.Contains(unavailable, "<meta property=\"product_price\" content=\"\">") {
		t.Fatal("unavailable product metadata advertises a price or stock")
	}
	_, noIndex := readSEOSchema(t, h, "/product/exclude-seo", 200)
	if strings.Contains(noIndex, "property=\"product_id\"") {
		t.Fatal("indexing exclusion ignored on product page")
	}
}
