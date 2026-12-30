import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { itemPalette, paletteStyle, type HomePalette, type HomePresentation } from "./home-appearance";
import { HomeCategoryTiles } from "./home-category-tiles";
import { homeCategoryIcon } from "./home-category-icons";
import { HomeCarouselButtons, useHomeCarousel, useHomeDrag } from "./home-carousel";
import "./home-managed-sections.css";

const api = import.meta.env.VITE_API_BASE_URL ?? "";

export type ManagedBannerKind = "banner-single" | "banner-pair" | "banner-four-row" | "banner-four-grid";
export type ManagedBannerItem = { desktop_url: string; mobile_url: string; link: string; alt?: string; appearance?: HomePalette };
export type ManagedCircleItem = { title: string; image_url?: string; link: string; icon?: string; appearance?: HomePalette };

const showcaseBrands = new Set(["apple", "samsung", "anker", "xiaomi"]);
// The original mobile artwork includes its caption and frame beneath the product photo.
const originalEarbudArtwork = "/content/banner-media/chr-m-" + btoa("earbud-brand");

export function ManagedBanners({ id, title, description, kind, banners, appearance, item_appearance, hide_heading }: {
  id: string;
  title: string;
  description: string;
  kind: ManagedBannerKind;
  banners: ManagedBannerItem[];
} & HomePresentation) {
  if (!banners?.length) return null;
  const heading = !hide_heading && title;
  const isBrandShowcase = kind === "banner-four-row" && (id === "earbuds-brand-banners" || title === "هندزفری بر اساس برند");
  return <section className="lh-managed-section" data-home-section={id} data-hidden-heading={hide_heading} data-home-tone={appearance?.tone}
    data-decorated={Boolean(appearance?.background || appearance?.background_end || appearance?.accent)} style={paletteStyle(appearance)} aria-labelledby={heading ? `section-${id}` : undefined} aria-label={heading ? undefined : title || "بنرهای صفحهٔ اصلی"}>
    {heading && <h2 id={`section-${id}`}>{title}</h2>}
    {!hide_heading && description && <p className="lh-section-description">{description}</p>}
    <div className={`lh-managed-banners lh-${kind}${isBrandShowcase ? " lh-brand-showcase" : ""}`}>
      {banners.map((banner, index) => isBrandShowcase
        ? <BrandShowcaseTile key={index} banner={banner} index={index} />
        : <a key={index} href={banner.link} style={paletteStyle(itemPalette(item_appearance, banner.appearance), "item")}>
        <picture>
          <source media="(max-width: 767px)" srcSet={api + banner.mobile_url} />
          <img src={api + banner.desktop_url} alt={banner.alt || (banners.length === 1 && title ? title : `بنر ${index + 1}`)}
            loading="lazy" decoding="async" />
        </picture>
      </a>)}
    </div>
  </section>;
}

export function ManagedBrandLogos({ id, title, description, circles, appearance, item_appearance, hide_heading }: {
  id: string;
  title: string;
  description: string;
  circles: ManagedCircleItem[];
} & HomePresentation) {
  const logos = circles.filter(item => item.image_url);
  const trackId = useId();
  const carousel = useHomeCarousel<HTMLUListElement>(logos.length);
  if (!logos.length) return null;
  const heading = !hide_heading && title;
  const label = title || "برندهای منتخب";
  const scrollable = carousel.previous || carousel.next;
  return <section className="lh-managed-section lh-brand-logo-section" data-home-section={id}
    style={paletteStyle(appearance)} aria-labelledby={heading ? `section-${id}` : undefined} aria-label={heading ? undefined : label}>
    {(heading || scrollable) && <div className="lh-category-rail-heading">
      {heading && <h2 id={`section-${id}`}>{title}</h2>}
      {scrollable && <HomeCarouselButtons id={trackId} label={label} previous={carousel.previous} next={carousel.next} move={carousel.move} />}
    </div>}
    {!hide_heading && description && <p className="lh-section-description">{description}</p>}
    <ul className="lh-carousel-track lh-brand-logo-track" data-two-rows={logos.length > 4 || undefined} id={trackId}
      aria-label={label} tabIndex={scrollable ? 0 : undefined} ref={carousel.ref} {...carousel.props}>
      {logos.map((item, index) => <li key={index}>
        <a href={item.link} style={paletteStyle(itemPalette(item_appearance, item.appearance), "item")}>
          <img src={api + item.image_url} alt={item.title} width={280} height={104} loading="lazy" decoding="async" />
        </a>
      </li>)}
    </ul>
  </section>;
}

