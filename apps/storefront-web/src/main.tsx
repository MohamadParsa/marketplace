
import { WishlistProvider } from "./wishlist";

import { CommerceProvider } from "./commerce";

import "./commerce.css";
import { lazy, StrictMode, Suspense, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { HomePage } from "./home-page";

import "./product.css";

import { isListingLocation } from "./listing-location";
import { installNavigation } from "./navigation";
import { RouteErrorBoundary } from "./route-error-boundary";
import { setPageCanonical } from "./page-canonical";
import { setStorefrontStructuredData } from "./structured-data";
import { CampaignPreviewConsent } from "./campaign-preview";
import { AnalyticsPrivacy } from "./analytics-privacy";
import { startLocalPerformance } from "./local-performance";
import "./home.css";
import "./initial-storefront.css";
import "./listing.css";
import "./catalog-density.css";
import "./cherriva-catalog.css";
import "./product-utilities.css";
import { StorefrontVitrineProvider } from "./storefront-vitrine";
import "./vitrine-themes.css";

const ProductPage = lazy(() => import("./product-page").then(module => ({ default: module.ProductPage })));
const ListingPage = lazy(() => import("./listing-page").then(module => ({ default: module.ListingPage })));
const RecentlyViewedPage = lazy(() => import("./recently-viewed-page").then(module => ({ default: module.RecentlyViewedPage })));
const WishlistPage = lazy(() => import("./wishlist-page").then(module => ({ default: module.WishlistPage })));
const ComparisonPage = lazy(() => import("./product-comparison").then(module => ({ default: module.ComparisonPage })));
const ProductAlertConfirm = lazy(() => import("./product-alerts").then(module => ({ default: module.ProductAlertConfirm })));
const CustomerSupportPage = lazy(() => import("./support-page").then(module => ({ default: module.CustomerSupportPage })));
const commercePages = () => import("./commerce-pages");
const LoginPage = lazy(() => commercePages().then(module => ({ default: module.LoginPage })));
const CartPage = lazy(() => commercePages().then(module => ({ default: module.CartPage })));
const CheckoutPage = lazy(() => commercePages().then(module => ({ default: module.CheckoutPage })));
const OrderPage = lazy(() => commercePages().then(module => ({ default: module.OrderPage })));
const OrderPaymentResultPage = lazy(() => commercePages().then(module => ({ default: module.OrderPaymentResultPage })));
const WalletPage = lazy(() => commercePages().then(module => ({ default: module.WalletPage })));
const AccountPage = lazy(() => commercePages().then(module => ({ default: module.AccountPage })));
const BusinessPage = lazy(() => commercePages().then(module => ({ default: module.BusinessPage })));

function App() {
  const [url, setURL] = useState(location.pathname + location.search);
  useEffect(() => {
    let current = location.pathname + location.search;
    const sync = () => {
      const next = location.pathname + location.search;
      if (next === current) return;
      current = next;
      setStorefrontStructuredData();
      setPageCanonical("");
      setURL(next);
    };
    addEventListener("popstate", sync);
    addEventListener("cherriva:navigate", sync);
    const uninstall = installNavigation();
    return () => {
      uninstall();
      removeEventListener("popstate", sync);
      removeEventListener("cherriva:navigate", sync);
    };
  }, []);
  return <>
    <CampaignPreviewConsent url={url} />
    <AnalyticsPrivacy url={url} />
    <RouteErrorBoundary resetKey={url}>
      <Suspense fallback={<main className="sf-initial" role="status">در حال بارگیری صفحه…</main>}>
        <StorefrontRoute url={url} />
      </Suspense>
    </RouteErrorBoundary>
  </>;
}

function StorefrontRoute({ url }: { url: string }) {
  const path = url.split("?")[0];
  if (path === "/login") return <LoginPage />;
  if (path === "/cart") return <CartPage />;
  if (path === "/compare") return <ComparisonPage search={url.split("?")[1] ?? ""} />;
  if (path === "/product-alerts/confirm") return <ProductAlertConfirm />;
  if (path === "/checkout") return <CheckoutPage />;
  const paymentResult = path.match(/^\/checkout\/payment-result\/(\d+)$/);
  if (paymentResult) {
    const attempt = new URLSearchParams(url.split("?")[1]).get("payment") ?? "";
    return <OrderPaymentResultPage key={url} number={paymentResult[1]} attempt={attempt} />;
  }
  if (path === "/account/recently-viewed") return <RecentlyViewedPage />;
  if (path === "/account/wishlist") return <WishlistPage />;
  if (path === "/wallet") return <WalletPage />;
  if (path === "/account/orders" || path.startsWith("/account/orders/"))
    return <OrderPage key={path} id={path.split("/")[3]} />;
  if (path === "/account/support" || path.startsWith("/account/support/"))
    return <CustomerSupportPage key={url} ticketID={path.split("/")[3]} orderNumber={new URLSearchParams(url.split("?")[1]).get("order") ?? ""} />;
  if (path === "/account" || path === "/account/addresses")
    return <AccountPage key={path} addresses={path.endsWith("/addresses")} />;
  if (path.startsWith("/info/"))
    return <BusinessPage slug={path.split("/")[2]} />;
  if (url.startsWith("/product/"))
    return <ProductPage key={url.split("?")[0]} url={url} />;
  return isListingLocation(path) ? (
    <ListingPage url={url} />
  ) : (
    <HomePage />
  );
}
startLocalPerformance();
createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <StorefrontVitrineProvider>
      <CommerceProvider>
        <WishlistProvider>
          <App />
        </WishlistProvider>
      </CommerceProvider>
    </StorefrontVitrineProvider>
  </StrictMode>,
);
