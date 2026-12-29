package httptransport

import (
	"github.com/cherriva/marketplace/apps/api/internal/application/backoffice"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type RouterConfig struct {
	Vitrines                   *VitrineHandler
	AddressMap                 *AddressMapHandler
	Commerce                   *CommerceHandler
	ProductQA                  *ProductQAHandler
	ProductDetail              *ProductDetailHandler
	ProductReviews             *ProductReviewsHandler
	Listing                    *ListingHandler
	StaticRoot                 string
	StorefrontSurface          bool
	Home                       *HomeHandler
	Auth                       *AuthHandler
	Backoffice                 *BackofficeHandler
	FinanceOperations          *FinanceOperationsHandler
	FinanceBook                *FinanceBookHandler
	FinanceReceivables         *FinanceReceivablesHandler
	FinanceStatements          *FinanceStatementsHandler
	FinanceReconciliation      *FinanceReconciliationHandler
	FinanceCommissions         *FinanceCommissionsHandler
	FinanceInternalCommissions *FinanceInternalCommissionsHandler
	FinanceSettlements         *FinanceSettlementsHandler
	FinanceReports             *FinanceReportsHandler
	CatalogIcons               *CatalogIconHandler
	ProductWorkspace           *ProductWorkspaceHandler
	Banners                    *BannerHandler
	SellerOffers               *SellerOffersHandler
	CustomerAccount            *CustomerAccountHandler
	CORSAllowedOrigins         string
	StrictTransport            bool
}

func NewRouter(cfg RouterConfig) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /storefront/vitrine", storefrontVitrine)
	if cfg.Vitrines != nil {
		cfg.Vitrines.Register(mux, !cfg.StorefrontSurface)
	}
	if !cfg.StorefrontSurface {
		mux.HandleFunc("POST /backoffice/auth/resolve-login", cfg.Auth.ResolveStaffLogin)
	}
	if h := cfg.AddressMap; h != nil {
		mux.HandleFunc("GET /storefront/account/address-map", h.Handle)
		mux.HandleFunc("POST /storefront/account/address-map/reverse", h.Handle)
	}
	if h := cfg.Commerce; h != nil {
		if cfg.StorefrontSurface {
			mux.HandleFunc("POST /storefront/activity/sms-campaign-entry", h.SMSCampaignEntry)
		}
		mux.HandleFunc("GET /backoffice/messages", h.MessageDelivery)
		mux.HandleFunc("GET /storefront/account/support-tickets", h.CustomerTickets)
		mux.HandleFunc("POST /storefront/account/support-tickets", h.CustomerTickets)
		mux.HandleFunc("GET /storefront/account/support-tickets/{ticket}", h.CustomerTickets)
		mux.HandleFunc("POST /storefront/account/support-tickets/{ticket}/reply", h.CustomerTickets)
		mux.HandleFunc("GET /storefront/account/orders/{purchase}/support", h.CustomerTickets)
		if !cfg.StorefrontSurface {
			mux.HandleFunc("GET /backoffice/support-tickets", h.StaffTickets)
			mux.HandleFunc("GET /backoffice/support-tickets/{ticket}", h.StaffTickets)
			mux.HandleFunc("POST /backoffice/support-tickets/{ticket}/reply", h.StaffTickets)
			mux.HandleFunc("PATCH /backoffice/support-tickets/{ticket}", h.StaffTickets)
		}
		mux.HandleFunc("GET /storefront/commerce/purchase-access", h.PurchaseAccess)
		mux.HandleFunc("GET /backoffice/commerce/purchase-policy", h.PurchasePolicy)
		mux.HandleFunc("POST /backoffice/commerce/purchase-policy", h.PurchasePolicy)
		mux.HandleFunc("GET /backoffice/integrations", h.IntegrationSettings)
		mux.HandleFunc("POST /backoffice/integrations", h.IntegrationSettings)
		if !cfg.StorefrontSurface {
			mux.HandleFunc("GET /backoffice/integrations/torob-feed", h.TorobFeedSettings)
			mux.HandleFunc("POST /backoffice/integrations/torob-feed", h.TorobFeedSettings)
			mux.HandleFunc("POST /backoffice/integrations/bale-groups", h.ChangeBaleGroup)
			mux.HandleFunc("GET /backoffice/stores/{id}/payment-methods", h.StorePayments)
			mux.HandleFunc("GET /backoffice/stores/{id}/payment-methods/products", h.StorePaymentProducts)
			mux.HandleFunc("POST /backoffice/stores/{id}/payment-methods", h.StorePayments)
			mux.HandleFunc("GET /seller/stores/payment-methods", h.StorePayments)
			mux.HandleFunc("GET /seller/stores/{id}/payment-methods", h.StorePayments)
			mux.HandleFunc("GET /seller/stores/{id}/payment-methods/products", h.StorePaymentProducts)
			mux.HandleFunc("POST /seller/stores/{id}/payment-methods", h.StorePayments)
			mux.HandleFunc("GET /backoffice/stores/{id}/order-alerts", h.StoreOrderAlerts)
			mux.HandleFunc("POST /backoffice/stores/{id}/order-alerts", h.StoreOrderAlerts)
			mux.HandleFunc("GET /backoffice/integrations/sms", h.SMSSettings)
			mux.HandleFunc("POST /backoffice/integrations/sms", h.SMSSettings)
			mux.HandleFunc("GET /backoffice/integrations/sms/templates", h.OrderSMSTemplates)
			mux.HandleFunc("POST /backoffice/integrations/sms/templates", h.OrderSMSTemplates)
		}
		mux.HandleFunc("GET /backoffice/integrations/address-map", h.AddressMapSettings)
		mux.HandleFunc("POST /backoffice/integrations/address-map", h.AddressMapSettings)
		mux.HandleFunc("POST /backoffice/observability/events/query", h.OperationReports)
		mux.HandleFunc("POST /backoffice/observability/audit/query", h.OperationReports)
		mux.HandleFunc("POST /backoffice/observability/funnel/query", h.OperationReports)
		mux.HandleFunc("POST /backoffice/observability/campaign/query", h.OperationReports)
		mux.HandleFunc("GET /backoffice/observability/stats", h.OperationReports)
		mux.HandleFunc("GET /backoffice/commerce/gateways", h.GatewaySettings)
		mux.HandleFunc("GET /backoffice/commerce/gateways/{provider}/credentials", h.GatewayCredentials)
		mux.HandleFunc("POST /backoffice/commerce/gateways/digipay/test-connection", h.TestDigipayConnection)
		mux.HandleFunc("POST /backoffice/commerce/gateways/torobpay/test-connection", h.TestTorobPayConnection)
		mux.HandleFunc("POST /backoffice/commerce/gateways", h.GatewaySettings)
		for _, route := range []string{"GET /backoffice/categories/{id}/axis-conversion", "POST /backoffice/axis-conversions/preview", "POST /backoffice/axis-conversions/prepare", "POST /backoffice/axis-conversions/apply"} {
			mux.HandleFunc(route, h.AxisConversion)
		}
		for _, path := range []string{"query", "save", "export"} {
			mux.HandleFunc("POST /backoffice/users/"+path, h.Users)
		}
		mux.HandleFunc("POST /backoffice/grids/export-authorize", h.AuthorizeExport)
		mux.HandleFunc("POST /seller/grids/export-authorize", h.AuthorizeExport)
		for _, route := range []string{"GET /storefront/account/recently-viewed", "POST /storefront/account/recently-viewed/{id}", "DELETE /storefront/account/recently-viewed/{id}", "DELETE /storefront/account/recently-viewed"} {
			mux.HandleFunc(route, publicCatalogHandler("p", h.RecentlyViewed))
		}
		for _, route := range []string{"GET /storefront/account/wishlist", "GET /storefront/account/wishlist/{id}", "PUT /storefront/account/wishlist/{id}", "DELETE /storefront/account/wishlist/{id}"} {
			mux.HandleFunc(route, publicCatalogHandler("p", h.Wishlist))
		}
		mux.HandleFunc("GET /storefront/commerce/config", h.Config)
		mux.HandleFunc("GET /storefront/account/product-alerts/{id}", h.ProductAlert)
		mux.HandleFunc("PUT /storefront/account/product-alerts/{id}", h.ProductAlert)
		mux.HandleFunc("POST /storefront/product-alerts/confirm", h.ConfirmProductAlertEmail)
		mux.HandleFunc("GET /storefront/business", h.Business)
		mux.HandleFunc("POST /storefront/cart/guest", h.CreateGuest)
		mux.HandleFunc("GET /storefront/cart", h.Cart)
		mux.HandleFunc("POST /storefront/cart", h.Cart)
		mux.HandleFunc("GET /payments/{provider}/callback", h.GatewayCallback)
		mux.HandleFunc("GET /payments/digipay/test", h.DigipaySimulator)
		mux.HandleFunc("POST /payments/digipay/callback", h.DigipayCallback)
		mux.HandleFunc("POST /payments/torobpay/callback", h.TorobPayCallback)
		mux.HandleFunc("GET /payments/torobpay/test", h.TorobPaySimulator)
		mux.HandleFunc("POST /payments/torobpay/test", h.TorobPaySimulator)
		// In-flight attempts still return to the URL registered with the provider.
		mux.HandleFunc("GET /storefront/payments/{provider}/callback", h.GatewayCallback)
		mux.HandleFunc("POST /storefront/payments/session", h.RestoreGatewaySession)
		mux.HandleFunc("POST /storefront/wallet/gateway-payments", h.StartWalletGatewayPayment)
		mux.HandleFunc("GET /payment-logos/{id}", h.PaymentLogo)
		if !cfg.StorefrontSurface {
			mux.HandleFunc("POST /backoffice/commerce/payment-logos", h.UploadPaymentLogo)
		}
		mux.HandleFunc("GET /storefront/checkout/pending-payments", h.PendingGatewayPayments)
		mux.HandleFunc("POST /storefront/checkout/purchases/{id}/gateway-payment", h.StartGatewayPayment)
		mux.HandleFunc("GET /storefront/account/orders/{number}/payment-result/{attempt}", h.OrderPaymentResult)
		mux.HandleFunc("GET /storefront/account/orders/{id}/invoice", h.orderPrint(identity.SurfaceCustomer, printInvoice))
		if !cfg.StorefrontSurface {
			mux.HandleFunc("GET /backoffice/order-workspace/{id}/invoice", h.orderPrint(identity.SurfaceBackoffice, printInvoice))
			mux.HandleFunc("POST /backoffice/order-workspace/invoices", h.orderPrint(identity.SurfaceBackoffice, printInvoice))
			mux.HandleFunc("GET /seller/checkout/orders/{id}/invoice", h.orderPrint(identity.SurfaceSeller, printInvoice))
			mux.HandleFunc("GET /seller/checkout/orders/{id}/postal-label", h.orderPrint(identity.SurfaceSeller, printPostalA5))
			mux.HandleFunc("GET /seller/checkout/orders/{id}/postal-label/thermal", h.orderPrint(identity.SurfaceSeller, printPostalThermal))
		}
		if !cfg.StorefrontSurface {
			mux.HandleFunc("GET /backoffice/commerce/orders/{id}/gateway-attempts/{attempt}", h.GatewayDiagnostics)
			mux.HandleFunc("GET /backoffice/commerce/orders/{id}/payment-flow", h.OrderPaymentFlow)
		}
		for _, route := range []string{"POST /storefront/cart/merge", "GET /storefront/account/addresses", "POST /storefront/account/addresses", "GET /storefront/checkout", "POST /storefront/checkout/preview", "POST /storefront/checkout/quotes", "POST /storefront/checkout/purchases", "GET /storefront/account/orders", "GET /storefront/account/orders/{id}", "POST /storefront/account/orders/{id}/cancel", "GET /storefront/wallet", "POST /storefront/wallet/deposits", "POST /storefront/wallet/refunds"} {
			mux.HandleFunc(route, h.Customer)
		}
		for _, route := range []string{"POST /backoffice/stores/{id}/eligibility", "POST /backoffice/stores/query", "POST /backoffice/stores/save", "POST /backoffice/stores/export", "GET /backoffice/stores/{id}/image", "POST /backoffice/stores/{id}/image", "DELETE /backoffice/stores/{id}/image"} {
			mux.HandleFunc(route, h.Stores)
		}
		for _, route := range []string{"GET /backoffice/commerce/sales", "PUT /backoffice/commerce/sales", "GET /backoffice/commerce/wallet/credits", "POST /backoffice/commerce/wallet/credits", "POST /backoffice/commerce/coupons/activate", "POST /backoffice/commerce/coupons/preview", "GET /backoffice/commerce/coupons", "POST /backoffice/commerce/coupons", "GET /backoffice/commerce", "GET /backoffice/commerce/settings", "PATCH /backoffice/commerce/settings", "POST /backoffice/commerce/deposits/review", "POST /backoffice/commerce/orders/confirm", "POST /backoffice/commerce/orders/cancel", "POST /backoffice/commerce/refunds/resolve"} {
			mux.HandleFunc(route, h.Admin)
		}
		mux.HandleFunc("POST /storefront/wallet/deposits/{id}/receipt", h.UploadReceipt)
		mux.HandleFunc("GET /storefront/wallet/receipts/{id}", h.Receipt)
		mux.HandleFunc("GET /backoffice/commerce/receipts/{id}", h.Receipt)
		mux.HandleFunc("GET /seller/checkout/orders", h.Seller)
		mux.HandleFunc("GET /storefront/checkout/shipping-options", h.ShippingChoices)
		for _, surface := range []string{"backoffice", "seller"} {
			mux.HandleFunc("GET /"+surface+"/gold-pricing", h.GoldPricing)
			mux.HandleFunc("POST /"+surface+"/gold-pricing", h.GoldPricing)
			mux.HandleFunc("GET /"+surface+"/shipments", h.Shipments)
			mux.HandleFunc("GET /"+surface+"/shipments/{id}", h.Shipments)
			mux.HandleFunc("GET /"+surface+"/orders/{id}/operations", h.OrderOperations)
			mux.HandleFunc("POST /"+surface+"/orders/{id}/operations", h.OrderOperations)
			mux.HandleFunc("GET /"+surface+"/orders/supply-overdue", h.SupplyOverdue)
			mux.HandleFunc("GET /"+surface+"/stores/shipping/capacity", h.ShippingCapacity)
			mux.HandleFunc("GET /"+surface+"/stores/shipping", h.StoreShipping)
			mux.HandleFunc("POST /"+surface+"/stores/shipping", h.StoreShipping)
			mux.HandleFunc("GET /"+surface+"/stores/preparation", h.StorePreparation)
			mux.HandleFunc("PUT /"+surface+"/stores/{id}/preparation", h.StorePreparation)
			mux.HandleFunc("POST /"+surface+"/stores/{id}/preparation/preview", h.StorePreparation)
		}
		mux.HandleFunc("POST /backoffice/stores/preparation/batch", h.StorePreparation)
		mux.HandleFunc("GET /storefront/account/orders/{id}/shipments/{order}", h.OrderOperations)
		mux.HandleFunc("POST /storefront/account/orders/{id}/shipments/{order}/receive", h.OrderOperations)
		for _, prefix := range []string{"/backoffice/purchases", "/seller/purchases", "/storefront/account/orders"} {
			mux.HandleFunc("GET "+prefix+"/{id}/history", h.OrderHistory)
			mux.HandleFunc("GET "+prefix+"/{id}/requests", h.OrderRequests)
			mux.HandleFunc("POST "+prefix+"/{id}/requests", h.OrderRequests)
		}
		mux.HandleFunc("POST /backoffice/order-requests/{request}/review", h.OrderRequestReview)
		mux.HandleFunc("POST /backoffice/order-requests/{request}/refund", h.OrderRequestRefund)
		mux.HandleFunc("GET /backoffice/purchases/{id}/payment-refunds", h.PaymentRefund)
		mux.HandleFunc("POST /backoffice/purchases/{id}/payment-refunds", h.PaymentRefund)
		mux.HandleFunc("POST /backoffice/purchases/{id}/payment-refunds/{refund}/check", h.CheckPaymentRefund)
		mux.HandleFunc("GET /backoffice/commerce/return-finance", h.ReturnFinance)
		mux.HandleFunc("POST /backoffice/order-requests/{request}/return-items", h.ReturnOrderItem)
		mux.HandleFunc("POST /seller/order-requests/{request}/return-items", h.ReturnOrderItem)
		mux.HandleFunc("GET /backoffice/order-workspace", h.OrderWorkspace)
		mux.HandleFunc("GET /backoffice/order-workspace/{id}", h.OrderWorkspace)
		mux.HandleFunc("GET /backoffice/procurement/missing", h.Procurement)
		mux.HandleFunc("GET /backoffice/order-workspace/{id}/procurement", h.Procurement)
		mux.HandleFunc("POST /backoffice/order-workspace/{id}/procurement", h.Procurement)
		mux.HandleFunc("GET /backoffice/shipping/methods", h.ShippingMethods)
		mux.HandleFunc("POST /backoffice/shipping/methods", h.ShippingMethods)
		mux.HandleFunc("PUT /backoffice/shipping/methods/{id}", h.ShippingMethods)
		mux.HandleFunc("GET /seller/checkout/orders/{id}", h.Seller)
	}
	if h := cfg.ProductQA; h != nil {
		mux.HandleFunc("GET /backoffice/product-questions", h.AdminList)
		mux.HandleFunc("GET /storefront/products/{id}/questions", publicCatalogHandler("p", h.Public))
		mux.HandleFunc("POST /storefront/products/{id}/questions", publicCatalogHandler("p", h.Ask))
		mux.HandleFunc("GET /backoffice/products/{id}/questions", h.Admin)
		mux.HandleFunc("POST /backoffice/products/{id}/questions/{question}", h.Admin)
	}
	if h := cfg.ProductReviews; h != nil {
		mux.HandleFunc("GET /storefront/products/{id}/reviews", publicCatalogHandler("p", h.Public))
		mux.HandleFunc("POST /storefront/products/{id}/reviews", publicCatalogHandler("p", h.Public))
		mux.HandleFunc("PATCH /storefront/products/{id}/reviews/{review}", publicCatalogHandler("p", h.Public))
		mux.HandleFunc("GET /backoffice/product-reviews", h.Admin)
		mux.HandleFunc("POST /backoffice/product-reviews/{id}/decisions", h.Admin)
	}
	if cfg.ProductDetail != nil {
		mux.HandleFunc("GET /storefront/products/{id}/sales", publicCatalogHandler("p", cfg.ProductDetail.SalesPrices))
		mux.HandleFunc("GET /storefront/products/{id}", publicCatalogHandler("p", cfg.ProductDetail.Read))
		mux.HandleFunc("GET /storefront/catalog/compare", cfg.ProductDetail.Compare)
		mux.HandleFunc("POST /storefront/products/{id}/selection", publicCatalogHandler("p", cfg.ProductDetail.Selection))
		if cfg.StorefrontSurface {
			mux.HandleFunc("GET /iranmarket/feed/products", cfg.ProductDetail.IranMarketFeed)
			mux.HandleFunc("GET "+emallsFeedPath, cfg.ProductDetail.EmallsFeed)
			mux.HandleFunc("POST "+emallsFeedPath, cfg.ProductDetail.EmallsFeed)
			mux.HandleFunc("GET /storefront/catalog/feed/{page}", cfg.ProductDetail.ProductFeed)
			torobFeed := cfg.ProductDetail.torobFeed()
			mux.Handle("POST "+torobFeedPath, torobFeed)
			mux.Handle("GET "+torobFeedPath, torobFeed)
			mux.HandleFunc("GET /product/{id}", publicCatalogHandler("p", cfg.ProductDetail.Page))
			mux.HandleFunc("GET /sitemap.xml", cfg.ProductDetail.Sitemap)
			mux.HandleFunc("GET /sitemap-pages.xml", cfg.ProductDetail.SitemapPages)
			mux.HandleFunc("GET /robots.txt", cfg.ProductDetail.Robots)
			mux.HandleFunc("GET /products/archive", cfg.ProductDetail.ProductArchive)
		}
	}

	if cfg.Listing != nil {
		mux.HandleFunc("GET /storefront/navigation", cfg.Listing.Navigation)
		mux.HandleFunc("GET /storefront/catalog", cfg.Listing.Read)
		mux.HandleFunc("GET /storefront/products/{id}/recommendations", publicCatalogHandler("p", cfg.Listing.ProductRecommendations))
		mux.HandleFunc("POST /storefront/cart/recommendations", cfg.Listing.CartRecommendations)
		mux.HandleFunc("GET /storefront/suggestions", cfg.Listing.Suggest)
		if cfg.StorefrontSurface {
			mux.HandleFunc("GET /category/{listingTail...}", cfg.Listing.Page)
			mux.HandleFunc("GET /brand/{listingTail...}", cfg.Listing.Page)
			mux.HandleFunc("GET /seller/{listingSeller}", cfg.Listing.Page)
			mux.HandleFunc("GET /search", publicCatalogHandler("c", cfg.Listing.Page))
			mux.HandleFunc("GET /offers", publicCatalogHandler("c", cfg.Listing.Page))
		}
	}
	if cfg.Home != nil {
		mux.HandleFunc("GET /storefront/home", cfg.Home.Read)
		if cfg.StorefrontSurface && cfg.Home.root != "" {
			mux.HandleFunc("GET /{$}", cfg.Home.Page)
			mux.HandleFunc("GET /info/{slug}", cfg.Home.Information)
		}
	}
	mux.HandleFunc("GET /health/live", health("ok"))
	mux.HandleFunc("GET /health/ready", health("ready"))
	if cfg.Banners != nil {
		mux.HandleFunc("GET /backoffice/banners", cfg.Banners.List)
		mux.HandleFunc("GET /backoffice/home-sections", cfg.Banners.HomeSections)
		mux.HandleFunc("POST /backoffice/home-cache/refresh", cfg.Banners.RefreshHomeCache)
		mux.HandleFunc("POST /backoffice/banners/{id}/media/{slot}", cfg.Banners.Upload)
		mux.HandleFunc("POST /backoffice/home-sections/{id}/media/{slot}", cfg.Banners.Upload)
		mux.HandleFunc("GET /backoffice/banner-media/{id}", func(w http.ResponseWriter, r *http.Request) {
			r.SetPathValue("access", "private")
			cfg.Banners.Media(w, r)
		})
		mux.HandleFunc("GET /content/banners", cfg.Banners.PublicList)
		mux.HandleFunc("GET /content/banners/{id}/view", cfg.Banners.View)
		mux.HandleFunc("GET /content/banner-media/{id}", publicCatalogHandler("m", cfg.Banners.Media))
	}
	if cfg.Backoffice != nil {
		mux.Handle("GET /backoffice/workspace", cfg.Backoffice)
		mux.Handle("GET /backoffice/catalog/availability", cfg.Backoffice)
		mux.Handle("POST /backoffice/commands", cfg.Backoffice)
		mux.Handle("GET /backoffice/catalog/product-seo/preview", cfg.Backoffice)
		mux.Handle("GET /seller/workspace", cfg.Backoffice)
		mux.Handle("POST /seller/commands", cfg.Backoffice)
		mux.Handle("GET /finance/workspace", cfg.Backoffice)
		mux.Handle("POST /finance/commands", cfg.Backoffice)
	}
	if cfg.FinanceOperations != nil {
		mux.Handle("POST /finance/operations", cfg.FinanceOperations)
	}
	if cfg.FinanceBook != nil {
		registerFinanceRoute(mux, "GET /finance/books", cfg.FinanceBook)
		registerFinanceRoute(mux, "POST /finance/books/accounts", cfg.FinanceBook)
		registerFinanceRoute(mux, "POST /finance/books/entries", cfg.FinanceBook)
		registerFinanceRoute(mux, "POST /finance/books/accounts/{id}/edit", cfg.FinanceBook)
		registerFinanceRoute(mux, "POST /finance/books/entries/{id}/edit", cfg.FinanceBook)
		registerFinanceRoute(mux, "POST /finance/books/entries/{id}/cancel", cfg.FinanceBook)
		registerFinanceRoute(mux, "POST /finance/books/entries/{id}/post", cfg.FinanceBook)
		registerFinanceRoute(mux, "POST /finance/books/entries/{id}/reverse", cfg.FinanceBook)
		registerFinanceRoute(mux, "POST /finance/books/entries/{id}/adjust", cfg.FinanceBook)
	}
	if cfg.FinanceReceivables != nil {
		registerFinanceRoute(mux, "GET /finance/gateway-contracts", cfg.FinanceReceivables)
		registerFinanceRoute(mux, "POST /finance/gateway-contracts", cfg.FinanceReceivables)
		registerFinanceRoute(mux, "POST /finance/gateway-contracts/preview", cfg.FinanceReceivables)
		registerFinanceRoute(mux, "GET /finance/receivables", cfg.FinanceReceivables)
		registerFinanceRoute(mux, "POST /finance/receivables/{id}/reproject", cfg.FinanceReceivables)
	}
	if cfg.FinanceStatements != nil {
		registerFinanceRoute(mux, "GET /finance/statements", cfg.FinanceStatements)
		registerFinanceRoute(mux, "POST /finance/statements/preview", cfg.FinanceStatements)
		registerFinanceRoute(mux, "POST /finance/statements/import", cfg.FinanceStatements)
		registerFinanceRoute(mux, "POST /finance/statements/batches/{id}/cancel", cfg.FinanceStatements)
	}
	if cfg.FinanceReconciliation != nil {
		registerFinanceRoute(mux, "GET /finance/reconciliation", cfg.FinanceReconciliation)
		registerFinanceRoute(mux, "GET /finance/reconciliation/suggestions", cfg.FinanceReconciliation)
		registerFinanceRoute(mux, "POST /finance/reconciliation/allocate", cfg.FinanceReconciliation)
		registerFinanceRoute(mux, "POST /finance/reconciliation/allocations/{id}/cancel", cfg.FinanceReconciliation)
	}
	if cfg.FinanceCommissions != nil {
		registerFinanceRoute(mux, "GET /finance/commission-profiles", cfg.FinanceCommissions)
		registerFinanceRoute(mux, "POST /finance/commission-profiles", cfg.FinanceCommissions)
		registerFinanceRoute(mux, "POST /finance/commission-items", cfg.FinanceCommissions)
		registerFinanceRoute(mux, "POST /finance/commission-items/{id}/delete", cfg.FinanceCommissions)
		registerFinanceRoute(mux, "GET /finance/commission-rates", cfg.FinanceCommissions)
		registerFinanceRoute(mux, "POST /finance/commission-rates", cfg.FinanceCommissions)
		registerFinanceRoute(mux, "GET /finance/commissions", cfg.FinanceCommissions)
		registerFinanceRoute(mux, "POST /finance/commissions/calculate", cfg.FinanceCommissions)
		registerFinanceRoute(mux, "POST /finance/commissions/adjustments", cfg.FinanceCommissions)
	}
	if cfg.FinanceInternalCommissions != nil {
		registerFinanceRoute(mux, "GET /finance/internal-commission-rates", cfg.FinanceInternalCommissions)
		registerFinanceRoute(mux, "POST /finance/internal-commission-rates", cfg.FinanceInternalCommissions)
		registerFinanceRoute(mux, "POST /finance/internal-commission-assignments", cfg.FinanceInternalCommissions)
		registerFinanceRoute(mux, "GET /finance/internal-commissions", cfg.FinanceInternalCommissions)
		registerFinanceRoute(mux, "POST /finance/internal-commissions/calculate", cfg.FinanceInternalCommissions)
		registerFinanceRoute(mux, "POST /finance/internal-commissions/adjustments", cfg.FinanceInternalCommissions)
	}
	if cfg.FinanceSettlements != nil {
		registerFinanceRoute(mux, "GET /finance/directory", cfg.FinanceSettlements)
		registerFinanceRoute(mux, "GET /finance/seller-policies", cfg.FinanceSettlements)
		registerFinanceRoute(mux, "POST /finance/seller-policies", cfg.FinanceSettlements)
		registerFinanceRoute(mux, "GET /finance/settlements", cfg.FinanceSettlements)
		mux.Handle("POST /backoffice/finance/manual-payouts", cfg.FinanceSettlements)
		mux.Handle("GET /backoffice/finance/settlement-payments/{id}/receipt", cfg.FinanceSettlements)
		mux.Handle("GET /seller/finance/settlement-payments/{id}/receipt", cfg.FinanceSettlements)
		registerFinanceRoute(mux, "POST /finance/settlements", cfg.FinanceSettlements)
		registerFinanceRoute(mux, "POST /finance/settlements/{id}/approve", cfg.FinanceSettlements)
		registerFinanceRoute(mux, "POST /finance/settlements/{id}/edit", cfg.FinanceSettlements)
		registerFinanceRoute(mux, "POST /finance/settlements/{id}/cancel", cfg.FinanceSettlements)
		registerFinanceRoute(mux, "POST /finance/settlements/{id}/payments", cfg.FinanceSettlements)
	}
	if cfg.FinanceReports != nil {
		mux.Handle("GET /finance/reports", cfg.FinanceReports)
		mux.Handle("GET /backoffice/finance/reports", cfg.FinanceReports)
		mux.Handle("GET /backoffice/finance/dashboard", cfg.FinanceReports)
		mux.Handle("GET /seller/finance/reports", cfg.FinanceReports)
	}
	if cfg.ProductWorkspace != nil {
		for _, surface := range []string{"backoffice", "seller"} {
			mux.Handle("GET /"+surface+"/products/{id}/workspace", cfg.ProductWorkspace)
			mux.Handle("GET /"+surface+"/products/{id}/resolve", cfg.ProductWorkspace)
		}
	}
	if cfg.CatalogIcons != nil {
		mux.HandleFunc("GET /catalog/icons/{id}", publicCatalogHandler("m", cfg.CatalogIcons.Read))
		mux.HandleFunc("GET /backoffice/catalog/media/{id}", cfg.CatalogIcons.Preview)
		mux.HandleFunc("GET /seller/catalog/media/{id}", cfg.CatalogIcons.Preview)
		mux.HandleFunc("POST /seller/catalog/{kind}/{target}/icon", cfg.CatalogIcons.Upload)
		mux.HandleFunc("POST /backoffice/catalog/{kind}/{target}/icon", cfg.CatalogIcons.Upload)
	}
	if cfg.SellerOffers != nil {
		mux.Handle("GET /seller/stores/{storeID}/offers", cfg.SellerOffers)
		mux.Handle("PUT /seller/stores/{storeID}/offers/{offerID}/stock", cfg.SellerOffers)
	}
	if cfg.CustomerAccount != nil {
		mux.Handle("GET /storefront/account/profile", cfg.CustomerAccount)
		mux.HandleFunc("PATCH /storefront/account/profile", cfg.Auth.UpdateProfile(identity.SurfaceCustomer))
		mux.Handle("GET /storefront/account/purchases", cfg.CustomerAccount)
		mux.HandleFunc("POST /storefront/auth/request-otp", cfg.Auth.RequestOTP(identity.SurfaceCustomer))
		mux.HandleFunc("POST /storefront/auth/verify-otp", cfg.Auth.VerifyOTP(identity.SurfaceCustomer))
		mux.HandleFunc("POST /storefront/auth/password-login", cfg.Auth.PasswordLogin(identity.SurfaceCustomer))
		mux.HandleFunc("POST /storefront/auth/complete-password", cfg.Auth.CompleteTemporaryPassword(identity.SurfaceCustomer))
		mux.HandleFunc("GET /storefront/account/me", cfg.Auth.Profile(identity.SurfaceCustomer))
		mux.HandleFunc("POST /storefront/auth/password-recovery/request-otp", cfg.Auth.RequestRecoveryOTP(identity.SurfaceCustomer))
		mux.HandleFunc("POST /storefront/auth/password-recovery/reset", cfg.Auth.RecoverPassword(identity.SurfaceCustomer))
		mux.HandleFunc("POST /storefront/auth/recover/request-otp", cfg.Auth.RequestRecoveryOTP(identity.SurfaceCustomer))
		mux.HandleFunc("POST /storefront/auth/recover/reset", cfg.Auth.RecoverPassword(identity.SurfaceCustomer))
		mux.HandleFunc("POST /storefront/auth/logout", cfg.Auth.Logout(identity.SurfaceCustomer))
	}
	root := cfg.StaticRoot
	if root == "" {
		root = os.Getenv("WEB_ROOT")
	}
	if root != "" {
		if cfg.StorefrontSurface {
			mux.Handle("GET /", staticSiteWithRoutes(root, storefrontClientRoute))
		} else {
			mux.Handle("GET /", staticSite(root))
		}
	} else {
		mux.HandleFunc("GET /{$}", health("marketplace-api"))
	}
	mux.HandleFunc("POST /backoffice/auth/request-otp", cfg.Auth.RequestOTP(identity.SurfaceBackoffice))
	mux.HandleFunc("POST /backoffice/auth/verify-otp", cfg.Auth.VerifyOTP(identity.SurfaceBackoffice))
	mux.HandleFunc("POST /backoffice/auth/complete-password", cfg.Auth.CompleteTemporaryPassword(identity.SurfaceBackoffice))
	mux.HandleFunc("POST /backoffice/auth/password-login", cfg.Auth.PasswordLogin(identity.SurfaceBackoffice))
	mux.HandleFunc("GET /backoffice/account/profile", cfg.Auth.Profile(identity.SurfaceBackoffice))
	mux.HandleFunc("PATCH /backoffice/account/profile", cfg.Auth.UpdateProfile(identity.SurfaceBackoffice))
	mux.HandleFunc("POST /backoffice/auth/password-recovery/request-otp", cfg.Auth.RequestRecoveryOTP(identity.SurfaceBackoffice))
	mux.HandleFunc("POST /backoffice/auth/password-recovery/reset", cfg.Auth.RecoverPassword(identity.SurfaceBackoffice))
	mux.HandleFunc("POST /backoffice/auth/admin-password-reset", cfg.Auth.AdminResetPassword)
	mux.HandleFunc("POST /backoffice/auth/request-admin-otp", cfg.Auth.RequestAdminOTP)
	mux.HandleFunc("POST /backoffice/auth/logout", cfg.Auth.Logout(identity.SurfaceBackoffice))
	mux.HandleFunc("GET /backoffice/auth/session", cfg.Auth.Session(identity.SurfaceBackoffice))
	mux.HandleFunc("POST /finance/auth/request-otp", cfg.Auth.RequestOTP(identity.SurfaceFinance))
	mux.HandleFunc("POST /finance/auth/verify-otp", cfg.Auth.VerifyOTP(identity.SurfaceFinance))
	mux.HandleFunc("POST /finance/auth/complete-password", cfg.Auth.CompleteTemporaryPassword(identity.SurfaceFinance))
	mux.HandleFunc("POST /finance/auth/password-login", cfg.Auth.PasswordLogin(identity.SurfaceFinance))
	mux.HandleFunc("GET /finance/account/profile", cfg.Auth.Profile(identity.SurfaceFinance))
	mux.HandleFunc("PATCH /finance/account/profile", cfg.Auth.UpdateProfile(identity.SurfaceFinance))
	mux.HandleFunc("POST /finance/auth/password-recovery/request-otp", cfg.Auth.RequestRecoveryOTP(identity.SurfaceFinance))
	mux.HandleFunc("POST /finance/auth/password-recovery/reset", cfg.Auth.RecoverPassword(identity.SurfaceFinance))
	mux.HandleFunc("POST /finance/auth/logout", cfg.Auth.Logout(identity.SurfaceFinance))
	mux.HandleFunc("GET /finance/auth/session", cfg.Auth.Session(identity.SurfaceFinance))
	mux.HandleFunc("POST /seller/auth/request-otp", cfg.Auth.RequestOTP(identity.SurfaceSeller))
	mux.HandleFunc("POST /seller/auth/verify-otp", cfg.Auth.VerifyOTP(identity.SurfaceSeller))
	mux.HandleFunc("POST /seller/auth/complete-password", cfg.Auth.CompleteTemporaryPassword(identity.SurfaceSeller))
	mux.HandleFunc("POST /seller/auth/password-login", cfg.Auth.PasswordLogin(identity.SurfaceSeller))
	mux.HandleFunc("GET /seller/account/profile", cfg.Auth.Profile(identity.SurfaceSeller))
	mux.HandleFunc("PATCH /seller/account/profile", cfg.Auth.UpdateProfile(identity.SurfaceSeller))
	mux.HandleFunc("POST /seller/auth/password-recovery/request-otp", cfg.Auth.RequestRecoveryOTP(identity.SurfaceSeller))
	mux.HandleFunc("POST /seller/auth/password-recovery/reset", cfg.Auth.RecoverPassword(identity.SurfaceSeller))
	mux.HandleFunc("POST /seller/auth/logout", cfg.Auth.Logout(identity.SurfaceSeller))
	mux.HandleFunc("GET /seller/auth/session", cfg.Auth.Session(identity.SurfaceSeller))
	return securityHeaders(publicCORS(mux, cfg.CORSAllowedOrigins), cfg.StrictTransport)
}
func health(status string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": status})
	}
}

