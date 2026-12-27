import { useVitrine, vitrineBrand } from "./storefront-vitrine";
import { isLocalGrowthPreviewEnabled } from "./local-growth-preview";
import { LocalGoldStudy } from "./campaign-visuals";
import { CardSkeleton } from "./catalog-loading";
import { trackItemList } from "./analytics";
import { BusyRegion } from "./busy-region";
import { ToggleSwitch } from "./toggle-switch";
import { PriceRangeFilter, type PriceRange } from "./price-range-filter";
import { AttributeFilter } from "./attribute-filter";
import { setPageCanonical } from "./page-canonical";
import { setStorefrontStructuredData, type StructuredData } from "./structured-data";
import { ChoiceGroup } from "./choice-group";
import { ListingFacet } from "./listing-facet";
import { clearListingFilters, listingHref, readListingLocation, removeListingAttributes, setListingValues } from "./listing-location";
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
type Nav = { id: string; name: string; url: string; slug: string; parent_id?: string; icon_url?: string };
type FacetOption = {slug: string; name:string};
type Filter = {
  id: string;
  name: string;
  kind: string;
  unit?: string;
  options: string[];
  param: string;
  value_tokens?: Record<string, string>;
};
type Listing = {
  structured_data?: StructuredData;
  brand_options: FacetOption[];
  seller_options: FacetOption[];
  selected_brands: FacetOption[];
  selected_sellers: FacetOption[];
  selected_attributes: Record<string,string[]>;
  compatible_filters?: Record<string,Record<string,string>>;
  canonical_url?:string;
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
  campaign_status?: "active" | "scheduled" | "ended";
};

