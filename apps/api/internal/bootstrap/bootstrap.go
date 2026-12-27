package bootstrap

import (
	"github.com/cherriva/marketplace/apps/api/internal/adapters/authmemory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficeidentity"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/backofficememory"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/locallog"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/neshan"
	"github.com/cherriva/marketplace/apps/api/internal/adapters/productemail"
	"github.com/cherriva/marketplace/apps/api/internal/application/auth"
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/application/customer"
	"github.com/cherriva/marketplace/apps/api/internal/application/operationlog"
	"github.com/cherriva/marketplace/apps/api/internal/application/seller"
	"github.com/cherriva/marketplace/apps/api/internal/config"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	httptransport "github.com/cherriva/marketplace/apps/api/internal/transport/http"
	"log/slog"
	"net/http"
	"strings"
)

func NewHTTPHandler(cfg config.Config) http.Handler {
	return NewHTTPHandlerWithRepository(cfg, backofficememory.New(backofficememory.Fixture()))
}

func NewHTTPHandlerWithRepository(cfg config.Config, repository backoffice.Repository, clocks ...backoffice.Clock) http.Handler {
	h, _ := newCatalogHandler(cfg, repository, nil, clocks...)
	return h
}
func NewHTTPHandlerWithPublicCache(cfg config.Config, repository backoffice.Repository, c *backoffice.PublicCache) http.Handler {
	h, _ := newCatalogHandler(cfg, repository, c)
	return h
}
func newCatalogHandler(cfg config.Config, repository backoffice.Repository, c *backoffice.PublicCache, clocks ...backoffice.Clock) (http.Handler, *backoffice.Service) {
	return newCatalogHandlerRuntime(cfg, repository, c, nil, clocks...)
}
func newCatalogHandlerRuntime(cfg config.Config, repository backoffice.Repository, c *backoffice.PublicCache, logs *OperationLogging, clocks ...backoffice.Clock) (http.Handler, *backoffice.Service) {
	if logs == nil {
		var err error
		logs, err = buildOperationLogging(cfg)
		if err != nil {
			panic("operation log directory must be private")
		}
	}
	store := authmemory.NewStore(nil)
	users := backofficeidentity.New(repository)
	notifier := authmemory.NewNotifier()
	testData := cfg.Environment == "local" || cfg.Environment == "test"
	var clock backoffice.Clock = authmemory.Clock{}
	if len(clocks) > 0 && clocks[0] != nil {
		clock = clocks[0]
	}
	workspace := backoffice.NewService(repository, clock, authmemory.Random{})
	var logScanner operationlog.Scanner
	if logs.Store != nil {
		logScanner = logs.Store
	}
	workspace.UseOperationLogs(logs.Recorder, logScanner, func() any {
		if logs.Store != nil {
			return map[string]any{"status": logs.Status, "recorder": logs.Recorder.Stats(), "storage": logs.Store.Stats()}
		}
		return map[string]any{"status": logs.Status, "recorder": logs.Recorder.Stats()}
	})
	if testData && cfg.CampaignPreview && cfg.WebSurface == "backoffice" && cfg.CampaignPreviewLogDir != "" {
		if dir, err := resolvedLogPath(cfg.CampaignPreviewLogDir); err == nil {
			options := locallog.DefaultOptions(dir)
			if cfg.BehaviorRetentionDays > 0 {
				options.BehaviorDays = cfg.BehaviorRetentionDays
			}
			if reader, err := locallog.OpenReader(options); err == nil {
				workspace.UseCampaignLogs(reader)
			}
		}
	}
	if err := workspace.ConfigureGatewaySettingsKey(cfg.PaymentGatewayKey); err != nil {
		panic("PAYMENT_GATEWAY_ENCRYPTION_KEY must be a base64-encoded 32-byte key")
	}
	workspace.ConfigureSMS(backoffice.SMSRuntime{
		APIKey: cfg.SMSIRAPIKey, TemplateID: cfg.SMSIRTemplateID,
		OTPParameter: cfg.SMSIROTPParameter,
	})
	sender := &runtimeOTPNotifier{service: workspace}
	if testData {
		sender.preview = notifier
	}
	var sessions auth.Sessions = store
	if persistent, ok := repository.(interface{ AuthSessions() auth.Sessions }); ok {
		sessions = persistent.AuthSessions()
	}
	service := auth.NewService(users, store, sessions, sender, authmemory.Clock{}, authmemory.Random{})
	handler := httptransport.NewAuthHandler(service, notifier, testData)
	if err := workspace.ConfigureGatewayCallbackBase(cfg.PaymentPublicBaseURL, testData); err != nil {
		panic("PAYMENT_PUBLIC_BASE_URL must be a valid public HTTPS origin (local HTTP only in local/test)")
	}
	workspace.UsePublicCache(c)
	workspace.ConfigureVitrines(cfg.StorefrontVitrineBaseDomain, cfg.StorefrontVitrineMainHosts)
	storefrontRoot := ""
	if cfg.WebSurface == "storefront" {
		storefrontRoot = cfg.WebRoot
	}
	homeWarmOrigin := cfg.StorefrontPublicBaseURL
	if homeWarmOrigin == "" {
		homeWarmOrigin = cfg.PaymentPublicBaseURL
	}
	if cfg.SMTPAddress != "" {
		sender, err := productemail.New(cfg.SMTPAddress, cfg.SMTPFrom, cfg.SMTPUser, cfg.SMTPPassword, cfg.SMTPImplicitTLS)
		if err == nil {
			err = workspace.ConfigureProductAlerts(sender, homeWarmOrigin, testData)
		}
		if err != nil {
			slog.Warn("product alerts email configuration is invalid")
		}
	}
	seoOrigin := ""
	if cfg.WebSurface == "storefront" {
		seoOrigin = homeWarmOrigin
	}
	seo := httptransport.NewStorefrontSEO(seoOrigin, testData).
		WithTorobFeedAlias(cfg.StorefrontVitrineMainHosts)
	review := cfg.Environment != "production"
	router := httptransport.RouterConfig{ProductDetail: httptransport.NewProductDetailHandler(workspace, storefrontRoot, review, seo), StaticRoot: cfg.WebRoot, Listing: httptransport.NewListingHandler(workspace, storefrontRoot, seo, review), StorefrontSurface: cfg.WebSurface == "storefront", Home: httptransport.NewHomeHandler(workspace, storefrontRoot, seo, review), Auth: handler, Backoffice: httptransport.NewBackofficeHandler(workspace, service), FinanceOperations: httptransport.NewFinanceOperationsHandler(workspace, service), FinanceBook: httptransport.NewFinanceBookHandler(workspace, service), FinanceReceivables: httptransport.NewFinanceReceivablesHandler(workspace, service), FinanceStatements: httptransport.NewFinanceStatementsHandler(workspace, service), FinanceReconciliation: httptransport.NewFinanceReconciliationHandler(workspace, service), FinanceCommissions: httptransport.NewFinanceCommissionsHandler(workspace, service), FinanceInternalCommissions: httptransport.NewFinanceInternalCommissionsHandler(workspace, service), FinanceSettlements: httptransport.NewFinanceSettlementsHandler(workspace, service), FinanceReports: httptransport.NewFinanceReportsHandler(workspace, service), CatalogIcons: httptransport.NewCatalogIconHandler(workspace, service), ProductWorkspace: httptransport.NewProductWorkspaceHandler(workspace, service), Banners: httptransport.NewBannerHandler(workspace, service), CORSAllowedOrigins: cfg.CORSAllowedOrigins, StrictTransport: cfg.Environment == "production"}
	router.Banners.ConfigureHomeWarmup(homeWarmOrigin, testData)
	if testData {
		router.SellerOffers = httptransport.NewSellerOffersHandler(seller.NewOffers(repository), service)
	}
	router.ProductReviews = httptransport.NewProductReviewsHandler(workspace, service)
	router.CustomerAccount = httptransport.NewCustomerAccountHandler(customer.NewAccounts(repository), service)
	router.ProductQA = httptransport.NewProductQAHandler(workspace, service)
	router.Commerce = httptransport.NewCommerceHandler(workspace, service)
	localVitrineBase := ""
	if testData {
		localVitrineBase = homeWarmOrigin
	}
	router.Vitrines = httptransport.NewVitrineHandler(workspace, service, localVitrineBase)
	workspace.ConfigureAddressMap(cfg.NeshanWebKey, cfg.NeshanServiceKey, cfg.AddressMapDailyLimit)
	router.AddressMap = httptransport.NewAddressMapHandler(workspace, service, func(key string) httptransport.ReverseGeocoder {
		return neshan.New(key)
	})
	next := httptransport.NewRouter(router)
	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if testData && cfg.CampaignPreview && router.StorefrontSurface && strings.HasPrefix(r.URL.Path, "/storefront/") &&
			r.Header.Get("Sec-GPC") != "1" {
			r = r.WithContext(operationlog.WithCampaign(r.Context(), r.Header.Get("X-Cherriva-Campaign")))
			if r.Method == http.MethodPost && r.URL.Path == "/storefront/activity/campaign-entry" &&
				operationlog.Campaign(r.Context()).First != "" {
				w.Header().Set("Cache-Control", "no-store")
				workspace.RecordCustomerActivity(r.Context(), "campaign.landed", "", nil)
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		if r.Method == "GET" && (strings.HasPrefix(r.URL.Path, "/storefront/products/") || r.URL.Path == "/storefront/catalog") {
			if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
				_, _ = service.Authenticate(r.Context(), strings.TrimPrefix(header, "Bearer "), identity.SurfaceCustomer)
			}
			workspace.AttachBehaviorSession(r.Context(), r.Header.Get("X-Cart-Token"))
		}
		next.ServeHTTP(w, r)
	})
	var surface http.Handler = root
	if router.StorefrontSurface {
		surface = seo.RedirectTorobFeedAlias(httptransport.VitrineMiddleware(workspace, cfg.StorefrontVitrineMainHosts, root, cfg.CORSAllowedOrigins))
	}
	return &loggedHandler{Handler: httptransport.OperationMiddleware(logs.Recorder, surface), logs: logs}, workspace
}