var fingerprintedAsset = regexp.MustCompile(`^/assets/[a-zA-Z0-9._-]+-[a-zA-Z0-9_-]{8}\.(?:js|css|woff2|svg|png|webp)$`)

func staticSite(root string) http.Handler {
	return staticSiteWithRoutes(root, nil)
}

func staticSiteWithRoutes(root string, route func(string) bool) http.Handler {
	files := http.FileServer(http.Dir(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if privateRoute(r.URL.Path) || blockedStaticPath(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/index.html" && backoffice.VitrineFromContext(r.Context()).ID != "" {
			serveStorefrontShell(w, r, root)
			return
		}
		path := filepath.Join(root, filepath.Clean("/"+r.URL.Path))
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			if strings.HasPrefix(r.URL.Path, "/assets/") && strings.HasSuffix(r.URL.Path, ".gz") {
				http.NotFound(w, r)
				return
			}
			if fingerprintedAsset.MatchString(r.URL.Path) {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				if serveCompressedAsset(w, r, path, info.ModTime()) {
					return
				}
			} else if strings.HasSuffix(r.URL.Path, ".html") {
				w.Header().Set("Cache-Control", "no-cache")
			}
			files.ServeHTTP(w, r)
			return
		}
		if route != nil && !route(r.URL.Path) {
			if filepath.Ext(r.URL.Path) != "" {
				http.NotFound(w, r)
				return
			}
			serveStorefrontShellStatus(w, r, root, http.StatusNotFound)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		if backoffice.VitrineFromContext(r.Context()).ID != "" {
			serveStorefrontShell(w, r, root)
			return
		}
		http.ServeFile(w, r, filepath.Join(root, "index.html"))
	})
}

