import { canonicalCatalogLocation } from "../shared/catalog-links";
import { PageGuide } from "../shared/section-help";
import { WorkAreaContext } from "../shared/workspace-layout";
import { navigationPath, panelNavigation, workAreaFor, PanelFind, PanelMobileNav, PanelRail, usePanelPins } from "./panel-navigation";
import { StoresPage } from "../features/management/stores-page";
import { ShippingMethodsPage } from "../features/commerce/shipping-methods-page";
import { accountDisplayName } from "../../../../packages/commerce-client/presentation";
import { SellerStoresPage, LegacyStoreShippingRoute } from "../features/management/seller-stores-page";
import { StorePreparationPage } from "../features/management/store-preparation-page";
import { PageErrorBoundary } from "../shared/page-error-boundary";
import { UsersPage } from "../features/management/users-page";
import { RolesPage } from "../features/management/access-panel";
import { TemporaryPassword } from "../../../../packages/identity-client/temporary-password";
import { CouponsPage } from "../features/commerce/coupons-page";
import { useCallback, useEffect, useState } from "react";
import {
  BrowserRouter,
  Link,
  Navigate,
  Route,
  Routes,
  useLocation,
  useNavigate,
} from "react-router-dom";
import {
  QueryClient,
  QueryClientProvider,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import {
  Alert,
  Button,
  CircularProgress,
  Menu,
  MenuItem,
  Snackbar,
  ThemeProvider,
  createTheme,
} from "@mui/material";
import {
  DashboardOutlined,
  PeopleOutline,
  StorefrontOutlined,
  CategoryOutlined,
  LabelOutlined,
  Inventory2Outlined,
  PercentOutlined,
  LocalShippingOutlined,
  ReceiptLongOutlined,
  SupportAgentOutlined,
  SwapHorizOutlined,
  AccountBalanceWalletOutlined,
  NotificationsNoneOutlined,
  AssessmentOutlined,
  LogoutOutlined,
  MenuOutlined,
  RateReviewOutlined,
} from "@mui/icons-material";
import {
  CommercePage,
  SellerCheckoutPage,
} from "../features/commerce/commerce-page";
import { WarrantySettingsPage } from "../features/management/warranty-settings";
import { SharedAttributesPage } from "../features/management/shared-attributes";
import { ProductDetailsPage } from "../features/management/product-workspace";
import { ProfilePage } from "../features/management/profile-page";
import { GoldPricingPage } from "../features/commerce/gold-pricing";
import { SalesMethodsPage } from "../features/commerce/sales-methods-page";
import { CatalogPage } from "../features/management/catalog-pages";
import { LegacyCatalogRoute } from "../features/management/legacy-catalog-route";
import { ProductReviewsPage } from "../features/management/product-reviews-page";
import { ProductQuestionsPage } from "../features/management/product-questions-page";
import { VitrinesPage, useVitrines } from "../features/management/vitrines-page";
import { HomeSectionsPage } from "../features/management/home-sections-page";
import { HomeLayoutPage } from "../features/management/home-layout-page";
import { HomeCachePage } from "../features/management/home-cache-page";
import { api, ApiError } from "../shared/api";
import { workspaceView } from "./workspace-view";
import type { Command, Role, Session, Workspace as WorkspaceData } from "../shared/types";
import { can, WorkspaceContext } from "../shared/workspace";
import { DashboardPage, SellerDashboardPage } from "../features/dashboard/dashboard-page";
import { ManagementPage } from "../features/management/management-page";
import { OperationsPage } from "../features/operations/operations-page";
import { SupportTicketsPage } from "../features/operations/support-tickets-page";
import { OperationReportsPage } from "../features/operations/operation-reports-page";
import { OrderWorkspaceList, OrderWorkspaceDetail } from "../features/operations/order-workspace";
import { SellerOrderRecord, ShipmentWorkspace, ShipmentWorkspaceDetail } from "../features/operations/shipment-workspace";
import { FinancePage } from "../features/finance/finance-page";
import { FinanceOperationsPage, FinanceSettingsPage, FinanceToolsRedirect } from "../features/finance/finance-workspace-page";
import { FinanceReportPage } from "../features/finance/finance-report-page";
import { FinanceDashboardPage } from "../features/finance/finance-dashboard-page";
import { LoginPage } from "./login-page";
import { readStaffSession, saveStaffSession } from "../shared/staff-session";
import { initialStaffLoginSurface, saveStaffLoginSurface, type StaffLoginSurface } from "../shared/staff-login-surface";
const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } },
});
const emptyWorkspace: WorkspaceData = {
  home_settings: { version: 0, rails: [] },
  display_settings: { version: 0, card_attribute_limit: 0 },
};
const showReviewLabels = import.meta.env.DEV || import.meta.env.VITE_BACKOFFICE_REVIEW_LABELS === "true";
const theme = createTheme({
  direction: "rtl",
  typography: {
    fontFamily: "Vazirmatn, Tahoma, sans-serif",
    button: { textTransform: "none", fontWeight: 600 },
  },
  palette: { primary: { main: "#8d2457" }, background: { default: "#f6f5f8" }, text: { primary: "#221c2a", secondary: "#665d71" } },
  shape: { borderRadius: 10 },
  components: {
    MuiTextField: { defaultProps: { size: "small", fullWidth: true, InputLabelProps: { shrink: true } } },
    MuiButton: { defaultProps: { disableElevation: true } },
    MuiDialog: { defaultProps: { dir: "rtl" } },
  },
});
const menu = [
  {
    heading: "نمای کلی",
    items: [{ path: "/", label: "داشبورد", icon: <DashboardOutlined /> }],
  },
  {
    heading: "تنظیمات",
    items: [
      {
        path: "/sales-methods",
        label: "روش‌های فروش",
        icon: <Inventory2Outlined />,
      },
      {
        path: "/commerce-settings",
        label: "تنظیمات خرید و حمل",
        icon: <LocalShippingOutlined />,
      },
      { path: "/home-cache", label: "کش صفحهٔ اصلی", icon: <DashboardOutlined />, roles: ["super-admin"] },
    ],
  },
  {
    heading: "مدیریت کاربران و مشتریان",
    items: [
      {
        path: "/users",
        label: "کاربران",
        icon: <PeopleOutline />,
        roles: ["super-admin"],
      },
      {
        path: "/roles",
        label: "نقش‌ها و مجوزها",
        icon: <DashboardOutlined />,
        roles: ["super-admin"],
      },
      { path: "/stores", label: "فروشگاه‌ها", icon: <StorefrontOutlined /> },
      { path: "/my-stores", label: "فروشگاه‌های من", icon: <StorefrontOutlined /> },
    ],
  },
  {
    heading: "مدیریت بازارگاه",
    items: [
      { path: "/gold-pricing", label: "قیمت‌گذاری طلا", icon: <PercentOutlined /> },
      { path: "/store-preparation", label: "وقفه و تقویم فروشگاه", icon: <LocalShippingOutlined /> },
      {
        path: "/pricing",
        label: "راهنمای کمیسیون",
        icon: <PercentOutlined />,
        roles: ["super-admin", "finance"],
      },
      {
        path: "/shipping",
        label: "روش‌های حمل",
        icon: <LocalShippingOutlined />,
      },
    ],
  },
  {
    heading: "کاتالوگ",
    items: [
      {
        path: "/categories",
        label: "دسته‌بندی‌ها",
        icon: <CategoryOutlined />,
      },
      {
        path: "/attributes",
        label: "کتابخانه خصوصیات",
        icon: <CategoryOutlined />,
      },
      { path: "/warranties", label: "گارانتی‌های نمایشی", icon: <CategoryOutlined /> },
      { path: "/brands", label: "برندها", icon: <LabelOutlined /> },
      {
        path: "/products",
        label: "محصولات و محتوا",
        icon: <Inventory2Outlined />,
      },
      { path: "/product-reviews", label: "نظرات محصولات", icon: <RateReviewOutlined />, roles: ["super-admin"] },
      { path: "/product-questions", label: "پرسش و پاسخ محصولات", icon: <RateReviewOutlined />, roles: ["super-admin"] },
    ],
  },
  {
    heading: "محتوا",
    items: [
      { path: "/vitrines", label: "ویترین‌ها", icon: <DashboardOutlined />, roles: ["super-admin"] },
      { path: "/home-sections", label: "سکشن‌های چریوا", icon: <DashboardOutlined /> },
      { path: "/home-section-layout", label: "چینش صفحهٔ اصلی چریوا", icon: <DashboardOutlined /> },
    ],
  },
  {
    heading: "عملیات و پشتیبانی",
    items: [
      {
        path: "/wallet-operations",
        label: "واریز و برداشت کیف پول",
        icon: <ReceiptLongOutlined />,
      },
      {
        path: "/coupons",
        label: "کدهای تخفیف",
        icon: <PercentOutlined />,
      },
      { path: "/orders", label: "سفارش‌ها", icon: <ReceiptLongOutlined /> },
      { path: "/shipments", label: "مرسوله‌ها", icon: <LocalShippingOutlined /> },
      {
        path: "/support",
        label: "پشتیبانی و پرونده‌ها",
        icon: <SupportAgentOutlined />,
      },
      { path: "/support-tickets", label: "تیکت‌های مشتریان", icon: <SupportAgentOutlined /> },
      {
        path: "/assignments",
        label: "تأمین جایگزین",
        icon: <SwapHorizOutlined />,
      },
      {
        path: "/finance-dashboard",
        label: "داشبورد مالی",
        icon: <AssessmentOutlined />,
        roles: ["super-admin"],
      },
      {
        path: "/seller-settlements",
        label: "عملیات مالی",
        icon: <AccountBalanceWalletOutlined />,
        roles: ["super-admin", "finance"],
      },
      {
        path: "/finance-settings",
        label: "تنظیمات مالی",
        icon: <AccountBalanceWalletOutlined />,
        roles: ["super-admin", "finance"],
      },
      {
        path: "/finance-report",
        label: "گزارش مالی",
        icon: <AssessmentOutlined />,
        roles: ["super-admin", "finance"],
      },
      {
        path: "/finance",
        label: "عملیات مالی",
        icon: <AccountBalanceWalletOutlined />,
        roles: ["super-admin", "finance"],
      },
    ],
  },
  {
    heading: "گزارش و اطلاع‌رسانی",
    items: [
      {
        path: "/notifications",
        label: "اعلان‌ها",
        icon: <NotificationsNoneOutlined />,
      },
      {
        path: "/reports",
        label: "گزارش فعالیت‌ها",
        icon: <AssessmentOutlined />,
        roles:["super-admin"],
      },
    ],
  },
];
function Workspace({
  session,
  logout,
}: {
  session: Session;
  logout: () => void;
}) {
  const cache = useQueryClient();
  const location = useLocation();
  const [menuOpen, setMenuOpen] = useState(false);
  const [accountAnchor, setAccountAnchor] = useState<HTMLElement | null>(null);
  const [notice, setNotice] = useState("");
  const loadCatalogMedia = useCallback(
    (id: string) => api.catalogMedia(session.token, id, session.user.Surface),
    [session.token],
  );
  const fetchProfile = useCallback(
    () => api.profile(session.token, session.user.Surface),
    [session.token, session.user.Surface],
  );
  const profileKey = ["account-profile", session.token];
  const account = useQuery({ queryKey: profileKey, queryFn: fetchProfile, staleTime: 30_000 });
  const loadProfile = useCallback(
    () => cache.fetchQuery({ queryKey: ["account-profile", session.token], queryFn: fetchProfile, staleTime: 30_000 }),
    [cache, fetchProfile, session.token],
  );
  const sellerSites = useVitrines(session.token, session.user.Surface, session.user.Surface === "seller");
  const sellerVitrineVisible = session.user.Surface === "seller" && Boolean(sellerSites.data?.items.length);
  const accountName=accountDisplayName(account.data?.name,session.user.Name);
  const view = workspaceView(location.pathname, session.user.Surface);
  const query = useQuery({
    queryKey: ["workspace", session.token, view],
    queryFn: ({ signal }) => api.workspace(session.token, session.user.Surface, view, signal),
    enabled: view !== "none",
    staleTime: 15_000,
  });
  const workspace = view === "none" ? emptyWorkspace : query.data;
  const supportSummary = workspace?.cases ?? cache
    .getQueryData<WorkspaceData>(["workspace", session.token, "overview"])?.cases;
  const mutation = useMutation({
    mutationFn: (command: Command) =>
      api.execute(session.token, command, session.user.Surface),
    onSuccess: async (_result, command) => {
      await Promise.all(["workspace", "product", "banners", "variant-resolution"].map(
        (key) => cache.invalidateQueries({ queryKey: [key] }),
      ));
      setNotice(
        command.action.startsWith("banner.") ? "" : "تغییر با موفقیت ثبت شد.",
      );
    },
    onError: (error) => {
      if (error instanceof ApiError && error.sessionExpired) logout();
    },
  });
  useEffect(() => {
    if (query.error instanceof ApiError && query.error.sessionExpired) logout();
  }, [query.error, logout]);
  const role = session.user.Role;
  const permissions = session.user.Permissions ?? [];
  const canTickets = session.user.Surface === "backoffice" &&
    (role === "super-admin" || role === "support" || permissions.includes("support.tickets.manage"));
  const canCreditWallet =
    role === "super-admin" ||
    role === "finance" ||
    permissions.includes("commerce.wallet.credit");
  const walletVisible = role === "super-admin" || role === "finance" || permissions.some(p => ["commerce.deposits.read", "commerce.refunds.resolve"].includes(p));
  const financeVisible =
    role === "super-admin" ||
    role === "finance" ||
    permissions.includes("finance.read");
  const visible = (roles?: string[]) =>
    !roles ||
    roles.includes(role) ||
    (roles.includes("finance") && financeVisible);
  const visibleMenu = menu
    .map((group) => ({
      ...group,
      items: group.items.filter((i) =>
        session.user.Surface === "seller"
          ? i.path === "/vitrines" ? sellerVitrineVisible : ["/products", "/orders", "/shipments", "/store-preparation", "/my-stores", "/gold-pricing", "/finance-report", "/seller-settlements"].includes(i.path)
          : i.path === "/gold-pricing" ? role === "super-admin" || permissions.some(p => p.startsWith("gold-pricing."))
          : i.path === "/my-stores" ? false
          : i.path === "/warranties" ? ["super-admin", "operations"].includes(role) || permissions.includes("attribute.groups.set")
          : i.path === "/support-tickets" ? canTickets
          : i.path === "/wallet-operations" ? walletVisible
          : i.path === "/seller-settlements" ? financeVisible || walletVisible
          : i.path === "/users"
            ? canCreditWallet || permissions.includes("users.read")
            : ["/stores", "/store-preparation"].includes(i.path)
              ? role === "super-admin" ||
                role === "operations" ||
                permissions.includes("stores.read")
              : visible("roles" in i ? i.roles : undefined),
      ),
    }))
    .filter((group) => group.items.length > 0);
  const seller = session.user.Surface === "seller";
  const accessible = visibleMenu.flatMap(group => group.items);
  const groups = panelNavigation(seller ? [...menu[0].items, ...accessible] : accessible, seller);
  const selected = navigationPath(location.pathname, location.search, seller);
  const pins = usePanelPins("cherriva-nav:" + session.user.Surface + ":" + session.user.ID);
  const current = groups.flatMap(group => group.items).find(item => item.path === selected);
  return (
    <div className="app-layout">
      <aside className={"sidebar " + (menuOpen ? "is-open" : "")}>
        <Link className="brand panel-identity" to="/">
          <img src="/brand/cherriva-wordmark.svg" alt="" width="134" height="32" />
          <span>{seller ? "پنل فروشنده" : "بک‌آفیس"}{showReviewLabels && <small>محیط آزمون</small>}</span>
        </Link>
        <PanelRail groups={groups} pinned={pins.items} current={selected} seller={seller} onNavigate={() => setMenuOpen(false)}
          token={session.token} ordersAllowed={seller || ["super-admin", "operations", "support", "finance"].includes(role) || permissions.includes("commerce.orders.read")}
          cases={supportSummary?.filter(item => item.status !== "closed").length} />
        <div className="sidebar-bottom">
          <div className="avatar">{accountName.slice(0,1)}</div>
          <div>
            <b>{accountName}</b>
            <small>
              {session.user.Surface==="seller"?"کاربر فروشگاه":({"super-admin":"ادمین",operations:"عملیات",support:"پشتیبانی",finance:"مالی",viewer:"مشاهده‌گر"} as Record<string,string>)[role]||"نقش سفارشی بک‌آفیس"}
            </small>
          </div>
          <button type="button" className="sidebar-logout" aria-label="خروج از حساب" title="خروج از حساب" onClick={logout}>
            <LogoutOutlined aria-hidden="true" />
          </button>
        </div>
      </aside>
      {menuOpen && (
        <button
          className="sidebar-overlay"
          aria-label="بستن منو"
          onClick={() => setMenuOpen(false)}
        />
      )}
      <div className="workspace-main">
        <header className="topbar">
          <div className="breadcrumb">
            <button
              className="mobile-menu"
              aria-label="باز کردن منو"
              onClick={() => setMenuOpen(true)}
            >
              <MenuOutlined />
            </button>
            <span>
              {session.user.Surface === "seller" ? "پنل فروشنده" : "بک‌آفیس"}
            </span>
            <i>/</i>
            <strong>
              {current?.label ??
                (location.pathname.startsWith("/support-tickets/") ? "جزئیات تیکت" : location.pathname.startsWith("/products/")
                  ? "جزئیات محصول"
                  : "جزئیات سفارش")}
            </strong>
          </div>
          <div className="topbar-actions">
            <PanelFind groups={groups} current={selected} pinned={pins.items.includes(selected)} onPin={() => pins.toggle(selected)} />
            <PageGuide key={location.key} seller={seller} />
            {showReviewLabels && (
              <span className="environment">
                <i />
                محیط آزمون
              </span>
            )}
            <Link aria-label="اعلان‌ها" to="/notifications">
              <NotificationsNoneOutlined />
            </Link>
            <button type="button" className="avatar small-avatar account-button" aria-label="منوی حساب کاربری"
              aria-haspopup="menu" aria-expanded={Boolean(accountAnchor)}
              onClick={event => setAccountAnchor(event.currentTarget)}>
              {accountName.slice(0,1)}
            </button>
            <Menu anchorEl={accountAnchor} open={Boolean(accountAnchor)} onClose={() => setAccountAnchor(null)}>
              <MenuItem component={Link} to="/profile" onClick={() => setAccountAnchor(null)}>پروفایل و امنیت حساب</MenuItem>
              <MenuItem onClick={() => {setAccountAnchor(null); logout();}}>خروج از حساب</MenuItem>
            </Menu>
          </div>
        </header>
        <main className="content">
          {!workspace && query.isPending ? (
            <div className="loading">
              <CircularProgress />
              <p>در حال دریافت اطلاعات…</p>
            </div>
          ) : !workspace && query.isError ? (
            <Alert
              severity="error"
              action={
                <Button onClick={() => query.refetch()}>تلاش مجدد</Button>
              }
            >
              {query.error.message}
            </Alert>
          ) : (
            <WorkspaceContext.Provider
              value={{
                authToken: session.token,
                actorID: session.user.ID,
                readCustomerWallet: (user, key) =>
                  api.readCustomerWallet(session.token, user, key),
                creditCustomerWallet: async (input, key) => {
                  try {
                    return await api.creditCustomerWallet(
                      session.token,
                      input,
                      key,
                    );
                  } catch (error) {
                    if (error instanceof ApiError && error.sessionExpired)
                      logout();
                    throw error;
                  }
                },
                state: workspace ?? emptyWorkspace,
                refreshWorkspace: view === "none" ? undefined : () => query.refetch({ throwOnError: true }),
                role,
                surface: session.user.Surface,
                loadProfile,
                updateProfile: async (input) => {
                  await api.updateProfile(session.token, input, session.user.Surface);
                  await cache.invalidateQueries({queryKey:["account-profile",session.token]});
                },
                loadCatalogMedia,
                loadProductQA: (id, after) =>
                  api.productQA(session.token, id, after),
                changeProductQA: (id, question, mutation, key) =>
                  api.changeProductQA(
                    session.token,
                    id,
                    question,
                    mutation,
                    key,
                  ),
                loadProduct: (id) =>
                  api.productWorkspace(session.token, id, session.user.Surface),
                resolveVariant: (id, values) =>
                  api.resolveVariant(
                    session.token,
                    id,
                    values,
                    session.user.Surface,
                  ),
                uploadIcon: async (input) => {
                  try {
                    await api.uploadIcon(session.token, {...input, surface:session.user.Surface});
                    await Promise.all([
                      cache.invalidateQueries({ queryKey: ["workspace"] }),
                      cache.invalidateQueries({ queryKey: ["product"] }),
                    ]);
                    setNotice("آیکن با موفقیت ثبت شد.");
                  } catch (error) {
                    if (error instanceof ApiError && error.sessionExpired)
                      logout();
                    throw error;
                  }
                },
                can: (action, area) =>
                  role === "super-admin" ||
                  (!!area && can(role, area)) ||
                  permissions.includes(action),
                execute: (command) => mutation.mutateAsync(command),
                requestAdminCode: () => api.requestAdminCode(session.token),
                busy: mutation.isPending,
              }}
            >
              <WorkAreaContext.Provider value={workAreaFor(groups,selected,location.pathname,seller)}>
              <PageErrorBoundary key={location.pathname}>
              <Routes>
                <Route path="/gold-pricing" element={<GoldPricingPage />} />
                <Route path="/sales-methods" element={<SalesMethodsPage />} />
                <Route
                  path="/coupons"
                  element={<CouponsPage token={session.token} />}
                />
                <Route
                  path="/commerce"
                  element={<Navigate to="/orders" replace/>}
                />
                <Route path="/orders" element={session.user.Surface === "seller" ? <SellerCheckoutPage token={session.token}/> : <OrderWorkspaceList/>}/>
                <Route path="/shipments" element={<ShipmentWorkspace/>}/>
                <Route path="/shipments/:id" element={<ShipmentWorkspaceDetail/>}/>
                <Route path="/wallet-operations" element={
                    session.user.Surface === "seller" ? (
                      <Navigate to="/orders" replace/>
                    ) : (
                      <CommercePage token={session.token} financialOnly />
                    )
                  }
                />
                <Route
                  path="/commerce-settings"
                  element={
                    session.user.Surface === "seller" ? (
                      <Navigate to="/products" />
                    ) : (
                      <CommercePage token={session.token} settingsOnly />
                    )
                  }
                />
                <Route path="/profile" element={<ProfilePage />} />
                <Route path="/store-preparation" element={<StorePreparationPage />} />
                <Route path="/store-shipping" element={<LegacyStoreShippingRoute />} />
                <Route path="/my-stores" element={session.user.Surface === "seller" ? <SellerStoresPage /> : <Navigate to="/stores" replace />} />
                <Route
                  path="/stores"
                  element={
                    session.user.Surface === "backoffice" &&
                    (role === "super-admin" ||
                      role === "operations" ||
                      permissions.includes("stores.read")) ? (
                      <StoresPage />
                    ) : (
                      <Navigate to={session.user.Surface === "seller" ? "/my-stores" : "/"} replace />
                    )
                  }
                />
                <Route
                  path="/home-catalog"
                  element={
                    session.user.Surface === "seller" ? (
                      <Navigate to="/" replace />
                    ) : (
                      <LegacyCatalogRoute />
                    )
                  }
                />
                <Route
                  path="/"
                  element={
                    session.user.Surface === "seller" ? (
                      <SellerDashboardPage key={session.user.ID} canManageVitrine={sellerVitrineVisible} />
                    ) : (
                      <DashboardPage />
                    )
                  }
                />
                {(["categories", "brands", "products"] as const).map(
                  (section) => (
                    <Route
                      key={section}
                      path={"/" + section}
                      element={
                        session.user.Surface === "seller" &&
                        section !== "products" ? (
                          <Navigate to="/products" replace />
                        ) : (
                          <CatalogPage key={section} section={section} />
                        )
                      }
                    />
                  ),
                )}
                <Route path="/products/:id" element={<ProductDetailsPage />} />
                <Route path="/vitrines" element={session.user.Surface === "seller" ? (sellerSites.isPending ? <p role="status">در حال بررسی ویترین…</p> : sellerVitrineVisible ? <VitrinesPage /> : <Navigate to="/products" replace />) : role === "super-admin" ? <VitrinesPage /> : <Navigate to="/" replace />} />
                <Route path="/vitrines/:vitrineId" element={session.user.Surface === "seller" ? (sellerSites.isPending ? <p role="status">در حال بررسی ویترین…</p> : sellerVitrineVisible ? <VitrinesPage /> : <Navigate to="/products" replace />) : role === "super-admin" ? <VitrinesPage /> : <Navigate to="/" replace />} />
                <Route path="/home-settings" element={<Navigate to="/home-section-layout" replace />} />
                <Route path="/banners" element={<Navigate to="/home-sections" replace />} />
                <Route path="/home-sections" element={session.user.Surface === "backoffice" ? <HomeSectionsPage /> : <Navigate to="/products" replace />} />
                <Route path="/home-section-layout" element={session.user.Surface === "backoffice" ? <HomeLayoutPage /> : <Navigate to="/products" replace />} />
                <Route path="/home-cache" element={session.user.Surface === "backoffice" && session.user.Role === "super-admin" ? <HomeCachePage /> : <Navigate to="/" replace />} />
                <Route
                  path="/product-questions"
                  element={session.user.Surface === "backoffice" && role === "super-admin" ? <ProductQuestionsPage /> : <Navigate to="/" replace />}
                />
                <Route
                  path="/product-reviews"
                  element={
                    session.user.Surface === "backoffice" &&
                    role === "super-admin" ? (
                      <ProductReviewsPage token={session.token} />
                    ) : (
                      <Navigate to="/" replace />
                    )
                  }
                />
                <Route path="/warranties" element={session.user.Surface === "seller" ? <Navigate to="/products" replace /> : <WarrantySettingsPage />} />
                <Route
                  path="/attributes"
                  element={
                    session.user.Surface === "seller" ? (
                      <Navigate to="/products" replace />
                    ) : (
                      <SharedAttributesPage />
                    )
                  }
                />
                <Route
                  path="/users"
                  element={
                    session.user.Surface === "backoffice" &&
                    (canCreditWallet || permissions.includes("users.read")) ? (
                      <UsersPage />
                    ) : (
                      <Navigate to="/" replace />
                    )
                  }
                />
                <Route
                  path="/roles"
                  element={
                    session.user.Surface === "backoffice" &&
                    role === "super-admin" ? (
                      <RolesPage />
                    ) : (
                      <Navigate to="/" replace />
                    )
                  }
                />
                <Route path="/support-tickets" element={canTickets ? <SupportTicketsPage token={session.token} /> : <Navigate to="/" replace />} />
                <Route path="/support-tickets/:id" element={canTickets ? <SupportTicketsPage token={session.token} /> : <Navigate to="/" replace />} />
                <Route path="/shipping" element={session.user.Surface === "seller" ? <Navigate to="/my-stores" replace /> : <ShippingMethodsPage />} />
                {(["pricing"] as const).map((section) => (
                  <Route
                    key={section}
                    path={"/" + section}
                    element={
                      session.user.Surface === "seller" ||
                      (section === "pricing" && !financeVisible) ? (
                        <Navigate to="/" replace />
                      ) : (
                        <ManagementPage key={section} section={section} />
                      )
                    }
                  />
                ))}
                {(
                  [
                    "support",
                    "assignments",
                    "notifications",
                    "reports",
                  ] as const
                ).map((section) => (
                  <Route
                    key={section}
                    path={"/" + section}
                    element={section==="reports"?<OperationReportsPage/>:<OperationsPage key={section} section={section} />}
                  />
                ))}
                <Route
                  path="/orders/:id"
                  element={session.user.Surface === "seller" ? <SellerOrderRecord/> : <OrderWorkspaceDetail/>}
                />
                <Route
                  path="/seller-settlements"
                  element={<FinanceOperationsPage financeVisible={financeVisible} walletVisible={walletVisible} />}
                />
                <Route
                  path="/finance-settings"
                  element={!seller && financeVisible ? <FinanceSettingsPage /> : <Navigate to="/" replace />}
                />
                <Route
                  path="/seller-commissions"
                  element={!seller && financeVisible ? <Navigate to="/finance-settings?section=commission" replace /> : <Navigate to="/" replace />}
                />
                <Route
                  path="/finance-tools"
                  element={!seller && financeVisible ? <FinanceToolsRedirect /> : <Navigate to="/" replace />}
                />
                <Route
                  path="/finance-dashboard"
                  element={session.user.Surface === "backoffice" && role === "super-admin" ? <FinanceDashboardPage /> : <Navigate to="/" replace />}
                />
                <Route
                  path="/finance-report"
                  element={seller || financeVisible ? <FinanceReportPage /> : <Navigate to="/" replace />}
                />
                <Route
                  path="/finance"
                  element={
                    !seller && financeVisible ? (
                      <FinancePage />
                    ) : (
                      <Navigate to="/" replace />
                    )
                  }
                />
                <Route
                  path="*"
                  element={
                    <section className="panel detail">
                      <h1>صفحه پیدا نشد</h1>
                      <Link to="/">بازگشت به داشبورد</Link>
                    </section>
                  }
                />
              </Routes>
              </PageErrorBoundary>
              </WorkAreaContext.Provider>
            </WorkspaceContext.Provider>
          )}
          <footer className="page-footer">
            <span>مارکت‌پلیس · بک‌آفیس</span>
            <a href={session.user.Surface === "seller" ? "/guides/seller-guide.html" : "/guides/backoffice-guide.html"} target="_blank" rel="noopener">راهنمای کاربری</a>
            {showReviewLabels && <span>داده آزمون · بدون اتصال واقعی</span>}
          </footer>
        </main>
      </div>
      <PanelMobileNav groups={groups} seller={seller} current={selected} />
      <Snackbar
        open={!!notice}
        autoHideDuration={3500}
        onClose={() => setNotice("")}
        message={notice}
      />
    </div>
  );
}
function SessionApp() {
  const location = useLocation(),
    navigate = useNavigate();
  const [loginSurface, setLoginSurface] = useState(() => initialStaffLoginSurface(location.pathname));
  const [session, setSession] = useState<Session | null>(null);
  const [candidate, setCandidate] = useState(() => {
    const saved = readStaffSession();
    return location.pathname === "/seller-login" && saved?.surface !== "seller" ? null : saved;
  });
  const [restoreError, setRestoreError] = useState("");
  const [restoreAttempt, setRestoreAttempt] = useState(0);
  const [cookieRestore, setCookieRestore] = useState<"pending" | "done">("pending");
  useEffect(() => {
    if (session || candidate || cookieRestore === "done") return;
    if (location.pathname === "/seller-login") {
      setLoginSurface("seller");
      saveStaffLoginSurface("seller");
    }
    const surface = location.pathname === "/seller-login" || loginSurface === "seller" ? "seller" : "backoffice";
    let active = true;
    setRestoreError("");
    void api.resumeSession("", surface).then(result => {
      if (!active) return;
      queryClient.clear();
      setSession(result);
    }).catch(error => {
      if (!active) return;
      if (!(error instanceof ApiError && error.status === 401))
        setRestoreError("بررسی نشست انجام نشد. اتصال را بررسی و دوباره تلاش کنید.");
    }).finally(() => {
      if (active) setCookieRestore("done");
    });
    return () => { active = false; };
  }, [location.pathname, loginSurface, session, candidate, cookieRestore, restoreAttempt]);
  const changeLoginSurface = (surface: StaffLoginSurface) => {
    setLoginSurface(surface);
    saveStaffLoginSurface(surface);
    navigate(surface === "seller" ? "/seller-login" : "/", { replace: true });
  };
  useEffect(() => {
    if (!candidate || session) return;
    let active = true;
    setRestoreError("");
    void api.resumeSession(candidate.token, candidate.surface).then(result => {
      if (!active) return;
      queryClient.clear();
      saveStaffSession(result);
      setSession(result);
    }).catch(error => {
      if (!active) return;
      if (error instanceof ApiError && error.sessionExpired) {
        saveStaffSession(null);
        setCandidate(null);
        queryClient.clear();
      } else setRestoreError("بررسی نشست انجام نشد. اتصال را بررسی و دوباره تلاش کنید.");
    });
    return () => { active = false; };
  }, [candidate, session, restoreAttempt]);
  const acceptSession = (next: Session) => {
    queryClient.clear();
    saveStaffSession(next);
    saveStaffLoginSurface(next.user.Surface);
    setSession(next);
    setCookieRestore("done");
  };
  const logout = () => {
    const token = session?.token ?? candidate?.token;
    const surface = session?.user.Surface ?? candidate?.surface;
    if (token && surface)
      void api
        .logout(token, surface)
        .catch(() => undefined);
    setSession(null);
    setCandidate(null);
    saveStaffSession(null);
    queryClient.clear();
    setCookieRestore("done");
  };
  if (candidate && !session) return <main className="login-form" aria-busy={!restoreError}>
    {restoreError ? <Alert severity="error" action={<Button onClick={() => setRestoreAttempt(value => value + 1)}>تلاش مجدد</Button>}>{restoreError}</Alert> : <p role="status">در حال بررسی نشست…</p>}
    {restoreError && <Button onClick={logout}>بازگشت به ورود</Button>}
  </main>;
  return session?.user.PasswordChangeRequired ? (
    <TemporaryPassword<Session>
      token={session.token}
      surface={session.user.Surface}
      base={import.meta.env.VITE_API_BASE_URL ?? ""}
      onComplete={acceptSession}
      onCancel={logout}
    />
  ) : session ? (
    <Workspace session={session} logout={logout} />
  ) : (
    <LoginPage
      surface={loginSurface}
      onSurfaceChange={changeLoginSurface}
      onLogin={(s) => {
        acceptSession(s);
        if (s.user.Surface === "seller" && location.pathname === "/seller-login")
          navigate("/", { replace: true });
      }}
    />
  );
}
function StaffRoutes() {
  const { pathname, search, hash } = useLocation();
  const canonical = canonicalCatalogLocation(pathname, search, hash);
  return canonical === pathname + search + hash
    ? <SessionApp />
    : <Navigate replace to={canonical} />;
}

export function App() {
  return (
    <ThemeProvider theme={theme}>
      <QueryClientProvider client={queryClient}>
        <BrowserRouter>
          <StaffRoutes />
        </BrowserRouter>
      </QueryClientProvider>
    </ThemeProvider>
  );
}
