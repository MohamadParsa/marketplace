import { useVitrine, VitrineLogo, vitrineBrand } from "./storefront-vitrine";
import { setPageCanonical } from "./page-canonical";
import { setStorefrontStructuredData, type StructuredData } from "./structured-data";
import { usePublicBusiness, businessPages, SocialIcon, SupportPhoneLink } from "./business-content";
import { EnamadSeal } from "./enamad-seal";
import { ZibalSeal } from "./zibal-seal";
import { HeartIcon, useWishlist } from "./wishlist";
import { CatalogImage } from "./catalog-image";
import { CardFeatures, type CardFeature } from "./card-features";
import { CardColorSwatches } from "./card-color-swatches";
import { HomeCatalogSkeleton } from "./catalog-loading";
import "./header-actions.css";
import { CategoryMenu } from "./category-menu";
import { useEffect, useId, useRef, useState } from "react";
import { useCommerce } from "./commerce";
import { SearchBox } from "./search-box";
import { ManagedBanners, ManagedBrandLogos, ManagedCircles, ManagedSlideshow, type ManagedBannerItem, type ManagedBannerKind, type ManagedCircleItem } from "./home-managed-sections";
import { itemPalette, paletteStyle, productRailPalette, type HomePalette, type HomePresentation } from "./home-appearance";
import { BrandMotionPreview, localGrowthPreview } from "./local-growth-preview";
import { CampaignBanners } from "./campaign-visuals";
import { HomeCarouselButtons, useHomeCarousel, useHomeDrag } from "./home-carousel";
import "./home-carousel.css";
const api = import.meta.env.VITE_API_BASE_URL ?? "";
interface HomeCategory {
  id: string;
  name: string;
  url: string;
  image_url: string;
  count: number;
}
export interface Card {
  appearance?: HomePalette;
  inactive?: boolean;
  available?: boolean;
  features?: CardFeature[];
  available_colors?: string[];
  regular_price?: number;
  discount_percent?: number;
  id: string;
  name: string;
  category_name: string;
  url: string;
  image_url: string;
  price: number | null;
  offer_id?: string;
  variant_id?: string;
}
interface Rail {
  key: string;
  title: string;
  description?: string;
  category_id: string;
  url: string;
  products: Card[];
}
interface Banner {
  id: string;
  config: {
    desktop_id: string;
    mobile_id: string;
    alt: string;
    link: string;
    placement?: string;
    catalog_category_id?: string;
  };
}
type ManagedHomeSection = { id: string; title: string; description: string } & HomePresentation & (
  { legacy_source: string; kind: ManagedBannerKind | "circles" | "products" } |
  { kind: ManagedBannerKind; banners: ManagedBannerItem[] } |
  { kind: "slideshow"; banners: ManagedBannerItem[]; interval_seconds: number } |
  { kind: "circles" | "category-tiles" | "brand-logos"; circles: ManagedCircleItem[] } |
  { kind: "products" | "special-offers"; rail: Rail }
);
const keys = ["mobile", "earbuds", "power-bank", "smartwatch"];
const primaryCategoryIcons = new Map([
  ["/category/mobile", "mobile"],
  ["/category/headphone", "earbuds"],
  ["/category/mobile-accessories", "power-bank"],
  ["/category/smart-watch", "smartwatch"],
  ["/category/memory-and-storage", "storage"],
  ["/category/gold", "jewelry"],
]);
const paths: Record<string, React.ReactNode> = {
  mobile: (
    <>
      <rect x="8" y="3" width="16" height="26" rx="3" />
      <path d="M13 7h6M14 25h4" />
    </>
  ),
  earbuds: (
    <>
      <path d="M5 15V11a11 11 0 0 1 22 0v4" />
      <rect x="3" y="13" width="6" height="12" rx="3" />
      <rect x="23" y="13" width="6" height="12" rx="3" />
    </>
  ),
  "power-bank": (
    <>
      <rect x="6" y="7" width="20" height="20" rx="4" />
      <path d="M12 3h8M17 12l-4 7h6l-4 5" />
    </>
  ),
  smartwatch: (
    <>
      <rect x="8" y="9" width="16" height="15" rx="4" />
      <path d="M12 9V3h8v6m-8 15v5h8v-5m-4-12v5l3 2" />
    </>
  ),
  storage: <><rect x="4" y="7" width="24" height="18" rx="4" /><path d="M5 18h22m-18 3h4m9 0h1" /></>,
  jewelry: <path d="M4 13l5-6h14l5 6-12 13Zm0 0h24M9 7l7 19 7-19" />,
  search: (
    <>
      <circle cx="14" cy="14" r="8" />
      <path d="m20 20 7 7" />
    </>
  ),
  user: (
    <>
      <circle cx="16" cy="10" r="5" />
      <path d="M6 29v-3a10 10 0 0 1 20 0v3" />
    </>
  ),
  bag: (
    <>
      <path d="M6 10h20l2 19H4L6 10Z" />
      <path d="M11 11V7a5 5 0 0 1 10 0v4" />
    </>
  ),
  arrow: <path d="m20 6-10 10 10 10" />,
  chevron: <path d="m8 12 8 8 8-8" />,
  sparkle: <path d="m16 4 2.4 7.6L26 14l-7.6 2.4L16 24l-2.4-7.6L6 14l7.6-2.4L16 4ZM6 20v8m-4-4h8m15-3v6m-3-3h6" />,
};
export function Icon({ name }: { name: string }) {
  return (
    <svg
      viewBox="0 0 32 32"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {paths[name] ?? paths.mobile}
    </svg>
  );
}
function Price({ value }: { value: number }) {
  return (
    <span className="lh-price">
      <strong>
        {new Intl.NumberFormat("fa-IR", { maximumFractionDigits: 1 }).format(
          value / 10,
        )}
      </strong>
      <small>تومان</small>
    </span>
  );
}
export function ProductCard({ card, defaults }: { card: Card; defaults?: HomePalette }) {
  const unavailable = card.price === null || card.available === false;
  const availabilityLabel = card.inactive ? "غیرقابل خرید" : "ناموجود";
  return (
    <a
      className={`lh-product ${unavailable ? "is-unavailable" : ""}`}
      href={card.url}
      data-product-id={card.id}
      style={paletteStyle(itemPalette(defaults, card.appearance), "item")}
    >
      <div className="lh-product-image">
        <CatalogImage
          src={card.image_url ? api + card.image_url + (card.image_url.startsWith("/catalog/icons/") ? "?thumb=480" : "") : undefined}
          alt={card.name}
          loading="lazy"
        />
        {unavailable
          ? <span className="lh-stock-badge" aria-hidden="true">{availabilityLabel}</span>
          : <CardColorSwatches colors={card.available_colors} />}
      </div>
      <span className="lh-category-name">{card.category_name}</span>
      <h3>{card.name}</h3>
      <CardFeatures features={card.features} />
      <div className="lh-product-price">
        {card.price !== null &&
        card.available !== false &&
        card.regular_price &&
        card.regular_price > card.price ? (
          <span className="lh-before-price">
            <del>
              {new Intl.NumberFormat("fa-IR", {
                maximumFractionDigits: 1,
              }).format(card.regular_price / 10)}
            </del>
            <b>
              {card.discount_percent
                ? `${new Intl.NumberFormat("fa-IR").format(card.discount_percent)}٪`
                : "ویژه"}
            </b>
          </span>
        ) : (
          <span className="lh-price-label">
            {card.available === false ? "فعلاً قابل خرید نیست" : "قیمت نقدی از"}
          </span>
        )}
        {card.price !== null && card.available !== false ? (
          <Price value={card.price} />
        ) : (
          <strong className="lh-unavailable">{availabilityLabel}</strong>
        )}
        <span className="lh-card-details" aria-hidden="true"><span>مشاهدهٔ کالا</span><Icon name="arrow" /></span>
      </div>
    </a>
  );
}
const homePriceFormat = new Intl.NumberFormat("fa-IR", { maximumFractionDigits: 1 });