var storefrontChildRoute = regexp.MustCompile(`^/(?:account/(?:orders|support)/[^/]+|checkout/payment-result/[0-9]+|info/(?:about|contact|shipping|returns|terms|privacy))$`)

func storefrontClientRoute(path string) bool {
	switch path {
	case "/", "/login", "/cart", "/compare", "/checkout", "/wallet",
		"/product-alerts/confirm", "/account", "/account/addresses", "/account/orders",
		"/account/support", "/account/wishlist", "/account/recently-viewed":
		return true
	}
	return storefrontChildRoute.MatchString(path)
}

func blockedStaticPath(path string) bool {
	for _, segment := range strings.Split(path, "/") {
		if segment == "" || segment == "." || segment == ".." {
			continue
		}
		if strings.HasPrefix(segment, ".") {
			return true
		}
		lower := strings.ToLower(segment)
		if strings.HasSuffix(lower, ".sql") || strings.HasSuffix(lower, ".bak") ||
			strings.HasSuffix(lower, ".backup") || strings.HasSuffix(lower, ".map") ||
			lower == "openapi.json" {
			return true
		}
	}
	return false
}

func serveStorefrontShell(w http.ResponseWriter, r *http.Request, root string) {
	serveStorefrontShellStatus(w, r, root, http.StatusOK)
}

