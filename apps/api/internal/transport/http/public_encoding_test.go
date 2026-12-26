package httptransport

import (
	"bytes"
	"compress/gzip"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicStaticGzipAndConditionalCatalog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "assets", "test-12345678.js")
	if err := os.Mkdir(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	source := []byte(strings.Repeat("const a = 1;\n", 250))
	if err := os.WriteFile(path, source, 0600); err != nil {
		t.Fatal(err)
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	_, _ = writer.Write(source)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".gz", compressed.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/assets/test-12345678.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	out := httptest.NewRecorder()
	staticSite(dir).ServeHTTP(out, req)
	if out.Code != 200 || out.Header().Get("Content-Encoding") != "gzip" || out.Header().Get("Vary") != "Accept-Encoding" || !bytes.Equal(out.Body.Bytes(), compressed.Bytes()) {
		t.Fatalf("unexpected compressed asset response %d %v", out.Code, out.Header())
	}
	req.Header.Set("Range", "bytes=0-8")
	out = httptest.NewRecorder()
	staticSite(dir).ServeHTTP(out, req)
	if out.Code != 206 || out.Header().Get("Content-Encoding") != "" || !bytes.Equal(out.Body.Bytes(), source[:9]) {
		t.Fatalf("uncompressed range failed %d %v", out.Code, out.Header())
	}
	payload := map[string]string{"name": strings.Repeat("لوازم جانبی ", 300)}
	api := httptest.NewRequest(http.MethodGet, "/storefront/catalog", nil)
	api.Header.Set("Accept-Encoding", "gzip")
	out = httptest.NewRecorder()
	writeCatalogJSON(out, api, payload)
	compressedTag := out.Header().Get("ETag")
	reader, err := gzip.NewReader(out.Body)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := io.ReadAll(reader)
	reader.Close()
	expected, _ := publicCatalogJSON(payload)
	if err != nil || !bytes.Equal(decoded, expected) {
		t.Fatal("gzip changes the JSON", err)
	}
	api.Header.Set("If-None-Match", compressedTag)
	out = httptest.NewRecorder()
	writeCatalogJSON(out, api, payload)
	if out.Code != 304 || out.Body.Len() != 0 {
		t.Fatal("conditional gzip response", out.Code)
	}
	api.Header.Del("Accept-Encoding")
	out = httptest.NewRecorder()
	writeCatalogJSON(out, api, payload)
	if out.Code != 200 || out.Header().Get("ETag") == compressedTag || out.Header().Get("Content-Encoding") != "" {
		t.Fatal("identity reused compressed ETag", out.Code, out.Header())
	}
}

func TestPublicStaticRejectsSensitiveFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{".env", "backup.sql", "debug.js.map", "openapi.json"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("sensitive"), 0600); err != nil {
			t.Fatal(err)
		}
		out := httptest.NewRecorder()
		staticSite(dir).ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/"+name, nil))
		if out.Code != http.StatusNotFound {
			t.Fatalf("sensitive static path %q returned %d", name, out.Code)
		}
	}
}

func TestCatalogCardThumbnailBoundsAndWhiteBackground(t *testing.T) {
	var original bytes.Buffer
	input := image.NewNRGBA(image.Rect(0, 0, 960, 600))
	if err := png.Encode(&original, input); err != nil {
		t.Fatal(err)
	}
	result, err := jpeg.Decode(bytes.NewReader(cardThumbnail(original.Bytes(), 480)))
	if err != nil || result.Bounds() != image.Rect(0, 0, 480, 300) {
		t.Fatalf("unexpected thumbnail: %v", err)
	}
	r, g, b, _ := result.At(200, 150).RGBA()
	if r < 65000 || g < 65000 || b < 65000 {
		t.Fatal("transparent image did not get a white card background")
	}
}
