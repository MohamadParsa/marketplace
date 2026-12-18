import { useState, useEffect } from "react";
import { ChoiceField } from "../../shared/option-select";
import { Button, TextField } from "@mui/material";
import type { Workspace } from "../../shared/types";
import { CategoryTree } from "./category-tree";
import { CatalogChoice } from "./catalog-choice";

export type ProductFilters = {
  query: string;
  name: string;
  english: string;
  code: string;
  category: string;
  brand: string;
  status: string;
  active: string;
  stock: string;
};
export const emptyProductFilters: ProductFilters = {
  query: "", name: "", english: "", code: "", category: "", brand: "", status: "all", active: "all", stock: "all",
};
const norm = (value: string) => value.trim().replace(/ي/g, "ی").replace(/ك/g, "ک")
  .replace(/[۰-۹٠-٩]/g, digit => String(digit.charCodeAt(0) - (digit >= "۰" ? 1776 : 1632)))
  .toLocaleLowerCase();

export function filterProductRows(w: Workspace, f: ProductFilters) {
  const parents = new Map(w.categories?.map(category => [category.id, category.parent_id]));
  const inside = (id: string, parent: string) => {
    const seen = new Set<string>();
    while (id && !seen.has(id)) {
      if (id === parent) return true;
      seen.add(id);
      id = parents.get(id) ?? "";
    }
    return false;
  };
  const stock = new Set((w.offers ?? []).filter(offer => offer.stock - offer.reserved > 0).map(offer => offer.product_id));
  const query = norm(f.query);
  return (w.products ?? []).filter(product =>
    (!query || [product.name, product.english_name, product.public_code].some(value => norm(value ?? "").includes(query))) &&
    norm(product.name).includes(norm(f.name)) &&
    norm(product.english_name ?? "").includes(norm(f.english)) &&
    norm(product.public_code ?? "").includes(norm(f.code)) &&
    (!f.category || inside(product.category_id, f.category)) &&
    (!f.brand || product.brand_id === f.brand) &&
    (f.status === "all" || product.status === f.status) &&
    (f.active === "all" || (product.active !== false) === (f.active === "yes")) &&
    (f.stock === "all" || stock.has(product.id) === (f.stock === "yes")),
  );
}

export function ProductCatalogFilters({ state, value, onChange, seller = false }: {
  state: Workspace;
  value: ProductFilters;
  onChange: (value: ProductFilters) => void;
  seller?: boolean;
}) {
  const [draft,setDraft] = useState(value);
  const [advanced,setAdvanced] = useState(false);
  useEffect(() => setDraft(value), [value]);
  const selected = state.categories?.find(row => row.id === draft.category);
  const applied = Object.entries(value).some(([key,current]) => current !== emptyProductFilters[key as keyof ProductFilters]);
  const options = (entries: [string,string][]) => entries.map(([id,name]) => ({id,name}));
  const statusOptions = options([["published","منتشرشده"],["draft","پیش‌نویس"],["pending","در انتظار بررسی"],["rejected","ردشده"]]);
  const stockOptions = options([["yes","دارای موجودی آزاد"],["no","بدون موجودی آزاد"]]);
  return <section aria-label="فیلترهای محصول">
    <form className="work-filter-bar" onSubmit={event => {event.preventDefault();onChange(draft);}}>
      <TextField placeholder="نام کالا، مدل یا کد کالا" inputProps={{"aria-label":"جست‌وجوی کاتالوگ"}}
        value={draft.query} onChange={event => setDraft({...draft,query:event.target.value})}/>
      <Button type="submit" variant="outlined">جست‌وجو</Button>
      <Button variant="outlined" aria-expanded={advanced} onClick={() => setAdvanced(open => !open)}>
        {selected ? "دستهٔ " + selected.name : "دسته و فیلترهای بیشتر"}
      </Button>
      {!seller && <ChoiceField compact label="وضعیت انتشار" clearLabel="همهٔ انتشارها" value={draft.status === "all" ? "" : draft.status}
        options={statusOptions} onChange={status => onChange({...draft,status:status || "all"})}/>}
      {seller && <ChoiceField compact label="موجودی آزاد" clearLabel="همهٔ موجودی‌ها" value={draft.stock === "all" ? "" : draft.stock}
        options={stockOptions} onChange={stock => onChange({...draft,stock:stock || "all"})}/>}
      {applied && <Button onClick={() => onChange(emptyProductFilters)}>پاک‌کردن</Button>}
    </form>
    {advanced && <form className="work-filter-more" onSubmit={event => {event.preventDefault();onChange(draft);}}>
      <div className="work-filter-bar">
        {(["name","english","code"] as const).map((key,index) => <TextField key={key}
          label={["نام فارسی محصول","نام انگلیسی محصول","کد عمومی محصول"][index]} value={draft[key]}
          onChange={event => setDraft({...draft,[key]:event.target.value})}/>)}
        <ChoiceField label="فعال‌بودن محصول" clearLabel="همهٔ وضعیت‌ها" value={draft.active === "all" ? "" : draft.active}
          options={options([["yes","فعال"],["no","غیرفعال"]])} onChange={active => setDraft({...draft,active:active || "all"})}/>
        {!seller && <ChoiceField label="موجودی آزاد" clearLabel="همهٔ موجودی‌ها" value={draft.stock === "all" ? "" : draft.stock}
          options={stockOptions} onChange={stock => setDraft({...draft,stock:stock || "all"})}/>}
        <CatalogChoice label="برند محصول" value={draft.brand}
          options={(state.brands ?? []).map(brand => ({id:brand.id,name:brand.name}))}
          onChange={brand => setDraft({...draft,brand})} clearLabel="همهٔ برندها"/>
      </div>
      <details className="catalog-filter-tree">
        <summary>انتخاب دسته‌بندی{selected && " · " + selected.name}</summary>
        <CategoryTree categories={state.categories ?? []} value={draft.category} allowRoot={false}
          onChange={category => setDraft({...draft,category})}/>
        {draft.category && <Button onClick={() => setDraft({...draft,category:""})}>همهٔ دسته‌ها</Button>}
      </details>
      <Button type="submit" variant="contained">اعمال فیلتر</Button>
    </form>}
  </section>;
}