function HomeProductCard({ card, defaults }: { card: Card; defaults?: HomePalette }) {
  const available = card.price !== null && card.available !== false;
  const previous = available && card.regular_price && card.regular_price > (card.price ?? 0) ? card.regular_price : undefined;
  const availability = card.inactive ? "غیرقابل خرید" : "ناموجود";
  const discount = previous && card.discount_percent ? homePriceFormat.format(card.discount_percent) + "٪" : undefined;
  return <a className="lh-home-card" href={card.url} data-product-id={card.id}
    style={paletteStyle(itemPalette(defaults, card.appearance), "item")}>
    <div className="lh-home-card-photo">
      <CatalogImage src={card.image_url ? api + card.image_url + (card.image_url.startsWith("/catalog/icons/") ? "?thumb=480" : "") : undefined}
        alt="" loading="lazy" />
      {available ? <><CardColorSwatches colors={card.available_colors} />
        {discount && <span className="lh-home-card-discount" aria-label={`تخفیف ${discount}`}>{discount}</span>}
      </> : <span className="lh-stock-badge" aria-hidden="true">{availability}</span>}
    </div>
    <div className="lh-home-card-body">
      <span className="lh-home-card-category">{card.category_name}</span>
      <h3 className="lh-home-card-title">{card.name}</h3>
      <div className="lh-home-card-price">
        <div>
          <div className="lh-home-card-previous">{previous !== undefined && <del>{homePriceFormat.format(previous / 10)}</del>}</div>
          {available && card.price !== null
            ? <Price value={card.price} />
            : <strong>{availability}</strong>}
        </div>
        <span className="lh-home-card-details" aria-hidden="true"><Icon name="arrow" /></span>
      </div>
    </div>
  </a>;
}

