package backoffice

import (
	"context"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/cherriva/marketplace/apps/api/internal/application/operationlog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/catalog"
	"github.com/cherriva/marketplace/apps/api/internal/domain/identity"
	"net/http"
	"slices"
	"strings"
	"time"
)

var errCommandUnchanged = errors.New("command_unchanged")

type Service struct {
	vitrineBaseDomain    string
	vitrineReservedHosts []string
	productAlertSender   ProductEmailSender
	productAlertOrigin   string
	operationLogs        *operationlog.Recorder
	operationScanner     operationlog.Scanner
	operationStats       func() any
	repository           Repository
	clock                Clock
	identifiers          Identifier
	publicCache          *PublicCache
	campaignScanner      operationlog.Scanner
	gatewayCipher        cipher.AEAD
	gatewayHTTP          *http.Client
	gatewayPublicBaseURL string
	gatewayLocalCallback bool
	addressMapEnv        AddressMapRuntime
	smsEnv               SMSRuntime
}

func NewService(repository Repository, clock Clock, identifiers Identifier) *Service {
	return &Service{repository: repository, clock: clock, identifiers: identifiers}
}
func roleAllows(role identity.Role, action string) bool {
	if role == identity.RoleSuperAdmin {
		return true
	}
	switch action {
	case OrdersRequestsWrite:
		return role == identity.RoleOperations || role == identity.RoleSupport
	case OrdersRequestsReview, SupportTicketsManage:
		return role == identity.RoleSupport
	case OrdersOperate:
		return role == identity.RoleOperations
	case OrdersReceive:
		return role == identity.RoleSupport
	case StoresShippingRead, StoresShippingWrite, StoresShippingReview:
		return role == identity.RoleOperations
	case "product.content.review", "store.content-policy.set":
		return role == identity.RoleOperations
	case CouponsCreate, CouponsEdit, CouponsActivate:
		return role == identity.RoleOperations
	case StoresPreparationWrite, StoresRead, StoresWrite, StoresMembersRead, StoresMediaWrite, StoresEligibilityWrite:
		return role == identity.RoleOperations
	case ProcurementRead, ProcurementWrite:
		return role == identity.RoleFinance
	case ProcurementReport:
		return role == identity.RoleOperations || role == identity.RoleFinance
	case SalesRead, CommerceSettingsRead, CommerceOrdersRead, CouponsRead:
		return role == identity.RoleOperations || role == identity.RoleSupport || role == identity.RoleFinance
	case CommerceShippingWrite, CommerceGeographyWrite, CommerceBusinessWrite:
		return role == identity.RoleOperations
	case SalesWrite, CommerceDepositsRead, CommerceDepositsReview, CommerceOrdersConfirm, CommerceRefundsResolve, CommerceWalletCredit:
		return role == identity.RoleFinance
	case "product.media.update", "category.publish", "banner.media.set", "homepage.save", "catalog.category.create", "catalog.category.update", "catalog.brand.create", "catalog.brand.update", "catalog.product.create", "catalog.product.update", "product.icon.set", "product.icon.remove", "banner.create", "banner.save", "banner.publish", "banner.media.remove", "category.icon.set", "category.icon.remove", "brand.icon.set", "brand.icon.remove", "attribute.groups.set", "attribute.create", "attribute.update", "attribute.delete", "category.bindings.set", "variant.create", "offer.create", "offer.price.update", "offer.stock.update", "store.toggle", "store.create", "category.create", "category.archive", "product.publish", "product.reject", "shipping.update":
		return role == identity.RoleOperations
	case "case.start", "case.close", "case.refund", "case.assign", "order.deliver":
		return role == identity.RoleSupport
	case "transfer.resolve":
		return role == identity.RoleFinance
	case FinanceRead, FinanceRecord, FinanceApprove:
		return role == identity.RoleFinance
	}
	return false
}
func allowsAction(actor identity.User, action string) bool {
	switch action {
	case "home-section.save":
		action = "banner.save"
	case "home-section.publish", "home-section.layout":
		action = "banner.publish"
	}
	if action == "transfer.resolve" && slices.Contains(actor.Permissions, FinanceApprove) {
		return true
	}
	return roleAllows(actor.Role, action) || ((!IsAccessCommand(action) || action == UsersRead || action == UsersWrite || action == UsersPasswordReset) && slices.Contains(actor.Permissions, action))
}

func hasFinanceAccess(actor identity.User) bool {
	return actor.Role == identity.RoleSuperAdmin || actor.Role == identity.RoleFinance ||
		slices.Contains(actor.Permissions, FinanceRead) || slices.Contains(actor.Permissions, FinanceRecord) || slices.Contains(actor.Permissions, FinanceApprove)
}

