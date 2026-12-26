package backoffice

import (
	"context"
	"errors"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/commerce"
	"github.com/cherriva/marketplace/apps/api/internal/domain/content"
	"github.com/cherriva/marketplace/apps/api/internal/domain/customer"
	"github.com/cherriva/marketplace/apps/api/internal/domain/finance"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"github.com/cherriva/marketplace/apps/api/internal/domain/orders"
	"github.com/cherriva/marketplace/apps/api/internal/domain/store"
	"github.com/cherriva/marketplace/apps/api/internal/domain/support"
	"time"
)

var (
	ErrReauthenticationRequired = errors.New("reauthentication_required")
	ErrInvalidReauthentication  = errors.New("invalid_reauthentication")
	ErrForbidden                = errors.New("forbidden")
	ErrNotFound                 = errors.New("not_found")
	ErrConflict                 = errors.New("version_conflict")
	ErrInvalid                  = errors.New("invalid_request")
)

type User struct {
	FirstName              string        `json:"first_name"`
	LastName               string        `json:"last_name"`
	Gender                 string        `json:"gender"`
	Version                int           `json:"version"`
	PasswordChangeRequired bool          `json:"password_change_required"`
	ID                     string        `json:"id"`
	Name                   string        `json:"name"`
	Phone                  string        `json:"phone"`
	Role                   identity.Role `json:"role"`
	Active                 bool          `json:"active"`
	Email                  string        `json:"email,omitempty"`
	NationalID             string        `json:"national_id,omitempty"`
	AccessVersion          int           `json:"-"`
	PasswordHash           string        `json:"-"`
	SellerOnly             bool          `json:"seller_only,omitempty"`
}

