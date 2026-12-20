package httptransport

import (
	"net/http"
	"strings"

	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
)

func financeRequestPath(r *http.Request) string {
	return strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/backoffice"), "/seller")
}

func financeRequestSurface(r *http.Request) identity.Surface {
	if strings.HasPrefix(r.URL.Path, "/backoffice/finance/") {
		return identity.SurfaceBackoffice
	}
	if strings.HasPrefix(r.URL.Path, "/seller/finance/") {
		return identity.SurfaceSeller
	}
	return identity.SurfaceFinance
}

func registerFinanceRoute(mux *http.ServeMux, pattern string, handler http.Handler) {
	method, path, _ := strings.Cut(pattern, " ")
	mux.Handle(pattern, handler)
	mux.Handle(method+" /backoffice"+path, handler)
}
