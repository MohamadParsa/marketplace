import { RecentlyViewedPage } from "./recently-viewed-page";
import { WishlistProvider } from "./wishlist";
import { WishlistPage } from "./wishlist-page";
import { ComparisonPage } from "./product-comparison";
import { ProductAlertConfirm } from "./product-alerts";
import { CommerceProvider } from "./commerce";
import {
  LoginPage,
  CartPage,
  CheckoutPage,
  OrderPage,
  OrderPaymentResultPage,
  WalletPage,
  AccountPage,
  BusinessPage,
} from "./commerce-pages";
import { CustomerSupportPage } from "./support-page";
import "./commerce.css";
import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { HomePage } from "./home-page";
import { ProductPage } from "./product-page";
import "./product.css";
import { ListingPage } from "./listing-page";
import { isListingLocation } from "./listing-location";
import { installNavigation } from "./navigation";
import { setPageCanonical } from "./page-canonical";
import { setStorefrontStructuredData } from "./structured-data";
import { CampaignPreviewConsent } from "./campaign-preview";
import { startLocalPerformance } from "./local-performance";
import "./home.css";
import "./listing.css";
import "./catalog-density.css";
import "./cherriva-catalog.css";
import "./product-utilities.css";
import { StorefrontVitrineProvider } from "./storefront-vitrine";
import "./vitrine-themes.css";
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
  return <><CampaignPreviewConsent url={url}/><StorefrontRoute url={url}/></>;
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
