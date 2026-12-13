import { useEffect, useRef, useState } from "react";
import { CommerceShell } from "./commerce-pages";
import { apiBase } from "./commerce";
import { CatalogImage } from "./catalog-image";
import { navigate } from "./navigation";

type Compared = { id: string; category: string };
type Spec = { attribute_id: string; name: string; value: string; unit?: string };
type Comparison = {
  category: {id: string; name: string};
  products: {id: string; name: string; url: string; image_url?: string; price: number|null;
    brand?: {name: string}; specifications: Spec[]}[];
  suggestions: {product_id: string; name: string; image_url?: string}[];
};

const key = "cherriva:compared-products";
const maxProducts = 4;
const formatPrice = (price: number | null) => price == null ? "ناموجود" : new Intl.NumberFormat("fa-IR").format(price / 10) + " تومان";

function storedComparison(): Compared[] {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(key) ?? "[]");
    if (!Array.isArray(saved)) return [];
    return saved.filter((v): v is Compared => v && typeof v.id === "string" && typeof v.category === "string").slice(0,maxProducts);
  } catch { return []; }
}
function remember(products: Compared[]) {
  try { localStorage.setItem(key,JSON.stringify(products)); } catch { /* The URL still carries the comparison. */ }
}
function comparisonPath(ids: string[]) {
  const params = new URLSearchParams();
  ids.forEach(id=>params.append("product",id));
  return "/compare" + (ids.length ? "?" + params : "");
}
async function requestComparison(ids: string[], query: string, signal: AbortSignal) {
  const qs = new URLSearchParams();
  ids.forEach(id=>qs.append("product",id));
  if (query) qs.set("q",query);
  const response = await fetch(apiBase + "/storefront/catalog/compare?" + qs,{signal});
  if (response.status === 409) throw new Error("فقط کالاهای دقیقاً همین دسته‌بندی را می‌توانید مقایسه کنید.");
  if (!response.ok) throw new Error("دریافت مقایسه ممکن نیست. محصول اول یا فهرست را دوباره بررسی کنید.");
  return await response.json() as Comparison;
}

export function CompareButton({product,category}:{product:string;category:string}) {
  const [notice,setNotice] = useState("");
  const timer = useRef<number>();
  useEffect(()=>()=>window.clearTimeout(timer.current),[]);
  function add() {
    window.clearTimeout(timer.current);
    const list = storedComparison();
    if (list.length && list[0].category !== category) {
      setNotice("فهرست مقایسه برای دستهٔ دیگری است.");
      return;
    }
    const included = list.some(item=>item.id===product);
    if (!included && list.length === maxProducts) {
      setNotice("حداکثر ۴ محصول را می‌توان مقایسه کرد.");
      return;
    }
    const next = included ? list : [...list,{id:product,category}];
    remember(next);
    setNotice(included ? "این محصول در فهرست مقایسه است." : "به مقایسه اضافه شد.");
    timer.current = window.setTimeout(()=>navigate(comparisonPath(next.map(item=>item.id))),520);
  }
  return <div className="pdp-product-action">
    <button className="pdp-gallery-button" type="button" aria-label="مقایسه محصول" title="مقایسه محصول" onClick={add}>
      <svg viewBox="0 0 24 24" width="23" height="23" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d="M4 20h16M8 16V9M12 16V4M16 16v-4" />
        <path d="m6 11 2-2 2 2m0-5 2-2 2 2m0 8 2-2 2 2" />
      </svg>
    </button>
    {notice&&<p className="pdp-action-message" role="status">{notice} <a href={comparisonPath(storedComparison().map(item=>item.id))}>مشاهدهٔ مقایسه</a></p>}
  </div>;
}