// Minimal test-scope membership permissions; custom role management remains Issue #1.
type StoreMembership struct {
	UserID       string `json:"user_id"`
	StoreID      string `json:"store_id"`
	Active       bool   `json:"active"`
	CreateOffers bool   `json:"create_offers"`
	EditPrice    bool   `json:"edit_price"`
	EditStock    bool   `json:"edit_stock"`
}
type Rule struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Level  string `json:"level"`
	Kind   string `json:"kind"`
	Value  int64  `json:"value"`
	Active bool   `json:"active"`
}
type Shipping struct {
	ID     string `json:"id"`
	Method string `json:"method"`
	City   string `json:"city"`
	Tariff int64  `json:"tariff"`
	Days   int    `json:"days"`
}
type Notification struct {
	ID        string `json:"id"`
	Event     string `json:"event"`
	Recipient string `json:"recipient"`
	Status    string `json:"status"`
	Retries   int    `json:"retries"`
}
type Audit struct {
	OperationID  string            `json:"operation_id,omitempty"`
	RequestID    string            `json:"request_id,omitempty"`
	Outcome      string            `json:"outcome,omitempty"`
	Version      int               `json:"version,omitempty"`
	Before       map[string]string `json:"before,omitempty"`
	After        map[string]string `json:"after,omitempty"`
	PreviousRole identity.Role     `json:"previous_role,omitempty"`
	Role         identity.Role     `json:"role,omitempty"`
	RoleID       string            `json:"role_id,omitempty"`
	StoreID      string            `json:"store_id,omitempty"`
	Permissions  []string          `json:"permissions,omitempty"`
	ResultID     string            `json:"result_id,omitempty"`
	Fingerprint  string            `json:"fingerprint"`
	ID           string            `json:"id"`
	Actor        string            `json:"actor"`
	Action       string            `json:"action"`
	Target       string            `json:"target"`
	Reason       string            `json:"reason"`
	At           time.Time         `json:"at"`
}
type Workspace struct {
	GoldPricing              *GoldPricing `json:"-"`
	goldAt                   time.Time
	CatalogSKUKeys           map[string][]string            `json:"catalog_sku_keys,omitempty"`
	Procurement              *ProcurementState              `json:"procurement,omitempty"`
	SellerOfferControls      *SellerOfferControls           `json:"seller_offer_controls,omitempty"`
	OfferRevisions           []OfferRevision                `json:"offer_revisions,omitempty"`
	CatalogRequestCategories map[string][]string            `json:"catalog_request_categories,omitempty"`
	WarrantyRequests         []WarrantyRequest              `json:"warranty_requests,omitempty"`
	VariantRequests          []VariantRequest               `json:"variant_requests,omitempty"`
	ActivityOrigins          map[string]ActivityOrigin      `json:"activity_origins,omitempty"`
	RecordNumbers            map[string]int64               `json:"record_numbers,omitempty"`
	LastRecordNumber         int64                          `json:"last_record_number,omitempty"`
	PublicBusiness           *commerce.Business             `json:"public_business,omitempty"`
	AxisPlans                []AxisPlan                     `json:"axis_plans,omitempty"`
	StoreMutations           []StoreMutation                `json:"store_mutations,omitempty"`
	UserMutations            []UserMutation                 `json:"user_mutations,omitempty"`
	SalesPayments            []commerce.PaymentMethod       `json:"sales_payments,omitempty"`
	Sales                    *commerce.SalesSettings        `json:"sales,omitempty"`
	RecentlyViewed           []customer.RecentlyViewedEntry `json:"recently_viewed,omitempty"`
	Wishlist                 []customer.WishlistEntry       `json:"wishlist,omitempty"`
	publicIndex              *publicCatalogIndex
	vitrineCategories        map[string]bool
	commerceVitrine          Vitrine

	FinanceOperations                     []finance.Operation                     `json:"finance_operations,omitempty"`
	FinanceAccounts                       []finance.Account                       `json:"finance_accounts,omitempty"`
	FinanceBookEntries                    []finance.BookEntry                     `json:"finance_book_entries,omitempty"`
	FinancePostings                       []finance.Posting                       `json:"finance_postings,omitempty"`
	FinanceGatewayContracts               []finance.GatewayContract               `json:"finance_gateway_contracts,omitempty"`
	FinanceReceivables                    []finance.GatewayReceivable             `json:"finance_receivables,omitempty"`
	FinanceStatementBatches               []finance.StatementBatch                `json:"finance_statement_batches,omitempty"`
	FinanceStatementRows                  []finance.StatementRow                  `json:"finance_statement_rows,omitempty"`
	FinanceReconciliationAllocations      []finance.ReconciliationAllocation      `json:"finance_reconciliation_allocations,omitempty"`
	FinanceCommissionRates                []finance.CommissionRate                `json:"finance_commission_rates,omitempty"`
	FinanceCommissionCalculations         []finance.CommissionCalculation         `json:"finance_commission_calculations,omitempty"`
	FinanceCommissionAdjustments          []finance.CommissionAdjustment          `json:"finance_commission_adjustments,omitempty"`
	FinanceInternalCommissionRates        []finance.InternalCommissionRate        `json:"finance_internal_commission_rates,omitempty"`
	FinanceInternalCommissionAssignments  []finance.InternalCommissionAssignment  `json:"finance_internal_commission_assignments,omitempty"`
	FinanceInternalCommissionCalculations []finance.InternalCommissionCalculation `json:"finance_internal_commission_calculations,omitempty"`
	FinanceInternalCommissionAdjustments  []finance.InternalCommissionAdjustment  `json:"finance_internal_commission_adjustments,omitempty"`
	FinanceCommissionItems                []finance.CommissionItem                `json:"finance_commission_items,omitempty"`
	FinanceCommissionProfiles             []finance.CommissionProfile             `json:"finance_commission_profiles,omitempty"`
	FinanceSellerPolicies                 []finance.SellerPolicy                  `json:"finance_seller_policies,omitempty"`
	FinanceSettlementDocuments            []finance.SettlementDocument            `json:"finance_settlement_documents,omitempty"`
	FinancePayoutReceipts                 []finance.PayoutReceipt                 `json:"finance_payout_receipts,omitempty"`
	FinanceSettlementPayments             []finance.SettlementPayment             `json:"finance_settlement_payments,omitempty"`

	Commerce         *commerce.State               `json:"commerce,omitempty"`
	HomeSettings     HomeSettings                  `json:"home_settings"`
	HomeSections     *HomeSectionsState            `json:"home_sections,omitempty"`
	StoreMemberships []identity.StoreMembership    `json:"-"`
	Access           *AccessDirectory              `json:"access,omitempty"`
	Purchases        []PurchaseOwner               `json:"-"`
	Banners          []content.Banner              `json:"banners,omitempty"`
	BannerAssets     []content.BannerAsset         `json:"banner_assets,omitempty"`
	Users            []User                        `json:"users,omitempty"`
	Stores           []store.Store                 `json:"stores,omitempty"`
	Categories       []catalog.Category            `json:"categories,omitempty"`
	Attributes       []catalog.AttributeDefinition `json:"attributes,omitempty"`
	DisplaySettings  catalog.DisplaySettings       `json:"display_settings"`
	CardPreviews     []catalog.CardPreview         `json:"card_previews,omitempty"`
	Brands           []catalog.Brand               `json:"brands,omitempty"`
	IconMedia        []catalog.IconMedia           `json:"icon_media,omitempty"`
	IconPolicy       *IconPolicy                   `json:"icon_policy,omitempty"`
	Products         []catalog.Product             `json:"products,omitempty"`
	ProductReviews   []ProductReview               `json:"product_reviews,omitempty"`
	Offers           []catalog.Offer               `json:"offers,omitempty"`
	Variants         []catalog.Variant             `json:"variants,omitempty"`
	Memberships      []StoreMembership             `json:"memberships,omitempty"`
	Orders           []orders.Order                `json:"orders,omitempty"`
	Cases            []support.Case                `json:"cases,omitempty"`
	Assignments      []support.Assignment          `json:"assignments,omitempty"`
	Transfers        []finance.Transfer            `json:"transfers,omitempty"`
	Ledger           []finance.Entry               `json:"ledger,omitempty"`
	Rules            []Rule                        `json:"rules,omitempty"`
	Shipping         []Shipping                    `json:"shipping,omitempty"`
	Notifications    []Notification                `json:"notifications,omitempty"`
	Audit            []Audit                       `json:"audit,omitempty"`
}
type AccessDirectory struct {
	Roles       []identity.RoleDefinition       `json:"roles"`
	Grants      []identity.RoleGrant            `json:"grants"`
	Memberships []identity.StoreMembership      `json:"memberships,omitempty"`
	Registry    map[identity.RoleScope][]string `json:"registry,omitempty"`
}
type PurchaseOwner struct {
	PurchaseID string
	UserID     string
}
type Command struct {
	ProductSEO          *CategoryProductSEOApply     `json:"product_seo,omitempty"`
	WarrantyAttributeID string                       `json:"warranty_attribute_id,omitempty"`
	PolicyLevel         string                       `json:"policy_level,omitempty"`
	SellerOfferControls *SellerOfferControls         `json:"seller_offer_controls,omitempty"`
	RoleVersion         *int                         `json:"role_version,omitempty"`
	UserVersion         *int                         `json:"user_version,omitempty"`
	ProductMedia        *ProductMediaInput           `json:"product_media,omitempty"`
	Catalog             *CatalogInput                `json:"catalog,omitempty"`
	Home                *HomeSettings                `json:"home,omitempty"`
	HomeSection         *HomeSectionConfig           `json:"home_section,omitempty"`
	HomeOrder           *[]string                    `json:"home_order,omitempty"`
	Scope               identity.RoleScope           `json:"scope,omitempty"`
	Permissions         []string                     `json:"permissions,omitempty"`
	StoreID             string                       `json:"store_id,omitempty"`
	Banner              *content.BannerConfig        `json:"banner,omitempty"`
	Phone               string                       `json:"phone"`
	Action              string                       `json:"action"`
	Target              string                       `json:"target"`
	Name                string                       `json:"name"`
	Value               string                       `json:"value"`
	Reason              string                       `json:"reason"`
	Amount              int64                        `json:"amount"`
	Version             int                          `json:"version"`
	IdempotencyKey      string                       `json:"idempotency_key"`
	Attribute           *catalog.AttributeDefinition `json:"attribute,omitempty"`
	Bindings            []catalog.AttributeBinding   `json:"bindings,omitempty"`
	Variant             *VariantInput                `json:"variant,omitempty"`
	Offer               *OfferInput                  `json:"offer,omitempty"`
}

// Update must execute the callback atomically and roll back its writes on error.
type Repository interface {
	Snapshot(context.Context) (Workspace, error)
	Update(context.Context, func(*Workspace) error) error
}
type Clock interface{ Now() time.Time }
type Identifier interface{ Token() (string, error) }
