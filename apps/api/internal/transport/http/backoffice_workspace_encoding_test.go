package httptransport

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
)

func TestWorkspaceCompressionPreservesJSON(t *testing.T) {
	state := backofficememory.Fixture()
	plain := httptest.NewRecorder()
	writeWorkspace(plain, httptest.NewRequest(http.MethodGet, "/backoffice/workspace", nil), state)
	for _, test := range []struct {
		accept string
		gzip   bool
	}{
		{"br, gzip, deflate", true},
		{"br, gzip; q=0.5", true},
		{"gzip;q=0, br", false},
	} {
		request := httptest.NewRequest(http.MethodGet, "/backoffice/workspace", nil)
		request.Header.Set("Accept-Encoding", test.accept)
		out := httptest.NewRecorder()
		writeWorkspace(out, request, state)
		if out.Code != http.StatusOK || out.Header().Get("Vary") != "Accept-Encoding" || (out.Header().Get("Content-Encoding") == "gzip") != test.gzip {
			t.Fatalf("unexpected response for %q: %d %v", test.accept, out.Code, out.Header())
		}
		data := out.Body.Bytes()
		if test.gzip {
			reader, err := gzip.NewReader(out.Body)
			if err != nil {
				t.Fatal(err)
			}
			data, err = io.ReadAll(reader)
			reader.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
		if !bytes.Equal(data, plain.Body.Bytes()) {
			t.Fatalf("response JSON changed for %q", test.accept)
		}
	}
}
