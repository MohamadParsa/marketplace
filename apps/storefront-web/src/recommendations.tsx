import { useEffect, useId, useRef, useState } from "react";
import { CatalogImage } from "./catalog-image";
import { apiBase } from "./commerce";
import { Icon, ProductCard, type Card } from "./home-page";
import "./recommendations.css";

const priceFormat = new Intl.NumberFormat("fa-IR", { maximumFractionDigits: 1 });

type Props =
  | { placement: "product"; productId: string }
  | { placement: "added"; productId: string; cartProductIds: string[] }
  | { placement: "cart"; cartProductIds: string[] };

const titles = {
  product: "محصولات مشابه",
  added: "پیشنهاد برای خرید شما",
  cart: "پیشنهاد برای تکمیل سبد خرید",
};

function requestFor(props: Props) {
  if (props.placement === "product") {
    return {
      path: "/storefront/products/" + encodeURIComponent(props.productId) + "/recommendations",
      body: undefined,
    };
  }
  const cartIds = [...new Set(props.cartProductIds.filter(Boolean))].sort();
  if (props.placement === "cart" && !cartIds.length) return undefined;
  return {
    path: "/storefront/cart/recommendations",
    body: JSON.stringify(props.placement === "cart"
      ? { product_ids: cartIds }
      : { product_ids: [props.productId], exclude_ids: cartIds }),
  };
}

function CompactCard({ card }: { card: Card }) {
  return (
    <a className="recommendation-compact-card" href={card.url} data-product-id={card.id}>
      <CatalogImage
        className="recommendation-photo"
        src={card.image_url ? apiBase + card.image_url + (card.image_url.startsWith("/catalog/icons/") ? "?thumb=240" : "") : undefined}
        loading="lazy"
        alt=""
      />
      <span className="recommendation-category">{card.category_name}</span>
      <h3>{card.name}</h3>
      <strong>{priceFormat.format((card.price ?? 0) / 10)} <small>تومان</small></strong>
    </a>
  );
}

export function RecommendationRail(props: Props) {
  const titleId = useId();
  const trackId = useId();
  const marker = useRef<HTMLDivElement>(null);
  const track = useRef<HTMLDivElement>(null);
  const standard = props.placement === "product";
  const [approached, setApproached] = useState(!standard);
  const { path, body } = requestFor(props) ?? {};
  const key = path ? path + (body ?? "") : "";
  const [response, setResponse] = useState<{ key: string; products: Card[] }>();
  const products = response?.key === key ? response.products : undefined;
  const [arrows, setArrows] = useState({ previous: false, next: false });

  useEffect(() => {
    if (approached || !marker.current) return;
    if (typeof IntersectionObserver === "undefined") {
      setApproached(true);
      return;
    }
    const observer = new IntersectionObserver(([entry]) => {
      if (entry.isIntersecting) {
        setApproached(true);
        observer.disconnect();
      }
    }, { rootMargin: "360px 0px" });
    observer.observe(marker.current);
    return () => observer.disconnect();
  }, [approached]);

  useEffect(() => {
    if (!approached || !path) return;
    const controller = new AbortController();
    fetch(apiBase + path, {
      method: body === undefined ? "GET" : "POST",
      ...(body === undefined ? {} : { headers: { "Content-Type": "application/json" }, body, cache: "no-store" as const }),
      credentials: "omit",
      signal: controller.signal,
    })
      .then(async (result) => {
        if (!result.ok) throw Error("Recommendations unavailable");
        return result.json() as Promise<{ products: Card[] }>;
      })
      .then(({ products }) => {
        if (!controller.signal.aborted) {
          setResponse({ key, products: products.filter(card => card.price !== null && card.price > 0) });
        }
      })
      .catch(() => {
        if (!controller.signal.aborted) setResponse({ key, products: [] });
      });
    return () => controller.abort();
  }, [approached, path, body, key]);

  useEffect(() => {
    const element = track.current;
    if (!element || !products?.length) return;
    const update = () => {
      const current = Math.abs(element.scrollLeft);
      setArrows({ previous: current > 1, next: current + element.clientWidth < element.scrollWidth - 1 });
    };
    update();
    element.addEventListener("scroll", update, { passive: true });
    const resize = typeof ResizeObserver === "undefined" ? undefined : new ResizeObserver(update);
    resize?.observe(element);
    return () => {
      resize?.disconnect();
      element.removeEventListener("scroll", update);
    };
  }, [products]);

  if (!products?.length) return standard && !approached ? <div ref={marker} className="recommendation-marker" aria-hidden="true" /> : null;
  const title = titles[props.placement];
  function scroll(direction: -1 | 1) {
    const element = track.current;
    if (!element) return;
    element.scrollBy({
      left: direction * Math.floor(element.clientWidth * 0.8),
      behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth",
    });
  }
  return (
    <section className={`recommendations ${standard ? "recommendation-standard" : "recommendation-compact"}`}
      aria-labelledby={titleId} data-recommendations={props.placement}>
      <div className="recommendation-heading">
        <h2 id={titleId}>{title}</h2>
        {(arrows.previous || arrows.next) && <div className="recommendation-controls">
          <button type="button" className="recommendation-previous" aria-label="پیشنهادهای قبلی"
            aria-controls={trackId} disabled={!arrows.previous} onClick={() => scroll(1)}><Icon name="arrow" /></button>
          <button type="button" aria-label="پیشنهادهای بعدی" aria-controls={trackId}
            disabled={!arrows.next} onClick={() => scroll(-1)}><Icon name="arrow" /></button>
        </div>}
      </div>
      <div ref={track} className="recommendation-track" id={trackId} role="group" tabIndex={0} aria-label={title} dir="rtl">
        {products.map(card => standard ? <ProductCard key={card.id} card={card} /> : <CompactCard key={card.id} card={card} />)}
      </div>
    </section>
  );
}