function BrandShowcaseTile({ banner, index }: { banner: ManagedBannerItem; index: number }) {
  const brand = banner.link.match(/\/brand\/([a-z0-9-]+)\/?(?:[?#]|$)/)?.[1];
  const label = banner.alt || `هندزفری برند ${index + 1}`;
  const isOriginal = banner.mobile_url?.startsWith(originalEarbudArtwork);
  return <a className="lh-brand-showcase-link" href={banner.link} aria-label={label}>
    <span className="lh-brand-showcase-photo" data-original={isOriginal || undefined}>
      {isOriginal
        ? <img src={api + banner.mobile_url} alt="" width={320} height={372} loading="lazy" decoding="async" />
        : <picture>
          {banner.mobile_url && <source media="(max-width: 767px)" srcSet={api + banner.mobile_url} />}
          <img src={api + banner.desktop_url} alt="" loading="lazy" decoding="async" />
        </picture>}
    </span>
    <span className="lh-brand-showcase-label">
      {brand && showcaseBrands.has(brand)
        ? <img className="lh-brand-showcase-logo" data-brand={brand} src={`/images/brand-showcase/${brand}.svg`} alt="" loading="lazy" decoding="async" />
        : <strong>{label.replace(/^هندزفری\s+/, "")}</strong>}
      <span className="lh-brand-showcase-arrow" aria-hidden="true">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round">
          <path d="M19 12H5m6-6-6 6 6 6" />
        </svg>
      </span>
    </span>
  </a>;
}

const slideNumber = new Intl.NumberFormat("fa-IR");

export function ManagedSlideshow({ id, title, description, banners, interval_seconds, eager = false, appearance, item_appearance, hide_heading }: {
  id: string;
  title: string;
  description: string;
  banners: ManagedBannerItem[];
  interval_seconds: number;
  eager?: boolean;
} & HomePresentation) {
  const [selection, setSelection] = useState<{ index: number; previous?: number; backwards?: boolean }>({ index: 0 });
  const [ready, setReady] = useState<typeof selection>();
  const dots = useRef<HTMLDivElement>(null);
  const trackId = useId();
  const count = banners.length;
  const current = count ? selection.index % count : 0;
  const slide = banners[current];
  const previous = selection.previous === undefined ? undefined : banners[selection.previous];
  const { handlers: gesture } = useHomeDrag<HTMLDivElement>("slides", count > 1, move);

  function move(step: -1 | 1) {
    if (count < 2) return;
    setSelection(({ index }) => ({ index: (index + step + count) % count, previous: index % count, backwards: step < 0 }));
  }

  useEffect(() => {
    if (count < 2) return;
    const seconds = Number.isFinite(interval_seconds) ? Math.min(30, Math.max(3, interval_seconds)) : 6;
    const timer = window.setTimeout(() => {
      setSelection(({ index }) => ({ index: (index + 1) % count, previous: index % count }));
    }, seconds * 1000);
    return () => window.clearTimeout(timer);
  }, [selection, count, interval_seconds]);

  useEffect(() => {
    const row = dots.current;
    const active = row?.querySelector('[aria-current="true"]');
    if (!row || !active) return;
    const frame = row.getBoundingClientRect();
    const dot = active.getBoundingClientRect();
    if (dot.left < frame.left || dot.right > frame.right) {
      row.scrollBy({ left: (dot.left + dot.right - frame.left - frame.right) / 2 });
    }
  }, [current]);

  if (!slide) return null;
  const heading = !hide_heading && title;
  return <section className={`lh-managed-section lh-slideshow${eager ? " lh-slideshow-hero" : ""}`}
    data-home-section={id} data-hidden-heading={hide_heading} data-home-tone={appearance?.tone}
    data-decorated={Boolean(appearance?.background || appearance?.background_end || appearance?.accent)} style={paletteStyle(appearance)} aria-labelledby={heading ? `section-${id}` : undefined} aria-label={heading ? undefined : title || "اسلایدشو"}
    aria-roledescription="اسلایدشو">
    {heading && <h2 id={`section-${id}`}>{title}</h2>}
    {!hide_heading && description && <p className="lh-section-description">{description}</p>}
    <div className="lh-slideshow-frame">
      {count > 1 && <div className="lh-slideshow-controls" role="group" aria-label="کنترل اسلایدها">
        <HomeCarouselButtons id={trackId} label={title || "اسلایدها"} move={move} />
        <div className="lh-slideshow-dots" ref={dots}>
          {banners.map((banner, position) => <button key={position} type="button"
            className="lh-slideshow-dot" aria-label={banner.alt || `اسلاید ${slideNumber.format(position + 1)}`}
            aria-current={position === current ? "true" : undefined} onClick={() => { if (position !== current) setSelection({ index: position, previous: current, backwards: position < current }); }} />)}
        </div>
      </div>}
      <div id={trackId} className={`lh-slideshow-viewport${count > 1 ? " lh-slide-gesture" : ""}`}
        data-backwards={selection.backwards || undefined} data-motion={previous && ready === selection ? "slide" : undefined} {...gesture}>
        {previous && <picture key={selection.previous} className="lh-slideshow-previous" aria-hidden="true"
          style={paletteStyle(itemPalette(item_appearance, previous.appearance), "item")}>
          <source media="(max-width: 767px)" srcSet={api + previous.mobile_url} />
          <img src={api + previous.desktop_url} alt="" decoding="async" />
        </picture>}
        <a className="lh-slideshow-link" href={slide.link} style={paletteStyle(itemPalette(item_appearance, slide.appearance), "item")}>
          <picture key={current + `${slide.desktop_url}|${slide.mobile_url}`}>
            <source media="(max-width: 767px)" srcSet={api + slide.mobile_url} />
            <img src={api + slide.desktop_url} alt={slide.alt || `${title ? title + "، " : ""}اسلاید ${slideNumber.format(current + 1)}`}
              loading={eager && current === 0 ? "eager" : "lazy"} fetchPriority={eager && current === 0 && !previous ? "high" : "auto"} decoding="async"
              onLoad={previous ? () => setReady(selection) : undefined}
              onError={previous ? () => setSelection(value => value === selection ? { index: current } : value) : undefined} />
          </picture>
        </a>
      </div>
    </div>
  </section>;
}

export function ManagedCircles({ id, title, description, circles, appearance, item_appearance, hide_heading, rectangular, renderIcon, anchorId }: {
  id: string;
  title: string;
  description: string;
  circles: ManagedCircleItem[];
  rectangular?: boolean;
  anchorId?: string;
  renderIcon: (name: string) => ReactNode;
} & HomePresentation) {
  const trackId = useId();
  const carousel = useHomeCarousel<HTMLUListElement>(rectangular ? 0 : (circles?.length ?? 0));
  const scrollable = carousel.previous || carousel.next;
  if (!circles?.length) return null;
  const heading = !hide_heading && title;
  const sectionName = title || "دسته‌بندی‌ها";
  return <section className={`lh-managed-section${rectangular ? " lh-category-block lh-category-tiles" : ""}`}
    id={anchorId} data-home-section={id} data-hidden-heading={hide_heading} data-home-tone={appearance?.tone}
    data-decorated={Boolean(appearance?.background || appearance?.background_end || appearance?.accent)}
    style={paletteStyle(appearance)} aria-labelledby={heading ? `section-${id}` : undefined} aria-label={heading ? undefined : sectionName}>
    {rectangular ? heading && <h2 id={`section-${id}`}>{title}</h2>
      : (heading || scrollable) && <div className="lh-category-rail-heading">
        {heading && <h2 id={`section-${id}`}>{title}</h2>}
        {scrollable && <HomeCarouselButtons id={trackId} label={sectionName} previous={carousel.previous} next={carousel.next} move={carousel.move} />}
      </div>}
    {!hide_heading && description && <p className="lh-section-description">{description}</p>}
    {rectangular ? <HomeCategoryTiles title={sectionName} items={circles} itemAppearance={item_appearance} renderIcon={renderIcon} />
    : <ul id={trackId} ref={carousel.ref} className="lh-managed-circles lh-carousel-track" tabIndex={scrollable ? 0 : undefined} aria-label={sectionName} {...carousel.props}>
      {circles.map((item, index) => <li key={index}>
        <a href={item.link} style={paletteStyle(itemPalette(item_appearance, item.appearance), "item")}>
          <span className="lh-managed-item-icon">{item.image_url
            ? <img src={api + item.image_url} alt="" width="90" height="90" loading="lazy" decoding="async" />
            : renderIcon(homeCategoryIcon(item.link, item.icon))}</span>
          <span>{item.title}</span>
        </a>
      </li>)}
    </ul>}
  </section>;
}
