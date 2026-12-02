import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, MenuItem, Stack, TextField } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { useEffect, useState, type FormEvent } from "react";
import { api, apiRequest } from "../../shared/api";
import { DataTable, PageHeader } from "../../shared/components";
import type { HomeSectionConfig, HomeSectionKind } from "../../shared/types";
import { useWorkspace } from "../../shared/workspace";

type Section = { id: string; version: number; draft: HomeSectionConfig; published?: HomeSectionConfig };
type SectionList = { items: Section[]; can_edit: boolean; can_publish: boolean; can_upload: boolean; order: string[]; layout_version: number };
type Edit = { id?: string; version: number; draft: HomeSectionConfig; readOnly?: boolean };
type MediaSlot = `desktop-${number}` | `mobile-${number}` | `circle-${number}`;
type UploadMedia = (slot: MediaSlot, file: File) => void;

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

export function useHomeSections() {
  const { authToken } = useWorkspace();
  return useQuery({ queryKey: ["home-sections", authToken], queryFn: () => apiRequest<SectionList>("/backoffice/home-sections", authToken) });
}

export function HomeSectionsPage() {
  const { authToken, execute } = useWorkspace();
  const query = useHomeSections();
  const [edit, setEdit] = useState<Edit>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function save(e: FormEvent) {
    e.preventDefault();
    if (!edit || edit.readOnly || busy) return;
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

  async function changePublication(row: Section, value: "publish" | "unpublish") {
    setBusy(true);
    setError("");
    try {
      await execute({ action: "home-section.publish", target: row.id, version: row.version, value });
      await query.refetch();
    } catch (e) {
      setError(e instanceof Error ? e.message : "تغییر وضعیت انتشار انجام نشد.");
    } finally {
      setBusy(false);
    }
  }

  const change = (draft: HomeSectionConfig) => setEdit(current => current ? { ...current, draft } : current);
  const list = query.data;
  async function upload(slot: MediaSlot, file: File) {
    if (!edit?.id || !authToken || busy) return;
    setBusy(true);
    setError("");
    try {
      const { asset_id, version } = await api.uploadBanner(authToken, { id: edit.id, scope: "home-sections", slot, file, version: edit.version, key: crypto.randomUUID() });
      const [device, position] = slot.split("-");
      const index = Number(position);
      setEdit(current => {
        if (!current) return current;
        const draft = { ...current.draft };
        if (device === "circle") {
          draft.circles = draft.circles?.map((row, i) => i === index ? { ...row, asset_id } : row);
        } else {
          draft.banners = draft.banners?.map((row, i) => i !== index ? row :
            device === "desktop" ? { ...row, desktop_id: asset_id } : { ...row, mobile_id: asset_id });
        }
        return { ...current, draft, version };
      });
      await query.refetch();
    } catch (e) {
      setError(e instanceof Error ? e.message : "بارگذاری تصویر انجام نشد.");
    } finally {
      setBusy(false);
    }
  }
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
        <Button disabled={busy || !list.can_publish} onClick={() => void changePublication(row, row.published ? "unpublish" : "publish")}>
          {row.published ? "لغو انتشار" : "انتشار"}
        </Button>
        {row.published && <>
          <Button disabled={busy} onClick={() => {
            if (!row.published) return;
            setError("");
            setEdit({ id: row.id, version: row.version, draft: row.published, readOnly: true });
          }}>نمایش نسخهٔ منتشرشده</Button>
          <Button disabled={busy || !list.can_publish} onClick={() => void changePublication(row, "publish")}>انتشار نسخهٔ تازه</Button>
        </>}
      </> },
    ]} /></section>}
    {edit && <Dialog open fullWidth maxWidth="md" onClose={() => !busy && setEdit(undefined)}>
      <form onSubmit={save}>
        <DialogTitle>{edit.readOnly ? "نسخهٔ منتشرشده" : edit.id ? "ویرایش سکشن" : "سکشن جدید"}</DialogTitle>
        <DialogContent>
          <Stack component="fieldset" disabled={busy || edit.readOnly} spacing={2} sx={{ pt: 1, border: 0, m: 0, p: 0, minWidth: 0 }}>
            {error && <Alert severity="error">{error}</Alert>}
            <TextField select label="نوع سکشن" disabled={Boolean(edit.id)} value={edit.draft.kind} onChange={e => change(sectionDraft(e.target.value as HomeSectionKind, edit.draft.title, edit.draft.description))}>
              {Object.entries(sectionKinds).map(([id, title]) => <MenuItem key={id} value={id}>{title}</MenuItem>)}
            </TextField>
            <TextField required label="عنوان" value={edit.draft.title} onChange={e => change({ ...edit.draft, title: e.target.value })} />
            <TextField required multiline minRows={2} label="شرح" value={edit.draft.description} onChange={e => change({ ...edit.draft, description: e.target.value })} />
            <HomeSectionFields draft={edit.draft} change={change} upload={!edit.readOnly && edit.id && list?.can_upload ? upload : undefined}
              saved={list?.items.find(row => row.id === edit.id)?.draft} />
            {!edit.id && edit.draft.kind !== "products" && <p>برای بارگذاری تصویر، پیش‌نویس را ذخیره و دوباره ویرایش کنید.</p>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={() => setEdit(undefined)}>{edit.readOnly ? "بستن" : "انصراف"}</Button>
          {!edit.readOnly && <Button type="submit" variant="contained" disabled={busy}>ذخیرهٔ پیش‌نویس</Button>}
        </DialogActions>
      </form>
    </Dialog>}
  </>;
}

