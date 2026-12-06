import { CardSkeleton } from "./catalog-loading";
import { BusyRegion } from "./busy-region";
import { ToggleSwitch } from "./toggle-switch";
import { PriceRangeFilter, type PriceRange } from "./price-range-filter";
import { AttributeFilter } from "./attribute-filter";
import { setPageCanonical } from "./page-canonical";
import { ChoiceGroup } from "./choice-group";
import { useEffect, useRef, useState } from "react";
import {
  Icon,
  ProductCard,
  SiteHeader,
  SiteFooter,
  type Card,
} from "./home-page";
import { navigate } from "./navigation";
import { catalogActivityHeaders } from "./commerce";
const api = import.meta.env.VITE_API_BASE_URL ?? "";
type Nav = { id: string; name: string; url: string; parent_id?: string };
type Filter = {
  id: string;
  name: string;
  kind: string;
  unit?: string;
  options: string[];
};
type Listing = {
  price_range?: PriceRange;
  category: (Nav & { description: string }) | null;
  breadcrumbs: Nav[];
  children: Nav[];
  navigation: Nav[];
  products: Card[];
  filters: Filter[];
  seo: { meta_title: string; meta_description: string; meta_keywords: string };
  title: string;
  query: string;
  total: number;
  page: number;
  page_size: number;
  total_pages: number;
  sort: string;
  sort_options: string[];
};
const sortLabels: Record<string, string> = {
  default: "پیش‌فرض",
  newest: "جدیدترین",
  "best-selling": "پرفروش‌ترین",
  "price-asc": "ارزان‌ترین",
  "price-desc": "گران‌ترین",
};
function useDesktop() {
  const [wide, setWide] = useState(
    () => matchMedia("(min-width:900px)").matches,
  );
  useEffect(() => {
    const q = matchMedia("(min-width:900px)");
    const sync = () => setWide(q.matches);
    q.addEventListener("change", sync);
    return () => q.removeEventListener("change", sync);
  }, []);
  return wide;
}
function FiltersPanel({
  data,
  params,
  change,
}: {
  data: Listing;
  params: URLSearchParams;
  change: (edit: (p: URLSearchParams) => void) => void;
}) {
  return (
    <>
      <div className="plp-filter-heading">
        <h2>فیلترها</h2>
        <button
          onClick={() =>
            change((p) => {
              for (const k of [...p.keys()])
                if (
                  k.startsWith("attr.") ||
                  ["min_price", "max_price", "in_stock"].includes(k)
                )
                  p.delete(k);
            })
          }
        >
          پاک کردن
        </button>
      </div>
      <label className="plp-stock">
        <span>فقط کالاهای موجود</span>
        <ToggleSwitch
          checked={params.get("in_stock") === "1"}
          onChange={(checked) =>
            change((p) =>
              checked ? p.set("in_stock", "1") : p.delete("in_stock"),
            )
          }
        />
      </label>
      <PriceRangeFilter
        range={data.price_range}
        params={params}
        change={change}
      />
      {data.filters.map((f) => (
        <AttributeFilter
          key={(data.category?.id ?? data.query) + ":" + f.id}
          filter={f}
          selected={params.getAll("attr." + f.id)}
          change={(values) =>
            change((p) => {
              const key = "attr." + f.id;
              p.delete(key);
              values.forEach((v) => p.append(key, v));
            })
          }
        />
      ))}
    </>
  );
}
export function ListingPage({ url }: { url: string }) {
  const current = new URL(url, location.origin),
    params = new URLSearchParams(current.search),
    categoryPath = current.pathname.startsWith("/category/");
  let categoryId = "";
  try {
    if (categoryPath)
      categoryId = decodeURIComponent(
        current.pathname.slice("/category/".length),
      );
  } catch {
    categoryId = current.pathname.slice("/category/".length);
  }
  if (categoryPath && !categoryId) categoryId = "__missing__";
  const apiParams = new URLSearchParams(current.search);
  if (categoryPath) apiParams.set("category", categoryId);
  if (current.pathname === "/offers") apiParams.set("special", "1");
  const query = apiParams.toString();
  const [data, setData] = useState<Listing>();
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(0);
  const [attempt, setAttempt] = useState(0);
  const [filtersOpen, setFiltersOpen] = useState(false);
  const desktop = useDesktop();
  const filterTrigger = useRef<HTMLButtonElement>(null);
  const filterViewport = useRef<{
    url: string;
    anchor: HTMLElement | null;
    top: number;
  }>();
  useEffect(() => {
    if (!filtersOpen || desktop) return;
    const previous =
      filterTrigger.current ?? (document.activeElement as HTMLElement | null);
    const overflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const trap = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setFiltersOpen(false);
        return;
      }
      if (e.key !== "Tab") return;
      const dialog = document.querySelector<HTMLElement>(".plp-filter-sheet");
      const items = dialog?.querySelectorAll<HTMLElement>(
        "button:not([disabled]),input:not([disabled]),select:not([disabled]),a[href]",
      );
      if (!items?.length) return;
      const first = items[0],
        last = items[items.length - 1];
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    };
    document.addEventListener("keydown", trap);
    return () => {
      document.body.style.overflow = overflow;
      document.removeEventListener("keydown", trap);
      if (previous?.isConnected) previous.focus({ preventScroll: true });
    };
  }, [filtersOpen, desktop]);
  useEffect(() => {
    const c = new AbortController();
    let active = true;
    setLoading(true);
    setError(0);
    const restore = history.state?.cherrivaScroll ?? 0;
    void fetch(api + "/storefront/catalog?" + query, { signal: c.signal,headers:catalogActivityHeaders(),cache:"no-store" })
      .then(async (r) => {
        if (!r.ok) {
          if (active && !c.signal.aborted) setError(r.status);
          throw Error();
        }
        const body = (await r.json()) as Listing;
        if (active && !c.signal.aborted) {
          setData(body);
          requestAnimationFrame(() => {
            if (!active || c.signal.aborted) return;
            const saved = filterViewport.current;
            if (saved?.url === current.pathname + current.search) {
              filterViewport.current = undefined;
              if (saved.anchor?.isConnected) {
                const adjustment =
                  saved.anchor.getBoundingClientRect().top - saved.top;
                const sheet =
                  saved.anchor.closest<HTMLElement>(".plp-filter-sheet");
                if (sheet) sheet.scrollTop += adjustment;
                else
                  scrollTo({ top: scrollY + adjustment, behavior: "instant" });
                return;
              }
            }
            scrollTo({ top: restore, behavior: "instant" });
          });
        }
      })
      .catch(() => {
        if (active && !c.signal.aborted) setError((e) => e || 503);
      })
      .finally(() => {
        if (active && !c.signal.aborted) setLoading(false);
      });
    return () => {
      active = false;
      c.abort();
    };
  }, [query, attempt]);
  useEffect(() => {
    if (error) {
      setPageCanonical("");
      document.title = "صفحه در دسترس نیست | Cherriva";
      return;
    }
    if (!data) return;
    document.title = data.seo.meta_title;
    setPageCanonical(data.category?.url ?? "");
    for (const [name, content] of [
      ["description", data.seo.meta_description],
      ["keywords", data.seo.meta_keywords],
    ]) {
      let el = document.head.querySelector<HTMLMetaElement>(
        'meta[name="' + name + '"]',
      );
      if (!el) {
        el = document.createElement("meta");
        el.name = name;
        document.head.append(el);
      }
      el.content = content;
    }
    return () => setPageCanonical("");
  }, [data, error]);
  const change = (edit: (p: URLSearchParams) => void) => {
    const next = new URLSearchParams(current.search);
    edit(next);
    next.delete("page");
    const url = current.pathname + (next.size ? "?" + next.toString() : "");
    const focused = document.activeElement as HTMLElement | null;
    const anchor =
      focused?.closest<HTMLElement>(".plp-attribute-options label") ??
      focused?.closest<HTMLElement>("[data-filter-id]") ??
      null;
    filterViewport.current = {
      url,
      anchor,
      top: anchor?.getBoundingClientRect().top ?? 0,
    };
    navigate(url, { preserveScroll: true });
  };
  const categories = (data?.navigation ?? [])
    .filter((c) => !c.parent_id)
    .slice(0, 7)
    .map((c) => ({ key: c.id, title: c.name, url: c.url }));
  const filters = data ? (
    <FiltersPanel data={data} params={params} change={change} />
  ) : null;
  const heading =
    current.pathname === "/offers"
      ? "تخفیف‌های ویژه"
      : (data?.title ?? "فهرست کالاها");
  const activeAttributes = (data?.filters ?? []).flatMap(filter =>
    [...new Set(params.getAll("attr." + filter.id))].map(value => ({ filter, value })),
  );
  const onlyStock = params.get("in_stock") === "1";
  return (
    <div className="launch-home cherriva-listing" dir="rtl">
      <a className="lh-skip" href="#main">
        رفتن به محتوا
      </a>
      <SiteHeader />
      <main className="lh-wrap plp-main" id="main">
        <nav className="plp-breadcrumb" aria-label="مسیر صفحه">
          <ol>
            <li>
              <a href="/">خانه</a>
            </li>
            {!error &&
              data?.breadcrumbs.map((c, i) => (
                <li key={c.id}>
                  {categoryPath && i === data.breadcrumbs.length - 1 ? (
                    <span aria-current="page">{c.name}</span>
                  ) : (
                    <a href={c.url}>{c.name}</a>
                  )}
                </li>
              ))}
            {!categoryPath && (
              <li>
                <span aria-current="page">
                  {current.pathname === "/offers"
                    ? "تخفیف‌های ویژه"
                    : "نتایج جست‌وجو"}
                </span>
              </li>
            )}
          </ol>
        </nav>
        {error ? (
          <section className="lh-error" role="alert">
            <h1>
              {error === 404
                ? "این دسته در دسترس نیست."
                : error === 400
                  ? "فیلترهای درخواست‌شده معتبر نیستند."
                  : "دریافت کالاها انجام نشد."}
            </h1>
            <p>
              {error === 400
                ? "فیلترها را پاک کنید و دوباره انتخاب کنید."
                : "ارتباط را بررسی کنید یا به دسته‌های دیگر بروید."}
            </p>
            {error === 400 ? (
              <a className="lh-primary" href={current.pathname}>
                پاک کردن فیلترها
              </a>
            ) : (
              <button
                className="lh-primary"
                onClick={() => setAttempt((n) => n + 1)}
              >
                تلاش دوباره
              </button>
            )}
            <a href="/">صفحه اصلی</a>
          </section>
        ) : (
          <>
            <div className="plp-title">
              <div>
                <p className="plp-brand-line">دنیای چریوا</p>
                <h1>{heading}</h1>
              </div>
              <span>
                {data
                  ? new Intl.NumberFormat("fa-IR").format(data.total) + " کالا"
                  : "در حال دریافت…"}
              </span>
            </div>
            {!!data?.children.length && (
              <nav className="plp-children" aria-label="زیرشاخه‌های دسته">
                {data.children.map((c) => (
                  <a href={c.url} key={c.id}>
                    {c.name}
                    <Icon name="arrow" />
                  </a>
                ))}
              </nav>
            )}
            <BusyRegion busy={loading} label="دریافت کالاها">
              <div className="plp-layout">
                {desktop && (
                  <aside className="plp-filters" aria-label="فیلتر کالاها">
                    {data ? (
                      filters
                    ) : (
                      <div className="plp-filter-skeleton" aria-hidden="true">
                        {Array.from({ length: 6 }, (_, i) => (
                          <i className="sf-skeleton" key={i} />
                        ))}
                      </div>
                    )}
                  </aside>
                )}
                <section className="plp-results" aria-label="فهرست محصولات">
                  <div className="plp-toolbar">
                    <div className="plp-quick-filters" aria-label="فیلترهای سریع">
                      {!desktop && (
                        <button className="plp-filter-toggle" ref={filterTrigger}
                          onClick={() => setFiltersOpen(true)} disabled={!data} aria-expanded={filtersOpen}>
                          فیلترها
                        </button>
                      )}
                      <button type="button" className="plp-quick-chip" disabled={!data} aria-pressed={onlyStock}
                        onClick={() => change(p => onlyStock ? p.delete("in_stock") : p.set("in_stock", "1"))}>
                        فقط موجود
                      </button>
                      {activeAttributes.map(({ filter, value }) =>
                        <button type="button" key={filter.id + ":" + value} className="plp-quick-chip is-selected"
                          aria-label={`حذف فیلتر ${filter.name}، ${value}`}
                          onClick={() => change(p => {
                            const key = "attr." + filter.id;
                            const retained = p.getAll(key).filter(item => item !== value);
                            p.delete(key);
                            retained.forEach(item => p.append(key, item));
                          })}>
                          <bdi>{value}</bdi> <span aria-hidden="true">×</span>
                        </button>,
                      )}
                    </div>
                    <ChoiceGroup
                      label="مرتب‌سازی کالاها"
                      appearance="chips"
                      value={params.get("sort") ?? "default"}
                      options={(
                        data?.sort_options ?? Object.keys(sortLabels)
                      ).map((v) => ({ value: v, label: sortLabels[v] }))}
                      onChange={(v) => change((p) => p.set("sort", v))}
                    />
                  </div>
                  {!data && loading ? (
                    <div className="plp-grid" aria-hidden="true">
                      {Array.from({ length: 8 }, (_, i) => (
                        <CardSkeleton key={i} />
                      ))}
                    </div>
                  ) : data?.products.length ? (
                    <div className="plp-grid" aria-busy={loading}>
                      {data.products.map((card) => (
                        <ProductCard card={card} key={card.id} />
                      ))}
                    </div>
                  ) : !loading ? (
                    <div className="plp-empty">
                      <Icon name="search" />
                      <h2>کالایی با این شرایط پیدا نشد.</h2>
                      <p>
                        {data?.children.length
                          ? "می‌توانید زیرشاخه‌های بالا را بررسی کنید."
                          : "فیلترها یا عبارت جست‌وجو را تغییر دهید."}
                      </p>
                      <button onClick={() => navigate(current.pathname)}>
                        پاک کردن جست‌وجو و فیلترها
                      </button>
                    </div>
                  ) : null}
                  {data && data.total_pages > 1 && (
                    <nav className="plp-pagination" aria-label="صفحه‌بندی">
                      <button
                        disabled={data.page <= 1}
                        onClick={() => {
                          const p = new URLSearchParams(current.search);
                          p.set("page", String(data.page - 1));
                          navigate(current.pathname + "?" + p);
                        }}
                      >
                        قبلی
                      </button>
                      <span>
                        صفحه {new Intl.NumberFormat("fa-IR").format(data.page)}{" "}
                        از{" "}
                        {new Intl.NumberFormat("fa-IR").format(
                          data.total_pages,
                        )}
                      </span>
                      <button
                        disabled={data.page >= data.total_pages}
                        onClick={() => {
                          const p = new URLSearchParams(current.search);
                          p.set("page", String(data.page + 1));
                          navigate(current.pathname + "?" + p);
                        }}
                      >
                        بعدی
                      </button>
                    </nav>
                  )}
                </section>
              </div>
            </BusyRegion>
            {data?.category?.description && (
              <section className="plp-description">
                <h2>درباره {data.category.name}</h2>
                <p>{data.category.description}</p>
              </section>
            )}
          </>
        )}
        {!desktop && filtersOpen && (
          <div
            className="plp-filter-overlay"
            onClick={() => setFiltersOpen(false)}
          >
            <section
              role="dialog"
              aria-modal="true"
              aria-label="فیلتر کالاها"
              className="plp-filter-sheet"
              onClick={(e) => e.stopPropagation()}
              onKeyDown={(e) => {
                if (e.key === "Escape") setFiltersOpen(false);
              }}
            >
              <button
                className="plp-filter-close"
                autoFocus
                onClick={() => setFiltersOpen(false)}
              >
                بستن فیلترها
              </button>
              <BusyRegion busy={loading} label="دریافت فیلترها">
                {filters}
              </BusyRegion>
              <button
                className="lh-primary"
                onClick={() => setFiltersOpen(false)}
              >
                مشاهده نتایج
              </button>
            </section>
          </div>
        )}
      </main>
      <SiteFooter categories={categories} />
    </div>
  );
}