func (s *Service) Read(ctx context.Context, actor identity.User) (Workspace, error) {
	read := s.repository.Snapshot
	if actor.Surface == identity.SurfaceBackoffice {
		read = s.snapshotWithoutBannerMedia
	}
	state, err := read(ctx)
	if err != nil {
		return Workspace{}, err
	}
	return panelState(state, actor, false)
}

func (s *Service) ReadPanelOverview(ctx context.Context, actor identity.User) (Workspace, error) {
	if actor.Surface != identity.SurfaceBackoffice {
		return Workspace{}, ErrForbidden
	}
	if repo, ok := s.repository.(interface {
		PanelOverview(context.Context) (Workspace, error)
	}); ok {
		state, err := repo.PanelOverview(ctx)
		if err != nil {
			return Workspace{}, err
		}
		return panelState(state, actor, true)
	}
	state, err := s.repository.Snapshot(ctx)
	if err != nil {
		return Workspace{}, err
	}
	return panelState(PanelOverviewWorkspace(state), actor, true)
}

// PanelOverviewWorkspace retains the lists consumed by overview, settings and
// order routes. Product and other catalog workspaces keep their full contract.
func PanelOverviewWorkspace(w Workspace) Workspace {
	if w.Commerce != nil {
		w.Orders = slices.Clone(w.Orders)
		// Commerce normalization computes the displayed order state from the
		// purchase. Clone the records that it updates.
		commerce := *w.Commerce
		commerce.Purchases = slices.Clone(commerce.Purchases)
		w.Commerce = &commerce
		commerceState(&w)
	}
	out := Workspace{
		Users: w.Users, Access: w.Access, StoreMemberships: w.StoreMemberships,
		Stores: w.Stores, Categories: w.Categories, Orders: w.Orders,
		Cases: w.Cases, Shipping: w.Shipping, Notifications: w.Notifications,
	}
	for _, p := range w.Products {
		if p.Status == "pending" {
			out.Products = append(out.Products, catalog.Product{ID: p.ID, Name: p.Name, Status: p.Status, RequestStoreID: p.RequestStoreID})
		}
	}
	for i := len(w.Audit) - 1; i >= 0 && len(out.Audit) < 40; i-- {
		event := w.Audit[i]
		if !strings.HasPrefix(event.Action, "commerce.") && !strings.HasPrefix(event.Action, "stores.shipping.") {
			out.Audit = append(out.Audit, event)
		}
	}
	slices.Reverse(out.Audit)
	out.RecordNumbers = scopedRecordNumbers(out, w.RecordNumbers)
	return out
}

