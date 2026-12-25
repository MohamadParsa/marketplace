
import { Alert, Button, LinearProgress, MenuItem, TextField } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router-dom";
import { apiRequest } from "../../shared/api";
import { DataTable, PageHeader } from "../../shared/components";
import { number } from "../../shared/format";
import { useWorkspace } from "../../shared/workspace";

type Count = { id: string; name: string; total: number; available: number };
type MissingProduct = { id: string; code: string; name: string; category: string; reason: string };
type AvailabilityReport = {
  summary: Count;
  categories: Count[];
  stores: Count[];
  missing: MissingProduct[];
  missing_total: number;
  page: number;
  page_size: number;
};

const percent = new Intl.NumberFormat("fa-IR", { style: "percent", maximumFractionDigits: 1 });
const reasons: Record<string, string> = {
  "no-offer": "عرضه ثبت نشده",
  "no-price": "قیمت معتبر ندارد",
  "not-buyable": "عرضه قابل خرید ندارد",
};
function share(row: Count) {
  return row.total ? percent.format(row.available / row.total) : "—";
}

export function CatalogAvailabilityReport() {
  const { authToken, state } = useWorkspace();
  const [category, setCategory] = useState("");
  const [store, setStore] = useState("");
  const [page, setPage] = useState(1);
  const query = useQuery({
    queryKey: ["catalog-availability", authToken, category, store, page],
    queryFn: () => {
      const params = new URLSearchParams({ page: String(page) });
      if (category) params.set("category", category);
      if (store) params.set("store", store);
      return apiRequest<AvailabilityReport>("/backoffice/catalog/availability?" + params, authToken);
    },
  });
  const result = query.data;
  const pages = result ? Math.max(1, Math.ceil(result.missing_total / result.page_size)) : 1;
  const categories = state.categories ?? [];
  const categoriesByID = new Map(categories.map(row => [row.id, row]));
  const publishedCategories = categories.filter(row => {
    let current = row;
    const seen = new Set<string>();
    while (current.published && !current.archived && !seen.has(current.id)) {
      if (!current.parent_id) return true;
      seen.add(current.id);
      const parent = categoriesByID.get(current.parent_id);
      if (!parent) return false;
      current = parent;
    }
    return false;
  });
  const columns = (name: string) => [
    { title: name, render: (row: Count) => row.name },
    { title: "کل کالاها", render: (row: Count) => number(row.total) },
    { title: "قابل خرید", render: (row: Count) => number(row.available) },
    { title: "پوشش", render: (row: Count) => share(row) },
  ];
  return <>
    <PageHeader title="پوشش موجودی کاتالوگ" description="دسته‌ها و فروشگاه‌هایی را پیدا کنید که کالای عمومی آمادهٔ خرید نقدی ندارند."
      areaNavigation={false}
      action={<Button component={Link} to="/reports" variant="outlined">مرکز گزارش‌ها</Button>}/>
    <div className="work-filter-bar">
      <TextField select size="small" label="دسته‌بندی" value={category}
        onChange={event => { setCategory(event.target.value); setPage(1); }}>
        <MenuItem value="">همهٔ دسته‌ها</MenuItem>
        {publishedCategories.map(row => <MenuItem key={row.id} value={row.id}>{row.name}</MenuItem>)}
      </TextField>
      <TextField select size="small" label="فروشگاه" value={store}
        onChange={event => { setStore(event.target.value); setPage(1); }}>
        <MenuItem value="">همهٔ فروشگاه‌ها</MenuItem>
        {(state.stores ?? []).map(row => <MenuItem key={row.id} value={row.id}>{row.name}</MenuItem>)}
      </TextField>
      <Button variant="outlined" disabled={query.isFetching} onClick={() => void query.refetch()}>به‌روزرسانی</Button>
    </div>
    {query.isFetching && <LinearProgress aria-label="دریافت گزارش موجودی"/>}
    {query.isError && <Alert severity="error">{query.error.message}</Alert>}
    {result && <section aria-busy={query.isFetching}>
      <div className="work-metrics" aria-label="خلاصهٔ پوشش موجودی">
        <div className="work-metric"><span><strong>{number(result.summary.total)}</strong> کالای عمومی در این محدوده</span></div>
        <div className="work-metric"><span><strong>{number(result.summary.available)}</strong> کالای قابل خرید</span></div>
        <div className="work-metric"><span><strong>{share(result.summary)}</strong> پوشش موجودی</span></div>
      </div>
      <DataTable compactToolbar showExport={false} rows={result.missing}
        intro={<div className="dashboard-queue-heading"><h2>کالاهای بدون عرضهٔ قابل خرید</h2><p>{number(result.missing_total)} کالا در این محدوده</p></div>}
        searchable={false} empty={result.missing_total ? "این صفحه ردیفی ندارد. به صفحهٔ قبل برگردید." : "در این محدوده کالایی بدون عرضهٔ قابل خرید نیست."}
        columns={[
          { title: "کالا", render: row => <Link to={"/products/" + encodeURIComponent(row.id) + "?tab=offers"}>{row.name}</Link> },
          { title: "کد", render: row => <bdi>{row.code || "—"}</bdi> },
          { title: "دسته", render: row => row.category },
          { title: "وضعیت", render: row => reasons[row.reason] ?? row.reason },
        ]}/>
      {pages > 1 && <div className="work-row-actions" aria-label="صفحه‌بندی کالاهای بدون عرضه">
        <Button size="small" disabled={page<=1} onClick={() => setPage(page-1)}>قبلی</Button>
        <span>صفحهٔ {number(page)} از {number(pages)}</span>
        <Button size="small" disabled={page>=pages} onClick={() => setPage(page+1)}>بعدی</Button>
      </div>}
      <details className="work-queue dashboard-secondary">
        <summary>پوشش به تفکیک دسته‌بندی</summary>
        <p>شمار هر دسته شامل زیرشاخه‌های آن است.</p>
        <DataTable compactToolbar showExport={false} rows={result.categories} searchable={false} columns={columns("دسته‌بندی")}/>
      </details>
      <details className="work-queue dashboard-secondary">
        <summary>پوشش به تفکیک فروشگاه</summary>
        <p>برای هر فروشگاه، شمار کل از کالاهای عمومی دارای حداقل یک عرضه در همان فروشگاه محاسبه می‌شود.</p>
        <DataTable compactToolbar showExport={false} rows={result.stores} searchable={false} columns={columns("فروشگاه")}/>
      </details>
    </section>}
  </>;
}
