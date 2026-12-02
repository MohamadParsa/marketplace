import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, MenuItem, Stack, TextField } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { apiRequest } from "../../shared/api";
import { DataTable, PageHeader } from "../../shared/components";
import type { HomeSectionConfig, HomeSectionKind } from "../../shared/types";
import { useWorkspace } from "../../shared/workspace";

type Section = { id: string; version: number; draft: HomeSectionConfig; published?: HomeSectionConfig };
type SectionList = { items: Section[]; can_edit: boolean; can_publish: boolean };
type Edit = { id?: string; version: number; draft: HomeSectionConfig };

export const sectionKinds: Record<HomeSectionKind, string> = {
  "banner-single": "بنر تکی",
  "banner-pair": "بنر دوتایی",
  "banner-four-row": "بنر چهارتایی یک‌سطری",
  "banner-four-grid": "بنر چهارتایی دوسَطری",
  products: "کروسل محصولات",
  circles: "کروسل دایره‌ای",
};

function sectionDraft(kind: HomeSectionKind, title = "", description = ""): HomeSectionConfig {
  const slots = kind === "banner-single" ? 1 : kind === "banner-pair" ? 2 : kind.startsWith("banner-") ? 4 : 0;
  return {
    kind, title, description,
    ...(slots ? { banners: Array.from({ length: slots }, () => ({ desktop_id: "", mobile_id: "", link: "" })) } : {}),
    ...(kind === "products" ? { products: { mode: "category", limit: 10, more_url: "" } as const } : {}),
    ...(kind === "circles" ? { circles: [] } : {}),
  };
}

export function HomeSectionsPage() {
  const { authToken, execute } = useWorkspace();
  const query = useQuery({ queryKey: ["home-sections", authToken], queryFn: () => apiRequest<SectionList>("/backoffice/home-sections", authToken) });
  const [edit, setEdit] = useState<Edit>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function save(e: FormEvent) {
    e.preventDefault();
    if (!edit || busy) return;
    setBusy(true);
    setError("");
    try {
      await execute({ action: "home-section.save", target: edit.id, version: edit.version, home_section: edit.draft });
      await query.refetch();
      setEdit(undefined);
    } catch (e) {
      setError(e instanceof Error ? e.message : "ذخیرهٔ سکشن انجام نشد.");
    } finally {
      setBusy(false);
    }
  }

  async function changePublication(row: Section) {
    setBusy(true);
    setError("");
    try {
      await execute({ action: "home-section.publish", target: row.id, version: row.version, value: row.published ? "unpublish" : "publish" });
      await query.refetch();
    } catch (e) {
      setError(e instanceof Error ? e.message : "تغییر وضعیت انتشار انجام نشد.");
    } finally {
      setBusy(false);
    }
  }

  const change = (draft: HomeSectionConfig) => setEdit(current => current ? { ...current, draft } : current);
  const list = query.data;
  return <>
    <PageHeader title="سکشن‌ها" description="ایجاد و انتشار بخش‌های صفحهٔ اصلی" action={
      <Button variant="contained" disabled={!query.data?.can_edit} onClick={() => {
        setError("");
        setEdit({ version: 0, draft: sectionDraft("banner-single") });
      }}>سکشن جدید</Button>
    } />
    {!edit && error && <Alert severity="error">{error}</Alert>}
    {query.isPending && <p role="status">در حال دریافت سکشن‌ها…</p>}
    {query.isError && <Alert severity="error" action={<Button onClick={() => void query.refetch()}>تلاش مجدد</Button>}>دریافت سکشن‌ها انجام نشد.</Alert>}
    {list && <section className="panel"><DataTable rows={list.items} empty="هنوز سکشنی تعریف نشده است." columns={[
      { title: "عنوان", render: row => <b>{row.draft.title}</b> },
      { title: "نوع", render: row => sectionKinds[row.draft.kind] },
      { title: "انتشار", render: row => row.published ? "منتشرشده" : "پیش‌نویس" },
      { title: "عملیات", render: row => <>
        <Button disabled={busy || !list.can_edit} onClick={() => {
          setError("");
          setEdit({ id: row.id, version: row.version, draft: row.draft });
        }}>ویرایش</Button>
        <Button disabled={busy || !list.can_publish} onClick={() => void changePublication(row)}>
          {row.published ? "لغو انتشار" : "انتشار"}
        </Button>
        {row.published && <Button disabled={busy || !list.can_publish} onClick={async () => {
          setBusy(true);
          setError("");
          try {
            await execute({ action: "home-section.publish", target: row.id, version: row.version, value: "publish" });
            await query.refetch();
          } catch (e) {
            setError(e instanceof Error ? e.message : "انتشار نسخهٔ تازه انجام نشد.");
          } finally {
            setBusy(false);
          }
        }}>انتشار نسخهٔ تازه</Button>}
      </> },
    ]} /></section>}
    {edit && <Dialog open fullWidth maxWidth="md" onClose={() => !busy && setEdit(undefined)}>
      <form onSubmit={save}>
        <DialogTitle>{edit.id ? "ویرایش سکشن" : "سکشن جدید"}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            {error && <Alert severity="error">{error}</Alert>}
            <TextField select label="نوع سکشن" value={edit.draft.kind} onChange={e => change(sectionDraft(e.target.value as HomeSectionKind, edit.draft.title, edit.draft.description))}>
              {Object.entries(sectionKinds).map(([id, title]) => <MenuItem key={id} value={id}>{title}</MenuItem>)}
            </TextField>
            <TextField required label="عنوان" value={edit.draft.title} onChange={e => change({ ...edit.draft, title: e.target.value })} />
            <TextField required multiline minRows={2} label="شرح" value={edit.draft.description} onChange={e => change({ ...edit.draft, description: e.target.value })} />
            <HomeSectionFields draft={edit.draft} change={change} />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={() => setEdit(undefined)}>انصراف</Button>
          <Button type="submit" variant="contained" disabled={busy}>ذخیرهٔ پیش‌نویس</Button>
        </DialogActions>
      </form>
    </Dialog>}
  </>;
}