func serveStorefrontShellStatus(w http.ResponseWriter, r *http.Request, root string, status int) {
	body, err := os.ReadFile(filepath.Join(root, "index.html"))
	if err != nil {
		http.Error(w, "Storefront build unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Add("Vary", "Accept-Encoding")
	body = vitrineHTML(r.Context(), body)
	if status == http.StatusNotFound {
		body = []byte(renderInitialContent(string(body), initialContent{Title: "این صفحه پیدا نشد."}))
	}
	writePublicBody(w, status, body, len(body) >= 1024 && acceptsWorkspaceGzip(r.Header))
}

func securityHeaders(next http.Handler, strictTransport bool) http.Handler {
	limiter := newAPIRateLimiter()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'self'; script-src 'self' https://static.neshan.org https://zibal.ir; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https://trustseal.enamad.ir https://zibal.ir; font-src 'self' data:; connect-src 'self' https://api.neshan.org https://static.neshan.org")
		if strictTransport {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if privateRoute(r.URL.Path) {
			w.Header().Set("Cache-Control", "no-store")
		}
		if limiter.limited(r) {
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "api_rate_limited")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func publicCORS(next http.Handler, rawOrigins string) http.Handler {
	allowed := parseCORSOrigins(rawOrigins)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !publicCORSPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if !allowed[origin] {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Accept, Content-Type")
			w.Header().Set("Access-Control-Max-Age", "600")
			w.Header().Add("Vary", "Origin")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method == http.MethodGet {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
		}
		next.ServeHTTP(w, r)
	})
}

func publicCORSPath(path string) bool {
	return path == "/storefront/catalog" || path == "/storefront/catalog/compare"
}

type apiRateWindow struct {
	started time.Time
	count   int
}

type apiRateLimiter struct {
	mu     sync.Mutex
	peers  map[string]apiRateWindow
	global []time.Time
}

func newAPIRateLimiter() *apiRateLimiter {
	return &apiRateLimiter{peers: make(map[string]apiRateWindow)}
}

func (l *apiRateLimiter) limited(r *http.Request) bool {
	if !rateLimitedPath(r.URL.Path) {
		return false
	}
	now := time.Now()
	cutoff := now.Add(-time.Minute)
	l.mu.Lock()
	defer l.mu.Unlock()
	global := l.global[:0]
	for _, at := range l.global {
		if at.After(cutoff) {
			global = append(global, at)
		}
	}
	if len(global) >= 20000 {
		l.global = global
		return true
	}
	peer := requestPeer(r)
	window := l.peers[peer]
	if now.Sub(window.started) >= time.Minute {
		window = apiRateWindow{started: now}
	}
	if window.count >= 600 {
		l.peers[peer] = window
		l.global = global
		return true
	}
	window.count++
	l.peers[peer] = window
	if len(l.peers) > 10000 {
		for key, value := range l.peers {
			if now.Sub(value.started) >= time.Minute {
				delete(l.peers, key)
			}
		}
	}
	l.global = append(global, now)
	return false
}

func rateLimitedPath(path string) bool {
	return privateRoute(path) || strings.HasPrefix(path, "/catalog/") || strings.HasPrefix(path, "/content/")
}

func privateRoute(path string) bool {
	return strings.HasPrefix(path, "/backoffice/") || strings.HasPrefix(path, "/seller/") || strings.HasPrefix(path, "/finance/") ||
		strings.HasPrefix(path, "/storefront/") || strings.HasPrefix(path, "/payments/")
}