function readInitialListing(url: string): Listing | undefined {
  const element = document.getElementById("initial-listing");
  if (!element?.textContent || element.dataset.url !== url) return;
  try {
    return JSON.parse(element.textContent) as Listing;
  } catch {
    return undefined;
  }
}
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
function attributeValues(f:Filter, params:URLSearchParams) {
  const valuesByToken = new Map(Object.entries(f.value_tokens ?? {}).map(([value,token])=>[token,value]));
  return [...new Set([...params.getAll("attr."+f.id),...params.getAll(f.param).map(token=>valuesByToken.get(token)??token)])];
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
  const levels=new Map<string,number>();
  const categories=data.navigation.map(row=>{
    const depth=row.parent_id ? (levels.get(row.parent_id)??0)+1 : 0;
    levels.set(row.id,depth);
    return {slug:row.slug,name:row.name,depth};
  });
  return (
    <>
      <div className="plp-filter-heading">
        <h2>فیلترها</h2>
        <button
          onClick={() =>
            change(clearListingFilters)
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
      <ListingFacet name="دسته‌بندی" options={categories} selected={params.getAll("category")} single alwaysSearch
        change={values=>change(p=>setListingValues(p,"category",values))}/>
      <ListingFacet name="برند" options={data.brand_options??[]} selected={params.getAll("brand")} alwaysSearch
        change={values=>change(p=>setListingValues(p,"brand",values))}/>
      <ListingFacet name="فروشگاه" options={data.seller_options??[]} selected={params.getAll("seller")} alwaysSearch
        change={values=>change(p=>setListingValues(p,"seller",values))}/>
      {data.filters.map((f) => (
        <AttributeFilter
          key={(data.category?.id ?? data.query) + ":" + f.id}
          filter={f}
          selected={attributeValues(f,params)}
          change={(values) => change(p=>setListingValues(p,f.param,values.map(v=>f.value_tokens?.[v]??v)))}
        />
      ))}
    </>
  );
}
export function ListingPage({ url }: { url: string }) {
  const site = useVitrine();
  const current = new URL(url, location.origin);
  const {params:rawParams,status:pathError}=readListingLocation(current);
  const categoryPath=rawParams.has("category");
  const query=rawParams.toString();
  const requestURL = current.pathname + current.search;
  const [initial] = useState(() => pathError ? undefined : readInitialListing(requestURL));
  const initialURL = useRef(initial ? requestURL : undefined);
  const [data,setData]=useState<Listing | undefined>(initial);
  const [loadedQuery,setLoadedQuery]=useState<string | undefined>(initial ? query : undefined);
  const params=new URLSearchParams(rawParams);
  if(data && loadedQuery===query && !pathError) {
    if(data.category?.slug) params.set("category",data.category.slug);
    if(data.selected_brands) setListingValues(params,"brand",data.selected_brands.map(x=>x.slug));
    if(data.selected_sellers) setListingValues(params,"seller",data.selected_sellers.map(x=>x.slug));
    if(data.selected_attributes) {
      removeListingAttributes(params);
      for(const f of data.filters) setListingValues(params,f.param,(data.selected_attributes[f.param]??[]).map(v=>f.value_tokens?.[v]??v));
    }
  }
  const noInStockMatches = loadedQuery === query && data?.total === 0 && params.get("in_stock") === "1";
  const [loading, setLoading] = useState(!initial);
  const [error, setError] = useState(0);
  const [attempt, setAttempt] = useState(0);
  const viewedList = useRef("");
  useEffect(() => {
    if (loading || error || !data || loadedQuery !== query || viewedList.current === url) return;
    viewedList.current = url;
    trackItemList(data.products, Boolean(data.query));
  }, [data, error, loadedQuery, loading, query, url]);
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
    if (initialURL.current === requestURL && attempt === 0) {
      document.getElementById("initial-listing")?.remove();
      const restore = history.state?.cherrivaScroll ?? 0;
      if (restore) requestAnimationFrame(() => scrollTo({ top: restore, behavior: "instant" }));
      return;
    }
    initialURL.current = undefined;
    const c = new AbortController();
    let active = true;
    if (pathError) {
      setStorefrontStructuredData();
      setError(pathError);
      setLoading(false);
      return;
    }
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
          setStorefrontStructuredData(body.structured_data);
          setData(body);
          setLoadedQuery(query);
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
        if (active && !c.signal.aborted) {
          setStorefrontStructuredData();
          setError((e) => e || 503);
        }
      })
      .finally(() => {
        if (active && !c.signal.aborted) setLoading(false);
      });
    return () => {
      active = false;
      c.abort();
    };
  }, [query, pathError, attempt, url, requestURL]);
  useEffect(() => {
    if (error) {
      setPageCanonical("");
      document.title = vitrineBrand("صفحه در دسترس نیست | Cherriva", site);
      return;
    }
    if (!data) return;
    document.title = vitrineBrand(data.seo.meta_title, site);
    setPageCanonical(data.canonical_url ? data.canonical_url+(data.page>1?"?page="+data.page:"") : "");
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
  }, [data, error, site]);
  const change = (edit: (p: URLSearchParams) => void) => {
    const next = new URLSearchParams(params);
    edit(next);
    const oldCategory=params.get("category"), newCategory=next.get("category");
    if (oldCategory!==newCategory) {
      const compatibility=data?.compatible_filters?.[newCategory??""];
      const keep=(data?.filters??[]).flatMap(f=>{
        const target=compatibility?.[f.param];
        return target ? [{target,values:next.getAll(f.param)}] : [];
      });
      removeListingAttributes(next);
      for(const {target,values} of keep)setListingValues(next,target,values);
    }
    next.delete("page");
    const url = listingHref(next);
    if(url===current.pathname+current.search)return;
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
    attributeValues(filter,params).map(value => ({ filter, value })),
  );
  const fixedChips=[
    ...[["category",data?.navigation??[]],["brand",data?.brand_options??[]],["seller",data?.seller_options??[]]].flatMap(([key,options])=>{
      const field=key as string;
      return params.getAll(field).map(slug=>({field,slug,name:(options as FacetOption[]).find(option=>option.slug===slug)?.name??slug}));
    })
  ];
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
                    : heading}
                </span>
              </li>
            )}
          </ol>
        </nav>
        {error ? (
          <section className="lh-error" role="alert">
            <h1>
              {error === 404
                ? "این صفحهٔ دسته، برند یا فروشگاه در دسترس نیست."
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
              <div className="plp-title-heading">
                <p className="plp-brand-line">دنیای {site.name}</p>
                <h1>{heading}</h1>
              </div>
              <span className="plp-title-count" role="status">
                {data
                  ? new Intl.NumberFormat("fa-IR").format(data.total) + " کالا"
                  : "در حال دریافت…"}
              </span>
              {data?.breadcrumbs[0]?.icon_url && (
                <div className="plp-category-art" aria-hidden="true">
                  <img src={data.breadcrumbs[0].icon_url} alt="" />
                </div>
              )}
            </div>
            {data?.category?.slug === "gold" && site.kind === "main" && isLocalGrowthPreviewEnabled() && <LocalGoldStudy />}
            {!!data?.children.length && (
              <nav className="plp-children" aria-label="زیرشاخه‌های دسته">
                {data.children.map((c) => (
                  <a href={listingHref(new URLSearchParams([...params.entries()].filter(([key])=>!(data.filters??[]).some(f=>f.param===key||"attr."+f.id===key)&&key!=="category"&&key!=="page").concat([["category",c.slug]])))} key={c.id}>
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
                    <div className="plp-quick-filters" role="group" aria-label="فیلترهای سریع">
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
                      {fixedChips.map(({field,slug,name})=><button type="button" className="plp-quick-chip is-selected" key={field+":"+slug}
                        aria-label={`حذف فیلتر ${name}`} onClick={()=>change(p=>setListingValues(p,field,p.getAll(field).filter(item=>item!==slug)))}>
                        <bdi>{name}</bdi> <span aria-hidden="true">×</span>
                      </button>)}
                      {activeAttributes.map(({ filter, value }) =>
                        <button type="button" key={filter.id + ":" + value} className="plp-quick-chip is-selected"
                          aria-label={`حذف فیلتر ${filter.name}، ${value}`}
                          onClick={() => change(p => {
                            setListingValues(p,filter.param,attributeValues(filter,params).filter(item=>item!==value).map(item=>filter.value_tokens?.[item]??item));
                            p.delete("attr."+filter.id);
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
                      {Array.from({ length: 12 }, (_, i) => (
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
                      <h2>{data?.campaign_status === "ended" ? "این کمپین پایان یافته است."
                        : data?.campaign_status === "scheduled" ? "کمپین هنوز شروع نشده است."
                        : noInStockMatches ? "کالای قابل خریدی با این انتخاب پیدا نشد." : "کالایی با این شرایط پیدا نشد."}</h2>
                      <p>
                        {data?.campaign_status === "ended" || data?.campaign_status === "scheduled"
                          ? "کالاهای موجود فروشگاه را از مسیر زیر ببینید."
                          : noInStockMatches
                          ? "می‌توانید کالاهای موجود در دسته‌های دیگر را بررسی کنید."
                          : data?.children.length
                            ? "می‌توانید زیرشاخه‌های بالا را بررسی کنید."
                            : "فیلترها یا عبارت جست‌وجو را تغییر دهید."}
                      </p>
                      <div className="plp-empty-actions">
                        {(noInStockMatches || data?.campaign_status) && (
                          <a href={listingHref(new URLSearchParams({ in_stock: "1" }))}>دیدن همهٔ کالاهای موجود</a>
                        )}
                        {data?.campaign_status !== "ended" && data?.campaign_status !== "scheduled" && <button onClick={() => change(p=>{clearListingFilters(p);p.delete("q");})}>
                          پاک کردن جست‌وجو و فیلترها
                        </button>}
                      </div>
                    </div>
                  ) : null}
                  {data && data.total_pages > 1 && (
                    <nav className="plp-pagination" aria-label="صفحه‌بندی">
                      <button
                        disabled={data.page <= 1}
                        onClick={() => {
                          const p = new URLSearchParams(params);
                          p.set("page", String(data.page - 1));
                          navigate(listingHref(p));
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
                          const p = new URLSearchParams(params);
                          p.set("page", String(data.page + 1));
                          navigate(listingHref(p));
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