function HomeSectionFields({ draft, change }: { draft: HomeSectionConfig; change: (draft: HomeSectionConfig) => void }) {
  if (draft.banners) return <>{draft.banners.map((banner, index) => <TextField key={index} label={`لینک بنر ${index + 1}`} dir="ltr" value={banner.link} onChange={e => change({ ...draft, banners: draft.banners!.map((item, i) => i === index ? { ...item, link: e.target.value } : item) })} />)}</>;
  if (draft.products) return <ProductFields
    value={draft.products}
    onChange={products => change({ ...draft, products })}
  />;
  return <p>آیتم‌های کروسل دایره‌ای</p>;
}

function ProductFields({ value, onChange }: { value: NonNullable<HomeSectionConfig["products"]>; onChange: (value: NonNullable<HomeSectionConfig["products"]>) => void }) {
  const { state } = useWorkspace();
  const [search, setSearch] = useState("");
  const selected = value.product_ids ?? [];
  const products = state.products ?? [];
  const names = new Map(products.map(product => [product.id, product.name]));
  const normalizedSearch = search.trim().toLocaleLowerCase();
  const results = normalizedSearch ? products.filter(product => product.status === "published" && !selected.includes(product.id) &&
    [product.name, product.english_name, product.public_code, product.model].some(text => text?.toLocaleLowerCase().includes(normalizedSearch))).slice(0, 20) : [];

  function move(index: number, step: number) {
    const reordered = [...selected];
    [reordered[index], reordered[index + step]] = [reordered[index + step], reordered[index]];
    onChange({ ...value, product_ids: reordered });
  }

  return <>
    <TextField select label="منبع محصولات" value={value.mode} onChange={e => {
      const mode = e.target.value as typeof value.mode;
      onChange({ mode, limit: value.limit, more_url: "" });
    }}>
      <MenuItem value="category">بر اساس دسته‌بندی</MenuItem>
      <MenuItem value="manual">انتخاب دستی</MenuItem>
    </TextField>
    {value.mode === "category" ? (
      <TextField select label="دسته‌بندی" value={value.category_id ?? ""} onChange={e => onChange({ ...value, category_id: e.target.value })}>
        <MenuItem value="">انتخاب دسته‌بندی</MenuItem>
        {(state.categories ?? []).filter(category => category.published && !category.archived).map(category =>
          <MenuItem value={category.id} key={category.id}>{category.name}</MenuItem>)}
      </TextField>
    ) : <>
      <TextField label="جست‌وجوی کالای منتشرشده" value={search} onChange={e => setSearch(e.target.value)} />
      {normalizedSearch && (results.length ? <Stack alignItems="start">
        {results.map(product => <Button key={product.id} onClick={() => {
          onChange({ ...value, product_ids: [...selected, product.id] });
          setSearch("");
        }}>افزودن {product.name}{product.public_code ? ` (${product.public_code})` : ""}</Button>)}
      </Stack> : <p>کالایی مطابق جست‌وجو پیدا نشد.</p>)}
      {selected.length > 0 && <ol aria-label="ترتیب محصولات کروسل">
        {selected.map((id, index) => <li key={id}>
          <span>{names.get(id) ?? id}</span>
          <Button aria-label={`انتقال ${names.get(id) ?? id} به بالا`} disabled={index === 0} onClick={() => move(index, -1)}>بالا</Button>
          <Button aria-label={`انتقال ${names.get(id) ?? id} به پایین`} disabled={index === selected.length - 1} onClick={() => move(index, 1)}>پایین</Button>
          <Button aria-label={`حذف ${names.get(id) ?? id}`} onClick={() => onChange({ ...value, product_ids: selected.filter(item => item !== id) })}>حذف</Button>
        </li>)}
      </ol>}
    </>}
    <TextField required type="number" label="تعداد نمایش در صفحهٔ اصلی" value={value.limit || ""}
      slotProps={{ htmlInput: { min: 1, max: 100 } }} onChange={e => onChange({ ...value, limit: Number(e.target.value) })} />
    <TextField label="لینک مشاهدهٔ بیشتر" dir="ltr" value={value.more_url}
      helperText={value.mode === "manual" ? "برای نمونه /search?section=mobile-picks" : "نشانی صفحهٔ محصولات دستهٔ انتخاب‌شده"}
      onChange={e => onChange({ ...value, more_url: e.target.value })} />
  </>;
}