function HomeSectionFields({ draft, change, upload, saved }: { draft: HomeSectionConfig; change: (draft: HomeSectionConfig) => void; upload?: UploadMedia; saved?: HomeSectionConfig }) {
  if (draft.legacy_source) return <Alert severity="info" action={<Button onClick={() => {
    const next = sectionDraft(draft.kind, draft.title, draft.description);
    if (draft.banners) next.banners = draft.banners;
    if (draft.products?.mode === "category") next.products = draft.products;
    change(next);
  }}>تعریف محتوای تازه</Button>}>نمای فعلی از تنظیمات قبلی صفحهٔ اصلی استفاده می‌کند. محتوای تازه بعد از انتشار جایگزین می‌شود.</Alert>;
  const banners = draft.banners;
  const canUpload = saved?.legacy_source ? undefined : upload;
  if (banners) return <>{saved?.legacy_source && <p>برای بارگذاری تصویر جدید، ابتدا پیش‌نویس این تغییر را ذخیره کنید.</p>}{banners.map((banner, index) => <Stack key={index} component="fieldset" spacing={2}>
    <legend>بنر {index + 1}</legend>
    <SectionMediaField title="تصویر دسکتاپ" id={banner.desktop_id} slot={`desktop-${index}`} upload={canUpload} />
    <SectionMediaField title="تصویر موبایل" id={banner.mobile_id} slot={`mobile-${index}`} upload={canUpload} />
    <TextField label={`لینک بنر ${index + 1}`} dir="ltr" value={banner.link}
      onChange={e => change({ ...draft, banners: banners.map((item, i) => i === index ? { ...item, link: e.target.value } : item) })} />
  </Stack>)}</>;
  if (draft.products) return <ProductFields
    value={draft.products}
    onChange={products => change({ ...draft, products })}
  />;
  return <CircleFields items={draft.circles ?? []} saved={saved?.circles} upload={canUpload}
    onChange={circles => change({ ...draft, circles })} />;
}

type CircleItem = NonNullable<HomeSectionConfig["circles"]>[number];

function CircleFields({ items, saved, upload, onChange }: { items: CircleItem[]; saved?: CircleItem[]; upload?: UploadMedia; onChange: (items: CircleItem[]) => void }) {
  const canUpload = Boolean(upload) && items.length === (saved?.length ?? 0) && items.every((item, index) => {
    const previous = saved?.[index];
    return previous?.title === item.title && previous.link === item.link && previous.asset_id === item.asset_id;
  });
  function move(index: number, step: number) {
    const reordered = [...items];
    [reordered[index], reordered[index + step]] = [reordered[index + step], reordered[index]];
    onChange(reordered);
  }
  function update(index: number, value: Partial<CircleItem>) {
    onChange(items.map((item, i) => i === index ? { ...item, ...value } : item));
  }
  return <>
    {upload && !canUpload && <p>قبل از بارگذاری تصویر، تغییرات آیتم‌ها را ذخیره و دوباره ویرایش کنید.</p>}
    {items.map((item, index) => <Stack key={index} component="fieldset" spacing={2}>
      <legend>آیتم {index + 1}</legend>
      <TextField label={`عنوان آیتم ${index + 1}`} value={item.title} onChange={e => update(index, { title: e.target.value })} />
      <TextField label={`لینک آیتم ${index + 1}`} dir="ltr" value={item.link} onChange={e => update(index, { link: e.target.value })} />
      <SectionMediaField title="تصویر یا آیکن" id={item.asset_id} slot={`circle-${index}`} upload={canUpload ? upload : undefined} />
      <Stack direction="row">
        <Button aria-label={`انتقال آیتم ${index + 1} به بالا`} disabled={index === 0} onClick={() => move(index, -1)}>بالا</Button>
        <Button aria-label={`انتقال آیتم ${index + 1} به پایین`} disabled={index === items.length - 1} onClick={() => move(index, 1)}>پایین</Button>
        <Button aria-label={`حذف آیتم ${index + 1}`} onClick={() => onChange(items.filter((_, i) => i !== index))}>حذف</Button>
      </Stack>
    </Stack>)}
    <Button onClick={() => onChange([...items, { title: "", link: "", asset_id: "" }])}>افزودن آیتم</Button>
  </>;
}

function SectionMediaField({ title, id, slot, upload }: { title: string; id: string; slot: MediaSlot; upload?: UploadMedia }) {
  const { authToken } = useWorkspace();
  const [preview, setPreview] = useState("");
  useEffect(() => {
    setPreview("");
    if (!id || !authToken) return;
    let active = true;
    let url = "";
    void api.bannerAsset(authToken, id).then(blob => {
      if (!active) return;
      url = URL.createObjectURL(blob);
      setPreview(url);
    }).catch(() => undefined);
    return () => {
      active = false;
      if (url) URL.revokeObjectURL(url);
    };
  }, [authToken, id]);
  return <Stack direction="row" spacing={2} alignItems="center">
    {preview && <img src={preview} alt={title} style={{ maxWidth: 96, maxHeight: 64, objectFit: "contain" }} />}
    <Button component="label" disabled={!upload} variant="outlined">
      {id ? `تعویض ${title}` : `بارگذاری ${title}`}
      <input type="file" accept="image/png,image/jpeg,image/webp" hidden tabIndex={-1}
        onChange={e => {
          const file = e.target.files?.[0];
          e.target.value = "";
          if (file) upload?.(slot, file);
        }} />
    </Button>
  </Stack>;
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