export function ComparisonPage({search}: {search:string}) {
  const ids = new URLSearchParams(search).getAll("product");
  const selected = ids.length ? ids.join("\u0000") : "";
  const [data,setData] = useState<{key:string;result:Comparison}>();
  const [query,setQuery] = useState("");
  const [error,setError] = useState("");
  const [searchError,setSearchError] = useState("");
  const [suggestions,setSuggestions] = useState<{key:string;items:Comparison["suggestions"]}>();
  const [different,setDifferent] = useState(false);
  useEffect(()=>{
    const controller = new AbortController();
    setError(""); setQuery("");
    if (!selected) return ()=>controller.abort();
    void requestComparison(selected.split("\u0000"),"",controller.signal).then(result=>{
      if (controller.signal.aborted) return;
      setData({key:selected,result});
      remember(result.products.map(p=>({id:p.id,category:result.category.id})));
    }).catch(e=>{if (!controller.signal.aborted) setError(e.message);});
    return ()=>controller.abort();
  },[selected]);

  const result = data?.key===selected ? data.result : undefined;
  const normalizedQuery = query.trim();
  const searchKey = selected + "\u0001" + normalizedQuery;
  useEffect(()=>{
    const controller = new AbortController();
    if (!result || normalizedQuery.length<2 || result.products.length>=maxProducts) return ()=>controller.abort();
    const timer = window.setTimeout(()=>{
      setSearchError("");
      void requestComparison(result.products.map(p=>p.id),normalizedQuery,controller.signal).then(out=>{
        if (!controller.signal.aborted) setSuggestions({key:searchKey,items:out.suggestions});
      }).catch(e=>{if (!controller.signal.aborted) setSearchError(e.message);});
    },260);
    return ()=>{window.clearTimeout(timer);controller.abort();};
  },[result,normalizedQuery,searchKey]);

  const items = suggestions?.key===searchKey ? suggestions.items : undefined;
  const rows = new Map<string,{name:string;values:Map<string,string>}>();
  for (const product of result?.products ?? []) {
    for (const spec of product.specifications) {
      const rowKey=spec.attribute_id || spec.name;
      const row=rows.get(rowKey) ?? {name:spec.name,values:new Map<string,string>()};
      const value = spec.value + (spec.unit ? " " + spec.unit : "");
      const previous = row.values.get(product.id);
      row.values.set(product.id,previous && previous!==value ? previous + "، " + value : value);
      rows.set(rowKey,row);
    }
  }
  function change(next:string[]) {
    setQuery("");
    if (!next.length) remember([]);
    navigate(comparisonPath(next));
  }
  return <CommerceShell title="مقایسه محصولات">
    {!selected && <section className="buy-panel"><p>برای شروع، آیکن مقایسه را روی عکس یک محصول بزنید.</p>
      {!!storedComparison().length && <a className="buy-link" href={comparisonPath(storedComparison().map(p=>p.id))}>ادامهٔ مقایسهٔ قبلی</a>}
    </section>}
    {selected && error && <section className="buy-panel"><p role="alert">{error}</p><button className="buy-secondary" type="button" onClick={()=>change([])}>خالی کردن فهرست</button></section>}
    {selected && !result && !error && <p role="status">دریافت مشخصات محصولات…</p>}
    {result && <section className="buy-panel compare-panel">
      <label htmlFor="compare-search">جست‌وجو در {result.category.name}</label>
      <input id="compare-search" type="search" maxLength={100} placeholder="نام یا کد محصول را وارد کنید" value={query} disabled={result.products.length>=maxProducts} onChange={event=>{setQuery(event.target.value);setSearchError("");}} />
      {result.products.length>=maxProducts && <p>برای افزودن محصول دیگر، ابتدا یکی از چهار محصول را بردارید.</p>}
      {searchError && <p role="alert">{searchError}</p>}
      {normalizedQuery.length>=2 && result.products.length<maxProducts && !searchError && !items && <p role="status">جست‌وجو…</p>}
      {items && normalizedQuery.length>=2 && (!items.length ? <p>محصول دیگری در همین دسته پیدا نشد.</p> : <ul className="compare-suggestions">
        {items.map(item=><li key={item.product_id}><button className="buy-secondary" type="button" onClick={()=>change([...result.products.map(p=>p.id),item.product_id])}>
          <CatalogImage src={item.image_url ? apiBase+item.image_url : undefined} alt="" /> {item.name} <span aria-hidden="true">+</span>
        </button></li>)}
      </ul>)}
      <div className="compare-controls">
        {result.products.length>1&&<label className="compare-differences"><input type="checkbox" checked={different} onChange={event=>setDifferent(event.target.checked)} /> فقط تفاوت‌ها</label>}
        <button className="buy-link" type="button" onClick={()=>change([])}>خالی کردن فهرست</button>
      </div>
      <div className="compare-table-wrap" tabIndex={0} role="region" aria-label="جدول مقایسه">
        <table className="compare-table">
          <thead><tr><th scope="col">محصول</th>{result.products.map(product=><th key={product.id} scope="col">
            <a href={product.url}><CatalogImage src={product.image_url ? apiBase+product.image_url : undefined} alt="" />{product.name}</a>
            <button type="button" className="buy-link" aria-label={"حذف " + product.name + " از مقایسه"} onClick={()=>change(result.products.filter(p=>p.id!==product.id).map(p=>p.id))}>حذف</button>
          </th>)}</tr></thead>
          <tbody>
            {(!different || new Set(result.products.map(p=>p.price)).size>1) && <tr><th scope="row">قیمت نقدی</th>{result.products.map(p=><td key={p.id}>{formatPrice(p.price)}</td>)}</tr>}
            {(!different || new Set(result.products.map(p=>p.brand?.name??"")).size>1) && <tr><th scope="row">برند</th>{result.products.map(p=><td key={p.id}>{p.brand?.name??"—"}</td>)}</tr>}
            {[...rows].map(([id,row])=>{
              const values = result.products.map(p=>row.values.get(p.id));
              const differs = new Set(values).size>1;
              return different && !differs ? null : <tr key={id} className={differs ? "compare-different" : undefined}><th scope="row">{row.name}</th>
                {values.map((value,i)=><td key={result.products[i].id}>{value ?? "—"}</td>)}
              </tr>;
            })}
          </tbody>
        </table>
      </div>
    </section>}
  </CommerceShell>;
}