func panelState(state Workspace, actor identity.User, overview bool) (Workspace, error) {
	var err error
	state.UserMutations = nil
	state.ActivityOrigins = nil
	state.StoreMutations = nil
	state.AxisPlans = nil
	state.Wishlist = nil
	state.RecentlyViewed = nil
	state.HomeSections = nil
	if state.Commerce != nil {
		commerceState(&state)
	}
	if actor.Surface == identity.SurfaceSeller {
		actor, err = catalogActor(state, actor)
		if err != nil {
			return Workspace{}, err
		}
		return sellerWorkspace(state, actor), nil
	}
	actor, err = currentActor(state, actor)
	if err != nil {
		return Workspace{}, err
	}
	if actor.Role == "" && !slices.Contains(actor.Permissions, WorkspaceRead) && !hasFinanceAccess(actor) {
		return Workspace{}, ErrForbidden
	}
	state.OfferRevisions = visibleOfferRevisions(state, actor, "")
	brands := brandFacetIndex(state)
	state.Brands = slices.Clone(state.Brands)
	for i := range state.Brands {
		state.Brands[i].Slug = brands.byID[state.Brands[i].ID].Slug
	}
	state.Procurement = nil
	if !allowsAction(actor, StoresRead) {
		for i := range state.Stores {
			state.Stores[i].Profile = nil
		}
	}
	if actor.Role != identity.RoleSuperAdmin {
		if !allowsAction(actor, CommerceWalletCredit) && !allowsAction(actor, UsersRead) {
			state.Users = nil
		}
		state.Access = nil
		state.Audit = slices.DeleteFunc(state.Audit, func(event Audit) bool {
			return IsAccessCommand(event.Action)
		})
	} else {
		if state.Access == nil {
			state.Access = &AccessDirectory{}
		}
		state.Access.Registry = permissionRegistry()
		state.Access.Memberships = state.StoreMemberships
	}
	if !hasFinanceAccess(actor) {
		state.Transfers = nil
		state.Ledger = nil
		state.FinanceOperations = nil
		state.FinanceAccounts = nil
		state.FinanceBookEntries = nil
		state.FinancePostings = nil
		state.FinanceGatewayContracts = nil
		state.FinanceSellerPolicies = nil
		state.FinanceCommissionItems = nil
		state.FinanceCommissionProfiles = nil
		state.FinanceReceivables = nil
		state.FinanceStatementBatches = nil
		state.FinanceStatementRows = nil
		state.FinanceReconciliationAllocations = nil
		state.FinanceCommissionRates = nil
		state.FinanceCommissionCalculations = nil
		state.FinanceCommissionAdjustments = nil
		state.FinanceInternalCommissionRates = nil
		state.FinanceInternalCommissionAssignments = nil
		state.FinanceInternalCommissionCalculations = nil
		state.FinanceInternalCommissionAdjustments = nil
		state.FinanceSettlementDocuments = nil
		state.FinanceSettlementPayments = nil
		state.Rules = nil
		state.Audit = slices.DeleteFunc(state.Audit, func(event Audit) bool {
			return event.Action == "transfer.resolve" || event.Action == "rule.toggle"
		})
	}
	for i := range state.Users {
		state.Users[i].NationalID = ""
	}
	state.FinancePayoutReceipts = nil
	state.Commerce = nil
	state.ProductReviews = nil
	if !allowsAction(actor, "attribute.groups.set") {
		state.WarrantyRequests = nil
	}
	if !allowsAction(actor, "product.content.review") {
		state.VariantRequests = nil
		state.Products = slices.DeleteFunc(state.Products, func(p catalog.Product) bool { return p.RequestStoreID != "" && p.Status != "published" })
	}
	state.Audit = slices.DeleteFunc(state.Audit, func(a Audit) bool {
		return strings.HasPrefix(a.Action, "commerce.") || strings.HasPrefix(a.Action, "stores.shipping.")
	})
	state.IconMedia = nil
	state.BannerAssets = nil
	state.Banners = nil
	state.Memberships = nil
	state.IconPolicy = CatalogIconPolicy()
	if len(state.HomeSettings.Rails) != 4 {
		state.HomeSettings = DefaultHomeSettings()
	}
	if !overview {
		state.CardPreviews = BuildCardPreviews(state)
	}
	state.RecordNumbers = scopedRecordNumbers(state, state.RecordNumbers)
	state.LastRecordNumber = 0
	if actor.Role != identity.RoleSuperAdmin {
		state.Audit = nil
	}
	return state, nil
}
func (s *Service) Execute(ctx context.Context, actor identity.User, command Command) error {
	return s.ExecuteWithReauthentication(ctx, actor, command, nil)
}