function ProductRail({
  rail,
  special = false,
  presentation,
  sectionId,
}: {
  rail: Rail;
  special?: boolean;
  presentation?: HomePresentation;
  sectionId?: string;
}) {
  const carousel = useHomeCarousel<HTMLDivElement>(rail.products.length);
  const trackId = useId();
  const palette = productRailPalette(sectionId, presentation?.appearance);
  if (!rail.products.length) return null;
  const heading = !presentation?.hide_heading && rail.title;
  const sectionName = rail.title || (special ? "تخفیف‌های ویژه" : "محصولات");
  const scrollable = carousel.previous || carousel.next;
  return (
    <section
      className={`lh-rail lh-home-product-rail ${special && !sectionId ? "lh-special" : ""} ${palette?.tone === "cherry" ? "lh-rail-featured" : ""}`}
      aria-labelledby={heading ? `rail-${rail.key}` : undefined}
      aria-label={heading ? undefined : sectionName}
      data-rail={rail.key}
      data-home-section={sectionId}
      data-decorated={Boolean(palette?.background || palette?.background_end)}
      data-hidden-heading={presentation?.hide_heading}
      style={paletteStyle(palette)}
    >
      <div className="lh-section-heading">
        {heading && <div>
          <span className="lh-home-rail-icon" aria-hidden="true"><Icon name="sparkle" /></span>
          <h2 id={`rail-${rail.key}`}>{rail.title}</h2>
        </div>}
        <div className="lh-rail-tools">
          {rail.url && (
            <a href={rail.url}>
              {special ? "همهٔ تخفیف‌ها" : "مشاهدهٔ بیشتر"} <Icon name="arrow" />
            </a>
          )}
          {scrollable && <HomeCarouselButtons id={trackId} label={sectionName} previous={carousel.previous} next={carousel.next} move={carousel.move} />}
        </div>
      </div>
      {!presentation?.hide_heading && rail.description && <p className="lh-section-description">{rail.description}</p>}
      <div id={trackId} className="lh-products lh-carousel-track lh-home-card-track" ref={carousel.ref}
        tabIndex={scrollable ? 0 : undefined} aria-label={sectionName} {...carousel.props}>
        {rail.products.map((p) => <HomeProductCard key={p.id} card={p} defaults={presentation?.item_appearance} />)}
      </div>
      {scrollable && <div className="lh-home-rail-position" aria-hidden="true">
        {[0, 1, 2].map(position => <span key={position} data-active={position === carousel.position} />)}
      </div>}
    </section>
  );
}
function Hero({ banners, photos, title, description, hideHeading }: { banners: Banner[]; photos: Card[]; title: string; description: string; hideHeading?: boolean }) {
  const [index, setIndex] = useState(0);
  const [broken, setBroken] = useState<string[]>([]);
  const trackId = useId();
  const valid = banners.filter(
    (b) => b.config.placement !== "promo" && !broken.includes(b.id),
  );
  const multiple = valid.length > 1;
  const { handlers: gesture } = useHomeDrag<HTMLElement>("slides", multiple, move);
  const mediaClass = `lh-hero-media${multiple ? " lh-slide-gesture" : ""}`;

  function move(step: -1 | 1) {
    if (multiple) setIndex((value) => (value + step + valid.length) % valid.length);
  }
  const b = valid[index % Math.max(1, valid.length)];
  const visual = b ? (
    <CatalogImage
      src={
        api + `/content/banner-media/${encodeURIComponent(b.config.desktop_id)}`
      }
      mobileSrc={
        api + `/content/banner-media/${encodeURIComponent(b.config.mobile_id)}`
      }
      alt={b.config.alt}
      fetchPriority="high"
      onError={() => setBroken((x) => [...x, b.id])}
    />
  ) : null;
  return (
    <section
      className={`lh-hero ${b ? "with-media" : ""}`}
      aria-label="پیشنهادهای چریوا"
    >
      {b ? (
        b.config.link ? (
          <a id={trackId} className={mediaClass} href={b.config.link} {...gesture}>
            {visual}
          </a>
        ) : (
          <div id={trackId} className={mediaClass} {...gesture}>{visual}</div>
        )
      ) : (
        <>
          <div className="lh-hero-copy">
            <span className="lh-eyebrow">CHERRIVA / انتخابی به سلیقه تو</span>
            {!hideHeading && title && <h2 className="lh-hero-title">{title}</h2>}
            {!hideHeading && description && <p>{description}</p>}
            <a href="#home-categories" className="lh-primary">
              دسته‌ها را ببین <Icon name="arrow" />
            </a>
          </div>
          <div
            className={`lh-hero-art ${photos.length ? "has-photos" : ""}`}
            aria-hidden="true"
          >
            {photos.length > 0 && (
              <div className="lh-hero-photos">
                {photos.slice(0, 2).map((p) => (
                  <img src={api + p.image_url} alt="" key={p.id} />
                ))}
              </div>
            )}
            <span className="lh-orbit one" />
            <span className="lh-orbit two" />
            <div className="lh-art-phone">
              <span />
              <i />
              <b>C</b>
            </div>
            <div className="lh-art-watch">
              <Icon name="smartwatch" />
            </div>
            <span className="lh-art-label">cherriva</span>
          </div>
        </>
      )}
      {multiple && (
        <div className="lh-legacy-hero-arrows"><HomeCarouselButtons id={trackId} label={title || "بنرها"} move={move} /></div>
      )}
      {multiple && (
        <div className="lh-hero-dots">
          {valid.map((x, i) => (
            <button
              key={x.id}
              type="button"
              aria-label={`بنر ${i + 1}`}
              aria-pressed={index % valid.length === i}
              onClick={() => setIndex(i)}
            />
          ))}
        </div>
      )}
    </section>
  );
}
function PromoBanners({
  banners,
  rails,
}: {
  banners: Banner[];
  rails: Rail[];
}) {
  const [broken, setBroken] = useState<string[]>([]);
  const promos = banners
    .filter(
      (b) =>
        b.config.placement === "promo" &&
        !broken.includes(b.id) &&
        (!b.config.catalog_category_id ||
          rails.some(
            (r) =>
              r.category_id === b.config.catalog_category_id &&
              r.products.length > 0,
          )),
    )
    .slice(0, 2);
  return promos.length ? (
    <section className="lh-promos" aria-label="بنرهای منتخب">
      {promos.map((b) => {
        const rail = rails.find(
          (r) => r.category_id === b.config.catalog_category_id,
        );
        const product = rail?.products[0];
        if (b.config.catalog_category_id && rail && product)
          return (
            <a
              key={b.id}
              className={`lh-catalog-promo promo-${rail.key}`}
              data-category-id={rail.category_id}
              href={rail.url}
            >
              <div>
                <span className="lh-eyebrow">منتخب‌های چریوا</span>
                <h2>{b.config.alt || rail.title}</h2>
                <p>از میان مدل‌های موجود، همراه دلخواهت را انتخاب کن.</p>
                <b className="lh-promo-cta">
                  مدل‌های موجود را ببین <Icon name="arrow" />
                </b>
              </div>
              <CatalogImage
                className="lh-promo-product-image"
                src={api + product.image_url}
                alt={product.name}
                loading="lazy"
                onError={() => setBroken((x) => [...x, b.id])}
              />
            </a>
          );
        const visual = (
          <CatalogImage
            className="lh-promo-static-image"
            src={api + `/content/banner-media/${b.config.desktop_id}`}
            mobileSrc={api + `/content/banner-media/${b.config.mobile_id}`}
            alt={b.config.alt}
            loading="lazy"
            onError={() => setBroken((x) => [...x, b.id])}
          />
        );
        return b.config.link ? (
          <a href={b.config.link} key={b.id}>
            {visual}
          </a>
        ) : (
          <div key={b.id}>{visual}</div>
        );
      })}
    </section>
  ) : null;
}
function legacyCategoryTiles(categories: HomeCategory[]) {
  // Compatibility for layouts that have not yet been converted in backoffice.
  return Array.from(primaryCategoryIcons.entries()).flatMap(([url, icon]) =>
    categories.filter(category => category.url === url).map(category => ({
      title: category.name, link: category.url, icon,
    })),
  );
}
export function HomePage() {
  const site = useVitrine();
  const isHome = location.pathname === "/";
  useEffect(() => {
    if (!isHome) return;
    document.title = site.kind === "main" ? "خرید آنلاین کالای دیجیتال و طلا | چریوا" : site.name;
    for (const [name, content] of [
      [
        "description",
        site.kind === "main"
          ? "در چریوا کالاهای دیجیتال، لوازم جانبی و طلا را ببینید و قیمت، موجودی و شرایط فروشنده‌ها را مقایسه کنید."
          : "دسته‌ها و کالاهای این ویترین را مرور کنید.",
      ],
      ["keywords", ""],
    ]) {
      const m = document.head.querySelector<HTMLMetaElement>(
        'meta[name="' + name + '"]',
      );
      if (m) m.content = content;
    }
  }, [isHome, site]);
  const [availableCategories, setAvailableCategories] = useState<
    HomeCategory[]
  >([]);
  const [special, setSpecial] = useState<Card[]>([]);
  const [specialUrl, setSpecialUrl] = useState("/offers");
  const [rails, setRails] = useState<Rail[]>([]);
  const [managed, setManaged] = useState<ManagedHomeSection[]>();
  const [banners, setBanners] = useState<Banner[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    if (!isHome) return;
    const controller = new AbortController();
    setLoading(true);
    setError(false);
    void fetch(api + "/storefront/home", { signal: controller.signal })
      .then(async (r) => {
        if (!r.ok) throw Error();
        const data = (await r.json()) as {
          structured_data?: StructuredData;
          canonical_url?: string;
          rails: Rail[];
          categories: HomeCategory[];
          special_offers: Card[];
          special_offers_url: string;
          managed_sections?: ManagedHomeSection[];
          banners: Banner[];
        };
        if (
          data.rails.length !== 4 ||
          data.rails.some((r, i) => r.key !== keys[i])
        )
          throw Error();
        if (controller.signal.aborted) return;
        if (location.pathname === "/") {
          setStorefrontStructuredData(data.structured_data);
          setPageCanonical(data.canonical_url ?? "");
        }
        setRails(data.rails);
        setBanners(data.banners ?? []);
        setManaged(data.managed_sections);
        setAvailableCategories(
          data.categories.filter((c: { count: number }) => c.count > 0),
        );
        setSpecial(data.special_offers);
        setSpecialUrl(data.special_offers_url);
      })
      .catch(() => {
        if (!controller.signal.aborted) setError(true);
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [attempt, isHome]);
  useEffect(() => {
    if (loading || location.pathname !== "/" || !location.hash) return;
    const target = document.getElementById(location.hash.slice(1));
    target?.scrollIntoView();
  }, [loading]);
  const categories = rails.filter((r) => r.url);
  const firstTileSection = managed?.find(section => section.kind === "category-tiles")?.id;
  const heroPhotos = rails.slice(0, 2).flatMap((r) => r.products.slice(0, 1));
  const legacyTiles = legacyCategoryTiles(availableCategories);
  const campaigns = site.kind === "main" ? <CampaignBanners
    audio={availableCategories.find(category => category.url === "/category/handsfree")?.url ??
      availableCategories.find(category => category.url === "/category/headphone")?.url}
    watch={availableCategories.find(category => category.url === "/category/smart-watch")?.url}
  /> : null;
  function renderManaged(section: ManagedHomeSection, index: number) {
    if ("legacy_source" in section) {
      let content;
      switch (section.legacy_source) {
        case "hero":
          if (!heroPhotos.length && !banners.some(b => b.config.placement === "hero")) return null;
          content = <Hero banners={banners} photos={heroPhotos} title={section.title} description={section.description} hideHeading={section.hide_heading} />;
          break;
        case "categories":
          if (!legacyTiles.length) return null;
          content = <ManagedCircles id="legacy-categories" title={section.title} description={section.description} hide_heading={section.hide_heading} circles={legacyTiles}
            rectangular anchorId="home-categories" renderIcon={name => <Icon name={name} />} />;
          break;
        case "special":
          if (!special.length) return null;
          content = <ProductRail special presentation={section} rail={{ key: "special", title: section.title, description: section.description, category_id: "", url: specialUrl, products: special }} />;
          break;
        case "promos": content = <PromoBanners banners={banners} rails={rails} />; break;
        default: {
          const position = rails.findIndex(rail => rail.key === section.legacy_source);
          if (position < 0 || !rails[position].products.length) return null;
          content = <ProductRail rail={{ ...rails[position], title: section.title, description: section.description }} presentation={section} />;
        }
      }
      return <div key={section.id} data-home-section={section.id} style={{ display: "contents" }}>{content}</div>;
    }
    if ("rail" in section) return <ProductRail key={section.id} rail={section.rail} sectionId={section.id} presentation={section} special={section.kind === "special-offers"} />;
    if (section.kind === "brand-logos" && "circles" in section) return <ManagedBrandLogos key={section.id} {...section} />;
    if ("circles" in section) return <ManagedCircles key={section.id} {...section} rectangular={section.kind === "category-tiles"}
      anchorId={section.id === firstTileSection ? "home-categories" : undefined} renderIcon={name => <Icon name={name} />} />;
    if (section.kind === "slideshow") return <ManagedSlideshow key={section.id} {...section} eager={index === 0} />;
    return <ManagedBanners key={section.id} {...section} />;
  }
  const digitalLead = site.theme === "digital" && managed?.[0]?.kind === "slideshow" && managed[1]?.kind === "banner-pair";
  const sections = digitalLead && managed ? <><div className="vitrine-digital-hero">{managed.slice(0, 2).map(renderManaged)}</div>{managed.slice(2).map((section, index) => renderManaged(section, index + 2))}</> : managed?.map((section, index) => section.id === firstTileSection ?
    <div key={section.id} style={{ display: "contents" }}>{renderManaged(section, index)}{campaigns}</div> : renderManaged(section, index));
  const preview = localGrowthPreview();
  const featuredRails = managed?.flatMap(section => "rail" in section && section.rail.products.length ? [section.rail] : []) ?? [];
  const availableRail = [...rails, ...featuredRails].find(rail => rail.products.some(product => product.price && product.image_url));
  const spotlight = availableRail?.products.find(product => product.price && product.image_url);
  const tilePreview = legacyTiles.length ? <ManagedCircles id="preview-categories" title="دسته‌بندی‌ها" description="" circles={legacyTiles}
    rectangular renderIcon={name => <Icon name={name}/>}/> : null;
  const fallback = <>{(heroPhotos.length || banners.some(b => b.config.placement === "hero")) ? <Hero banners={banners} photos={heroPhotos} title="چریوا" description="دنیایی برای انتخاب تو"/> : null}
    {tilePreview}{campaigns}{rails.map(rail => rail.products.length ? <ProductRail key={rail.key} rail={rail}/> : null)}</>;
  const configuredLead = managed?.find(section => section.kind === "slideshow" || ("legacy_source" in section && section.legacy_source === "hero"));
  const configuredTiles = managed?.find(section => section.kind === "category-tiles");
  const previewHome = preview === "home-config" || preview === "home-product";
  const content = preview === "motion" ? <BrandMotionPreview/> : previewHome ? <>
    {preview === "home-config" && configuredLead ? renderManaged(configuredLead, 0) : spotlight && <section className="growth-home-preview">
      <div>
        <h1>{spotlight.name}</h1>
        <p>{spotlight.category_name}</p>
        <a href={spotlight.url} className="lh-primary">مشاهدهٔ کالا</a>
      </div>
      <CatalogImage src={api + spotlight.image_url} alt={spotlight.name}/>
    </section>}
    {configuredTiles ? renderManaged(configuredTiles, 1) : tilePreview}
    {availableRail && <ProductRail rail={availableRail}/>}
    {managed?.filter(section => section.id !== configuredLead?.id && section.kind !== "category-tiles" &&
      !("rail" in section && section.rail.key === availableRail?.key) &&
      !("legacy_source" in section && section.legacy_source === "categories")).map(renderManaged)}
  </> : sections ?? fallback;
  return (
    <div className="launch-home cherriva-home" dir="rtl">
      <a className="lh-skip" href="#main">
        رفتن به محتوا
      </a>
      <SiteHeader />
      <main id="main" className="lh-wrap">
        {!isHome ? (
          <section className="lh-route-unavailable">
            <h1>این صفحه در دسترس نیست.</h1>
            <a href="/" className="lh-primary">
              بازگشت به صفحه اصلی
            </a>
          </section>
        ) : (
          <>
            {!preview && <section className="lh-store-intro" aria-labelledby="lh-store-intro-title">
              <div>
                <h1 id="lh-store-intro-title">{site.kind === "main" ? "خرید آنلاین کالای دیجیتال و طلا" : site.name}</h1>
                <p>{site.kind === "main"
                  ? "قیمت، موجودی و شرایط فروشنده‌ها را قبل از خرید مقایسه کنید."
                  : "دسته‌ها و کالاهای این ویترین را مرور کنید."}</p>
              </div>
              <a className="lh-primary" href={firstTileSection ? "#home-categories" : "/search"}>
                مشاهدهٔ محصولات <Icon name="arrow" />
              </a>
            </section>}
            {loading ? (
              <HomeCatalogSkeleton />
            ) : error ? (
              <div className="lh-error" role="alert">
                <h2>دریافت محصولات انجام نشد.</h2>
                <p>ارتباط را بررسی کنید و دوباره تلاش کنید.</p>
                <button
                  className="lh-primary"
                  onClick={() => setAttempt((x) => x + 1)}
                >
                  تلاش دوباره
                </button>
              </div>
            ) : content}
          </>
        )}
      </main>
      <SiteFooter categories={categories} />
    </div>
  );
}

type HeaderCategory = { key: string; title: string; url: string };
function HeaderActionIcon({ kind }: { kind: "account" | "cart" }) {
  return (
    <svg
      className="header-action-icon"
      viewBox="0 0 32 32"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.65"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {kind === "account" ? (
        <>
          <circle cx="16" cy="10.5" r="4.5" />
          <path d="M7.5 26c.5-5.1 3.5-8 8.5-8s8 2.9 8.5 8" />
        </>
      ) : (
        <>
          <path d="M8 11h16l1.4 14.8a2 2 0 0 1-2 2.2H8.6a2 2 0 0 1-2-2.2L8 11Z" />
          <path d="M11.5 12V8a4.5 4.5 0 0 1 9 0v4" />
          <path d="M12.5 22h7" opacity=".35" />
        </>
      )}
    </svg>
  );
}
export function SiteHeader() {
  const site = useVitrine();
  const { token, cart, logout } = useCommerce();
  const wishlist = useWishlist();
  const profileRef = useRef<HTMLDetailsElement>(null);
  const keepMenuInViewport = () => {
    const profile = profileRef.current;
    const menu = profile?.querySelector("nav");
    if (!profile?.open || !menu) return;
    const left = profile.getBoundingClientRect().left;
    const target = Math.max(8, Math.min(left, document.documentElement.clientWidth - menu.offsetWidth - 8));
    menu.style.setProperty("--profile-menu-offset", (target - left) + "px");
  };
  useEffect(() => {
    const dismiss = (restore = false) => {
      if (profileRef.current?.open) {
        profileRef.current.open = false;
        if (restore)
          profileRef.current.querySelector<HTMLElement>("summary")?.focus();
      }
    };
    const outside = (e: PointerEvent | FocusEvent) => {
      if (!profileRef.current?.contains(e.target as Node)) dismiss();
    };
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape" && profileRef.current?.open) {
        e.preventDefault();
        dismiss(true);
      }
    };
    const route = () => dismiss();
    window.addEventListener("resize", keepMenuInViewport);
    document.addEventListener("pointerdown", outside);
    document.addEventListener("focusin", outside);
    document.addEventListener("keydown", key);
    addEventListener("cherriva:navigate", route);
    addEventListener("cherriva:category-menu-open", route);
    addEventListener("popstate", route);
    return () => {
      window.removeEventListener("resize", keepMenuInViewport);
      document.removeEventListener("pointerdown", outside);
      document.removeEventListener("focusin", outside);
      document.removeEventListener("keydown", key);
      removeEventListener("cherriva:navigate", route);
      removeEventListener("cherriva:category-menu-open", route);
      removeEventListener("popstate", route);
    };
  }, []);
  const count = cart?.item_count ?? 0;
  const cartStatus = count
    ? `${count.toLocaleString("fa-IR")} کالا در سبد خرید`
    : "سبد خرید خالی است";
  return (
    <>
      {" "}
      <div className="lh-topline">{vitrineBrand("چریوا؛ انتخابی ساده برای زندگی امروز", site)}</div>
      <header className="lh-header">
        <div className="lh-header-main lh-wrap">
          <a href="/" className="lh-logo" aria-label={site.name + "؛ صفحه اصلی"}>
            <VitrineLogo width={177} height={48} />
          </a>
          <SearchBox />
          <div className="lh-header-actions">
            <details
              ref={profileRef}
              className="lh-profile-menu"
              onToggle={keepMenuInViewport}
              data-authenticated={!!token}
            >
              <summary
                className="header-action"
                aria-label="حساب کاربری"
                aria-describedby="header-account-status"
                title={token ? "حساب کاربری" : "ورود / ثبت‌نام"}
              >
                <HeaderActionIcon kind="account" />
                {token && (
                  <span className="header-account-dot" aria-hidden="true" />
                )}
              </summary>
              <span
                id="header-account-status"
                className="header-action-description"
              >
                {token ? "وارد حساب شده‌اید" : "ورود یا ثبت‌نام در " + site.name}
              </span>
              <nav aria-label="منوی حساب">
                {token ? (
                  <>
                    <a href="/account">پروفایل</a>
                    <a href="/account/addresses">آدرس‌ها</a>
                    <a href="/account/orders">سفارش‌ها</a>
                    <a href="/account/support">پیام‌های پشتیبانی</a>
                    <a href="/wallet">کیف پول</a>
                    <a href="/account/wishlist">علاقه‌مندی‌ها</a>
                    <a href="/account/recently-viewed">بازدیدهای اخیر</a>
                    <button type="button" onClick={() => {
                      if (profileRef.current) profileRef.current.open = false;
                      logout();
                      profileRef.current?.querySelector("summary")?.focus();
                    }}>خروج</button>
                  </>
                ) : (
                  <a href="/login">ورود / ثبت‌نام</a>
                )}
              </nav>
            </details>
            <a
              href="/cart"
              className="lh-cart-link header-action"
              aria-label="سبد خرید"
              aria-describedby="header-cart-status"
              aria-current={location.pathname === "/cart" ? "page" : undefined}
              title={cartStatus}
            >
              <HeaderActionIcon kind="cart" />
              {count > 0 && (
                <b className="lh-cart-count" aria-hidden="true">
                  {count > 99 ? "۹۹+" : count.toLocaleString("fa-IR")}
                </b>
              )}
            </a>
            {token && (
              <a
                href="/account/wishlist"
                className="header-action header-wishlist"
                aria-label="علاقه‌مندی‌ها"
                title="علاقه‌مندی‌های من"
                aria-current={
                  location.pathname === "/account/wishlist" ? "page" : undefined
                }
              >
                <HeartIcon />
                {token && wishlist.total !== null && wishlist.total > 0 && (
                  <b className="lh-cart-count" aria-hidden="true">
                    {wishlist.total > 99
                      ? "۹۹+"
                      : wishlist.total.toLocaleString("fa-IR")}
                  </b>
                )}
              </a>
            )}
            <span id="header-cart-status" className="header-action-description">
              {cartStatus}
            </span>
          </div>
        </div>
        <nav className="lh-nav lh-wrap" aria-label="دسته‌های اصلی">
          <CategoryMenu />
        </nav>
      </header>
    </>
  );
}
export function SiteFooter({ categories }: { categories: HeaderCategory[] }) {
  const site = useVitrine();
  const {data:business,loading,error,refresh}=usePublicBusiness();
  const pages=businessPages.filter(([,key])=>business?.[key]?.trim());
  const footerLinks = business?.social_links?.filter((link) => link.kind !== "bale") ?? [];
  return (
    <footer className="lh-footer">
      <div className="lh-wrap lh-footer-main">
        <div>
          <a href="/" className="lh-logo">
            <VitrineLogo width={160} height={44} />
          </a>
          <p>انتخابی ساده، برای همراه‌های هر روز.</p>
        </div>
        <div>
          {categories.length>0&&<h2>دسته‌های {site.name}</h2>}
          {categories.map((r) => (
            <a href={r.url} key={r.key}>
              {r.title}
            </a>
          ))}
        </div>
        <div>
          {loading&&!business?<div className="footer-skeleton" aria-label="در حال دریافت اطلاعات عمومی"><i/><i/><i/></div>:null}
          {error&&<div role="status"><p>{error}</p><button onClick={refresh}>تلاش مجدد اطلاعات عمومی</button></div>}
          {pages.length>0&&<h2>درباره {site.name}</h2>}
          {pages.map(([slug,,label])=><a href={'/info/'+slug} key={slug}>{vitrineBrand(label, site)}</a>)}
          {site.kind !== "main" && <SupportPhoneLink phone={business?.support_phone} />}
          {business?.support_email&&<a href={'mailto:'+encodeURIComponent(business.support_email)}>{business.support_email}</a>}
          {!!footerLinks.length&&<nav className="footer-social-links" aria-label={"شبکه‌های اجتماعی " + site.name}>{footerLinks.map(link=><a href={link.url} key={link.id} target="_blank" rel="noopener noreferrer" aria-label={link.title+'؛ باز شدن در پنجره جدید'} title={link.title}><SocialIcon kind={link.kind}/></a>)}</nav>}
        </div>
        {site.kind === "main" && (
          <div className="lh-footer-trust">
            <div className="lh-footer-trust-badges">
              <EnamadSeal />
              <ZibalSeal />
              <a className="lh-footer-emalls" href="https://emalls.ir/Shop/105723" target="_blank" rel="noopener noreferrer">
                <img src="/images/emalls-wordmark.svg" width={80} height={23} loading="lazy" decoding="async" alt="" />
                <span>چریوا در ایمالز</span>
              </a>
            </div>
            <SupportPhoneLink phone={business?.support_phone} />
          </div>
        )}
      </div>
      <div className="lh-wrap lh-copyright">
        <span>تمام حقوق این وب‌سایت برای {site.name} محفوظ است.</span>
        <span dir="ltr">{site.canonical_host || "cherriva.ir"}</span>
      </div>
    </footer>
  );
}