func (s *Service) ExecuteWithReauthentication(ctx context.Context, actor identity.User, command Command, confirm func() error) (resultErr error) {
	ctx = s.observeContext(ctx)
	started := time.Now()
	defer func() { s.operationFinish(ctx, "backoffice.command", started, resultErr, false) }()
	permissionAction := command.Action
	if command.Action == categoryProductSEOAction {
		permissionAction = "catalog.product.update"
	}
	if command.Action != "product.content.submit" && command.Action != "product.content.approve" && command.Action != "product.content.reject" && !isCatalogRequestAction(command.Action) && !isWarrantyRequestCommand(command.Action) && !isProductAction(command.Action) && !allowsAction(actor, permissionAction) {
		return ErrForbidden
	}
	if strings.TrimSpace(command.IdempotencyKey) == "" || len(command.IdempotencyKey) > 128 || len(command.Name) > 160 || len(command.Reason) > 2000 {
		return ErrInvalid
	}
	if (command.Action == "user.create" || command.Action == "user.role") && command.Value == "admin" {
		command.Value = string(identity.RoleSuperAdmin)
	}
	id, err := s.identifiers.Token()
	if err != nil {
		return err
	}
	update := s.repository.Update
	switch command.Action {
	case "catalog.category.create", "catalog.category.update", "catalog.brand.create", "catalog.brand.update",
		"catalog.product.create", "catalog.product.update", categoryProductSEOAction, "product.media.update",
		"category.publish", "category.archive", "category.bindings.set", "category.icon.remove", "brand.icon.remove",
		"attribute.create", "attribute.update", "attribute.delete", "attribute.groups.set",
		"variant.create", "offer.create", "offer.update", "offer.price.update", "offer.stock.update",
		"user.create", "user.toggle", "user.role", "role.create", "role.update", "role.delete",
		"user.role-grant", "user.role-revoke", "membership.add", "membership.remove":
		update = s.updateWithoutBannerMedia
	}
	execute := func(confirmed bool) error {
		return update(ctx, func(state *Workspace) error {
			current, err := catalogActor(*state, actor)
			if err != nil {
				return err
			}
			// Catalog administration is a backoffice surface operation, including
			// for an account that also owns global roles and seller memberships.
			if current.Surface == identity.SurfaceSeller && (strings.HasPrefix(command.Action, "catalog.") || strings.HasPrefix(command.Action, "attribute.") || strings.HasPrefix(command.Action, "category.") || command.Action == "homepage.save" || command.Action == "settings.card-limit" || command.Action == "settings.sales-window" || command.Action == "product.publish" || command.Action == "product.reject") {
				return ErrForbidden
			}
			if strings.HasPrefix(command.Action, "home-section.") && current.Surface != identity.SurfaceBackoffice {
				return ErrForbidden
			}
			if command.Action == categoryProductSEOAction && current.Surface != identity.SurfaceBackoffice {
				return ErrForbidden
			}
			command, err := normalizeAttributeCommand(*state, command)
			if err != nil {
				return err
			}
			encoded, err := json.Marshal(command)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(encoded)
			fingerprint := hex.EncodeToString(sum[:])
			if command.Action == "store.content-policy.set" && current.Surface != identity.SurfaceBackoffice {
				return ErrForbidden
			}
			if isWarrantyRequestCommand(command.Action) {
				if err := authorizeWarrantyRequest(*state, current, command); err != nil {
					return err
				}
			} else if isCatalogRequestAction(command.Action) {
				if err := authorizeCatalogRequest(*state, current, command); err != nil {
					return err
				}
			} else if isOfferControlAction(command.Action) {
				if err := authorizeOfferControl(current, command.Action); err != nil {
					return err
				}
			} else if command.Action == "product.content.submit" {
				if err := authorizeContentSubmission(*state, current, command.Target); err != nil {
					return err
				}
			} else if isProductAction(command.Action) {
				if err := authorizeProductCommand(*state, actor, command); err != nil {
					return err
				}
			} else if (command.Action == "product.content.approve" || command.Action == "product.content.reject") && (current.Surface != identity.SurfaceBackoffice || !allowsAction(current, "product.content.review")) {
				return ErrForbidden
			} else if command.Action != "product.content.approve" && command.Action != "product.content.reject" && !allowsAction(current, permissionAction) {
				return ErrForbidden
			}
			if command.Action == "product.publish" || command.Action == "product.reject" {
				if p, e := findProduct(state, command.Target); e == nil && p.ContentRevision != nil && p.ContentRevision.State == "pending" {
					return ErrConflict
				}
			}
			if command.Action == "catalog.category.update" && command.Catalog != nil {
				for _, cat := range state.Categories {
					if cat.ID == command.Target && cat.Published != command.Catalog.Published && !allowsAction(current, "category.publish") {
						return ErrForbidden
					}
				}
			}
			if command.Action == "catalog.category.create" && command.Catalog != nil && command.Catalog.Published && !allowsAction(current, "category.publish") {
				return ErrForbidden
			}
			if command.Action == "catalog.product.update" && command.Catalog != nil {
				p, err := findProduct(state, command.Target)
				if err != nil {
					return err
				}
				if !command.Catalog.PreservePublication && command.Catalog.Published != (p.Status == "published") && !allowsAction(current, "product.publish") {
					return ErrForbidden
				}
			}
			for _, event := range state.Audit {
				if event.ID == command.IdempotencyKey {
					if event.Actor == actor.ID && event.Fingerprint == fingerprint {
						return errCommandUnchanged
					}
					return ErrConflict
				}
			}
			event := Audit{Fingerprint: fingerprint, ID: command.IdempotencyKey, Actor: actor.ID, Action: command.Action, Target: command.Target, Reason: command.Reason}
			messageBefore := messageEventIDs(*state)
			var stockBefore baleStockLevels
			if command.Offer != nil && command.Offer.Stock != nil && isProductAction(command.Action) {
				stockBefore = snapshotBaleStock(state)
			}
			beforePrice := adminBalePriceBefore(state, current, command)
			var applyErr error
			if handled, err := goldOfferCommand(state, current, command, id, s.clock.Now()); handled || err != nil {
				applyErr = err
			} else if isOfferControlAction(command.Action) {
				applyErr = applyOfferControl(state, current, command, s.clock.Now(), &event)
			} else if current.Surface == identity.SurfaceSeller && isProductAction(command.Action) && command.Action != "variant.create" {
				applyErr = applyReviewedSellerOffer(state, current, command, id, s.clock.Now())
			} else {
				applyErr = s.apply(state, command, id, confirmed, &event)
			}
			if applyErr != nil {
				return applyErr
			}
			if isProductAction(command.Action) || isOfferControlAction(command.Action) {
				cost, costErr := resolveOfferPurchaseCost(command)
				if costErr != nil {
					return costErr
				}
				offerCostAfterCommand(state, command, id, cost, current.ID, s.clock.Now())
			}
			enqueueBaleStockChanges(state, stockBefore, id, s.clock.Now())
			enqueueAdminBalePriceChange(state, beforePrice, command, id, s.clock.Now())
			enqueueCommerceMessages(state, messageBefore, s.clock.Now())
			event.At = s.clock.Now()
			state.Audit = append(state.Audit, event)
			return nil
		})
	}
	err = execute(false)
	if errors.Is(err, errCommandUnchanged) {
		return nil
	}
	if err != ErrReauthenticationRequired || confirm == nil {
		return err
	}
	if err := confirm(); err != nil {
		return ErrInvalidReauthentication
	}
	err = execute(true)
	if errors.Is(err, errCommandUnchanged) {
		return nil
	}
	return err
}
func (s *Service) apply(state *Workspace, c Command, id string, confirmed bool, event *Audit) error {
	if c.Action == CancellationPolicyWrite {
		return applyCancellationPolicy(state, c, event)
	}
	if isWarrantyRequestCommand(c.Action) {
		return applyWarrantyRequest(state, c, id, event.Actor, s.clock.Now())
	}
	if isCatalogRequestAction(c.Action) {
		return applyCatalogRequest(state, identity.User{ID: event.Actor}, c, id, s.clock.Now())
	}
	switch c.Action {
	case categoryProductSEOAction:
		return applyCategoryProductSEO(state, c, event)
	case "store.content-policy.set":
		return setStoreContentPolicy(state, c)
	case "product.content.submit":
		return submitProductContent(state, c, id, event.Actor, s.clock.Now())
	case "product.content.approve", "product.content.reject":
		return reviewProductContent(state, c, event.Actor, s.clock.Now())
	case "homepage.save", "catalog.category.create", "catalog.category.update", "catalog.brand.create", "catalog.brand.update", "catalog.product.create", "catalog.product.update":
		return applyHomeCatalog(state, c, id, s.clock.Now())
	case "product.media.update":
		return applyProductMedia(state, c)
	case "product.icon.remove":
		return removeIcon(state, c)
	case "banner.create", "banner.save", "banner.publish", "banner.media.remove":
		return applyBanner(state, c, id)
	case "home-section.save", "home-section.publish":
		return applyHomeSection(state, c, id)
	case "home-section.layout":
		return applyHomeLayout(state, c)
	case "variant.create", "offer.create", "offer.update", "offer.price.update", "offer.stock.update":
		return applyProduct(state, c, id)
	case "attribute.groups.set", "attribute.create", "attribute.update", "attribute.delete", "category.bindings.set", "settings.card-limit", "settings.sales-window":
		return applyAttributes(state, c, id)
	case "category.icon.remove", "brand.icon.remove":
		return removeIcon(state, c)

	case "user.create", "user.toggle", "user.role":
		return applyUser(state, c, id, confirmed, event)
	case "role.create", "role.update", "role.delete", "user.role-grant", "user.role-revoke", "membership.add", "membership.remove":
		return applyAccess(state, c, id, event)
	case "store.create", "store.toggle", "category.create", "category.archive", "product.publish", "product.reject", "rule.toggle", "shipping.update":
		return applyCatalog(state, c, id)
	case "case.start", "case.close", "case.refund", "case.assign", "order.deliver":
		return applySupport(state, c, id)
	case "transfer.resolve":
		return applyTransfer(state, c, id)
	case "notification.retry":
		return retryLegacyNotification()
	default:
		return ErrInvalid
	}
}

func currentActor(state Workspace, actor identity.User) (identity.User, error) {
	for _, user := range state.Users {
		if user.ID == actor.ID && user.Active && user.AccessVersion == actor.AccessVersion {
			if authenticated, ok := state.BackofficeIdentity(user); ok {
				if actor.Surface == identity.SurfaceFinance {
					authenticated.Surface = identity.SurfaceFinance
				}
				return authenticated, nil
			}
		}
	}
	return identity.User{}, ErrForbidden
}
