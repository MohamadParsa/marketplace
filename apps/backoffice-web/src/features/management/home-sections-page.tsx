import { HomeContentNav } from "./home-content-nav";
import { ChoiceField } from "../../shared/option-select";
import { EditorTabs } from "../../shared/editor-tabs";
import { GuidedFormTitle } from "../../shared/section-help";
import { CreateButton } from "../../shared/create-button";
import { Alert, Button, Checkbox, Chip, Dialog, DialogActions, DialogContent, FormControlLabel, MenuItem, Stack, TextField } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { createContext, useContext, useEffect, useRef, useState, type FormEvent } from "react";
import { api, apiRequest, loadVitrineAsset, uploadVitrineAsset } from "../../shared/api";
import { DataTable, PageHeader } from "../../shared/components";
import type { HomePalette, HomeSectionConfig, HomeSectionKind } from "../../shared/types";
import { useWorkspace } from "../../shared/workspace";
import { PersianDateField } from "../../../../../packages/date-controls/persian-date-field";

const MediaEndpoint = createContext<string | undefined>(undefined);

type Section = { id: string; version: number; draft: HomeSectionConfig; published?: HomeSectionConfig; campaign_slug?: string };
type CopySource = { id: string; title: string; kind: HomeSectionKind };
type SectionList = { copy_sources?: CopySource[]; items: Section[]; can_edit: boolean; can_publish: boolean; can_upload: boolean; order: string[]; layout_version: number };
type Edit = { id?: string; version: number; draft: HomeSectionConfig; readOnly?: boolean };
type MediaSlot = `desktop-${number}` | `mobile-${number}` | `circle-${number}`;
type UploadMedia = (slot: MediaSlot, file: File) => void;

export const sectionKinds: Record<HomeSectionKind, string> = {
  "banner-single": "بنر تکی",
  "banner-pair": "بنر دوتایی",
  "banner-four-row": "بنر چهارتایی یک‌سطری",
  "banner-four-grid": "بنر چهارتایی دوسَطری",
  slideshow: "اسلایدشو",
  products: "کروسل محصولات",
  circles: "کروسل دایره‌ای",
  "category-tiles": "کروسل مستطیلی دسته‌بندی‌ها",
  "brand-logos": "لوگوهای برندها",
  "special-offers": "تخفیف ویژه",
};

function sectionDraft(kind: HomeSectionKind, title = "", description = ""): HomeSectionConfig {
  const slots = kind === "banner-single" ? 1 : kind === "banner-pair" ? 2 : kind.startsWith("banner-") ? 4 : 0;
  return {
    kind, title, description,
    ...(slots ? { banners: Array.from({ length: slots }, () => ({ desktop_id: "", mobile_id: "", link: "" })) } : {}),
    ...(kind === "slideshow" ? { banners: [{ desktop_id: "", mobile_id: "", link: "" }], interval_seconds: 6 } : {}),
    ...(kind === "products" ? { products: { mode: "category", limit: 10, more_url: "" } as const } : {}),
    ...(kind === "special-offers" ? { products: { mode: "special", limit: 10, more_url: "/offers" } as const } : {}),
    ...(kind === "circles" || kind === "category-tiles" || kind === "brand-logos" ? { circles: [] } : {}),
  };
}

export function useHomeSections(vitrineEndpoint?: string) {
  const { authToken } = useWorkspace();
  const path = vitrineEndpoint ? vitrineEndpoint+"/sections" : "/backoffice/home-sections";
  return useQuery({ queryKey: ["home-sections", authToken, path], queryFn: () => apiRequest<SectionList>(path, authToken) });
}

export function HomeSectionsPage({vitrineEndpoint, vitrineTheme, initialAction}: {
  vitrineEndpoint?: string;
  vitrineTheme?: string;
  initialAction?: "copy" | "presets";
} = {}) {
  const { authToken, execute } = useWorkspace();
  const query = useHomeSections(vitrineEndpoint);
  const saveCommand: typeof execute = action => vitrineEndpoint ? apiRequest<void>(vitrineEndpoint+"/sections", authToken, action) : execute(action);
  const [edit, setEdit] = useState<Edit>();
  const [removeDraft, setRemoveDraft] = useState<Section>();
  const [editorTab,setEditorTab] = useState("identity");
  const [copyOpen, setCopyOpen] = useState(initialAction === "copy");
  const [copySource, setCopySource] = useState("");
  const [preset, setPreset] = useState(initialAction === "presets" && vitrineTheme && vitrineTheme !== "cherriva" ? vitrineTheme : "");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function addPresets(e: FormEvent) {
    e.preventDefault();
    if (!vitrineEndpoint || !preset || busy) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiRequest(vitrineEndpoint+"/sections/presets", authToken, {theme:preset});
      await query.refetch();
      setPreset("");
      setNotice("بنر اصلی و بنر دوتایی در فهرست سکشن‌ها آماده‌اند. برای دیدن در سایت، «انتشار و نمایش» را بزنید.");
    } catch (e) {
      setError(e instanceof Error ? e.message : "آماده‌سازی بنرهای نمونه انجام نشد.");
    } finally {
      setBusy(false);
    }
  }

  async function copySection(e: FormEvent) {
    e.preventDefault();
    if (!vitrineEndpoint || !copySource || busy) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const row = await apiRequest<Section>(vitrineEndpoint+"/sections/copy", authToken, {source_id: copySource});
      await query.refetch();
      setCopyOpen(false);
      setNotice("کپی ذخیره شد. پس از بررسی سکشن، «انتشار و نمایش» را بزنید.");
      setEdit({id: row.id, version: row.version, draft: row.draft});
    } catch (e) {
      setError(e instanceof Error ? e.message : "کپی سکشن انجام نشد.");
    } finally {
      setBusy(false);
    }
  }

  async function save(e: FormEvent) {
    e.preventDefault();
    if (!edit || edit.readOnly || busy) return;
    setBusy(true);
    setError("");
    try {
      await saveCommand({ action: "home-section.save", target: edit.id, version: edit.version, home_section: edit.draft });
      await query.refetch();
      setEdit(undefined);
    } catch (e) {
      setError(e instanceof Error ? e.message : "ذخیرهٔ سکشن انجام نشد.");
    } finally {
      setBusy(false);
    }
  }

  async function changePublication(row: Section, value: "publish" | "unpublish" | "publish-and-place") {
    setBusy(true);
    setError("");
    try {
      setNotice("");
      await saveCommand({ action: "home-section.publish", target: row.id, version: row.version, value });
      await query.refetch();
      if (value === "publish-and-place") setNotice("سکشن منتشر شد و به صفحهٔ اصلی ویترین اضافه شد.");
    } catch (e) {
      setError(e instanceof Error ? e.message : "تغییر وضعیت انتشار انجام نشد.");
    } finally {
      setBusy(false);
    }
  }

  async function deleteDraft(row: Section) {
    setBusy(true);
    setError("");
    try {
      await saveCommand({ action: "home-section.publish", target: row.id, version: row.version, value: "delete-draft" });
      await query.refetch();
      setRemoveDraft(undefined);
      setNotice("پیش‌نویس از کتابخانه حذف شد.");
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "حذف پیش‌نویس انجام نشد.");
    } finally {
      setBusy(false);
    }
  }

  async function addPublishedToLayout(row: Section) {
    const list = query.data;
    if (!vitrineEndpoint || !list || list.order.includes(row.id) || busy) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await saveCommand({action: "home-section.layout", version: list.layout_version, home_order: [...list.order, row.id]});
      await query.refetch();
      setNotice("سکشن در چینش صفحهٔ اصلی ویترین قرار گرفت.");
    } catch (e) {
      setError(e instanceof Error ? e.message : "افزودن به صفحهٔ اصلی انجام نشد.");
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
      const { asset_id, version } = vitrineEndpoint
        ? await uploadVitrineAsset(vitrineEndpoint+"/sections/"+encodeURIComponent(edit.id)+"/media/"+slot, authToken, file, edit.version)
        : await api.uploadHomeSectionImage(authToken, { id: edit.id, slot, file, version: edit.version, key: crypto.randomUUID() });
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
  useEffect(() => setEditorTab("identity"), [edit?.id, !!edit]);
  return <MediaEndpoint.Provider value={vitrineEndpoint}>
    {!vitrineEndpoint && <PageHeader title="کتابخانهٔ سکشن‌ها" description="ساخت، ویرایش و انتشار بنرها، دسته‌ها و کروسل‌ها" areaNavigation={false}/>}
    {!edit && notice && <Alert severity="success">{notice}</Alert>}
    {!edit && !copyOpen && !preset && error && <Alert severity="error">{error}</Alert>}
    {query.isPending && <p role="status">در حال دریافت سکشن‌ها…</p>}
    {query.isError && <Alert severity="error" action={<Button onClick={() => void query.refetch()}>تلاش مجدد</Button>}>دریافت سکشن‌ها انجام نشد.</Alert>}
    {vitrineEndpoint && list?.items.some(row => row.published && !list.order.includes(row.id)) &&
      <Alert severity="info" sx={{mb:2}}>سکشن منتشرشده‌ای که در چینش نیست، در سایت نمایش داده نمی‌شود. از دکمهٔ «افزودن به صفحهٔ اصلی» استفاده کنید.</Alert>}
    {list && <section className="grid-page-panel"><DataTable intro={!vitrineEndpoint && <HomeContentNav current="sections"/>}
          actions={
            <Stack direction="row" flexWrap="wrap" gap={1}>
            {vitrineEndpoint && <Button variant="outlined" disabled={!query.data?.can_edit || busy} onClick={() => {
              setError("");
              setCopySource("");
              setCopyOpen(true);
            }}>کپی از سایت اصلی</Button>}
            {vitrineEndpoint && <Button variant="outlined" disabled={!query.data?.can_edit || busy}
              onClick={()=>{setError("");setPreset(vitrineTheme && vitrineTheme!=="cherriva"?vitrineTheme:"gold");}}>بنرهای نمونه</Button>}
            <CreateButton disabled={!query.data?.can_edit} onClick={() => {
              setError("");
              setEdit({ version: 0, draft: sectionDraft("banner-single") });
            }}>سکشن جدید</CreateButton>
            </Stack>
          }
          refresh={() => query.refetch({ throwOnError: true })} rows={list.items} empty="هنوز سکشنی تعریف نشده است." columns={[
      { title: "عنوان", render: row => <b>{row.draft.title || "بدون عنوان"}</b> },
      { title: "نوع", render: row => sectionKinds[row.draft.kind] },
      { title: "انتشار", render: row => <Chip size="small" color={row.published ? "success" : "default"} label={row.published ? "منتشرشده" : "پیش‌نویس"} /> },
      ...(vitrineEndpoint ? [{ title: "چینش", render: (row:Section) => <Chip size="small" variant="outlined" label={list.order.includes(row.id) ? "در صفحهٔ اصلی" : "خارج از چینش"} /> }] : []),
      { title: "عملیات", render: row => <>
        <Button disabled={busy || !list.can_edit} onClick={() => {
          setError("");
          setEdit({ id: row.id, version: row.version, draft: row.draft });
        }}>ویرایش</Button>
        {!row.published && !row.campaign_slug && !row.draft.legacy_source && !list.order.includes(row.id) && list.can_publish &&
          <Button size="small" color="error" disabled={busy} onClick={() => { setError(""); setRemoveDraft(row); }}>حذف پیش‌نویس</Button>}
        {!row.published && vitrineEndpoint && !list.order.includes(row.id)
          ? <Button variant="contained" disabled={busy || !list.can_publish} onClick={() => void changePublication(row, "publish-and-place")}>انتشار و نمایش</Button>
          : <Button disabled={busy || !list.can_publish} onClick={() => void changePublication(row, row.published ? "unpublish" : "publish")}>
              {row.published ? "لغو انتشار" : "انتشار"}
            </Button>}
        {vitrineEndpoint && row.published && !list.order.includes(row.id) &&
          <Button variant="outlined" disabled={busy || !list.can_publish} onClick={() => void addPublishedToLayout(row)}>افزودن به صفحهٔ اصلی</Button>}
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
    {removeDraft && <Dialog open fullWidth maxWidth="xs" onClose={() => !busy && setRemoveDraft(undefined)}>
      <GuidedFormTitle>حذف پیش‌نویس سکشن</GuidedFormTitle>
      <DialogContent dividers>
        <p>پیش‌نویس «{removeDraft.draft.title || sectionKinds[removeDraft.draft.kind]}» از کتابخانه برداشته شود؟</p>
        {error && <Alert severity="error">{error}</Alert>}
      </DialogContent>
      <DialogActions>
        <Button disabled={busy} onClick={() => setRemoveDraft(undefined)}>انصراف</Button>
        <Button disabled={busy} color="error" variant="contained" onClick={() => void deleteDraft(removeDraft)}>تأیید حذف</Button>
      </DialogActions>
    </Dialog>}
    {preset && list?.can_edit && <Dialog open fullWidth maxWidth="sm" onClose={()=>!busy&&setPreset("")}>
      <form onSubmit={addPresets}>
        <GuidedFormTitle section="vitrine-banners">افزودن بنرهای نمونه</GuidedFormTitle>
        <DialogContent>
          <Stack gap={2}>
            {error&&<Alert severity="error">{error}</Alert>}
            <TextField select label="تم بنرها" value={preset} disabled={busy} onChange={event=>setPreset(event.target.value)}>
              <MenuItem value="gold">طلا</MenuItem><MenuItem value="digital">دیجیتال</MenuItem><MenuItem value="pet">پت‌شاپ</MenuItem>
            </TextField>
            <p>بنر اصلی و بنر دوتایی، با تصویر دسکتاپ و موبایل، به پیش‌نویس‌های ویترین اضافه می‌شوند.</p>
          </Stack>
        </DialogContent>
        <DialogActions><Button disabled={busy} onClick={()=>setPreset("")}>انصراف</Button>
          <Button type="submit" variant="contained" disabled={busy}>افزودن پیش‌نویس‌ها</Button></DialogActions>
      </form>
    </Dialog>}
    {copyOpen && list?.can_edit && <Dialog open fullWidth maxWidth="sm" onClose={() => !busy && setCopyOpen(false)}>
      <form onSubmit={copySection}>
        <GuidedFormTitle section="vitrine-copy">کپی سکشن سایت اصلی</GuidedFormTitle>
        <DialogContent>
          <Stack gap={2} sx={{pt:1}}>
            {error && <Alert severity="error">{error}</Alert>}
            {list?.copy_sources?.length ? <ChoiceField label="سکشن منتشرشده" value={copySource}
              disabled={busy} onChange={setCopySource}
              options={list.copy_sources.map(row => ({ id: row.id, name: (row.title || "بدون عنوان") + " · " + sectionKinds[row.kind] }))}/>
              : <Alert severity="info">سکشن منتشرشده‌ای در سایت اصلی وجود ندارد.</Alert>}
            <p>تنظیمات و تصاویر به پیش‌نویس مستقل ویترین منتقل می‌شوند. دسته‌ها و محصولات کروسل باید در محدودهٔ ویترین باشند.</p>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={() => setCopyOpen(false)}>انصراف</Button>
          <Button type="submit" variant="contained" disabled={busy || !copySource}>ساخت کپی</Button>
        </DialogActions>
      </form>
    </Dialog>}
    {edit && <Dialog open fullWidth maxWidth="md" onClose={() => !busy && setEdit(undefined)}>
      <form onSubmit={save}>
        <GuidedFormTitle>{edit.readOnly ? "نسخهٔ منتشرشده" : edit.id ? "ویرایش سکشن" : "سکشن جدید"}</GuidedFormTitle>
        <DialogContent>
          <Stack component="fieldset" disabled={busy || edit.readOnly} spacing={2} sx={{ pt: 1, border: 0, m: 0, p: 0, minWidth: 0 }}>
            {error && <Alert severity="error">{error}</Alert>}
            <EditorTabs contained label="بخش‌های سکشن" value={editorTab} onChange={setEditorTab} disabled={busy} panels={[
            {id:"identity",label:"اطلاعات پایه",content:<section className="settings-form-group">
            <h3>مشخصات سکشن</h3>
            <div className="settings-field-grid">
            <TextField select label="نوع سکشن" disabled={Boolean(edit.id)} value={edit.draft.kind} onChange={e => change(sectionDraft(e.target.value as HomeSectionKind, edit.draft.title, edit.draft.description))}>
              {Object.entries(sectionKinds).map(([id, title]) => <MenuItem key={id} value={id}>{title}</MenuItem>)}
            </TextField>
            <TextField label="عنوان (اختیاری)" value={edit.draft.title} onChange={e => change({ ...edit.draft, title: e.target.value })} />
            <TextField className="settings-full-width" multiline minRows={2} label="شرح (اختیاری)" value={edit.draft.description} onChange={e => change({ ...edit.draft, description: e.target.value })} />
            </div>
            </section>},
            {id:"appearance",label:"ظاهر و رنگ",content:!edit.draft.legacy_source ? <section className="settings-form-group">
              <h3>ظاهر و نحوهٔ نمایش</h3>
              <PaletteFields title="ظاهر و رنگ سکشن" value={edit.draft.appearance} tone
                onChange={appearance => change({ ...edit.draft, appearance })} />
              <PaletteFields title="ظاهر پیش‌فرض آیتم‌های سکشن" value={edit.draft.item_appearance}
                onChange={item_appearance => change({ ...edit.draft, item_appearance })} />
              <FormControlLabel label="عنوان و شرح در سایت پنهان باشد"
                control={<Checkbox checked={Boolean(edit.draft.hide_heading)}
                  onChange={e => change({ ...edit.draft, hide_heading: e.target.checked })} />} />
            </section> : <Alert severity="info">این سکشن از تنظیمات قدیمی خوانده می‌شود. در تب محتوا می‌توانید منبع را اصلاح کنید.</Alert>},
            {id:"items",label:"محتوا و آیتم‌ها",content:<section className="settings-form-group">
              <h3>محتوای سکشن</h3>
            <HomeSectionFields draft={edit.draft} change={change} upload={!edit.readOnly && edit.id && list?.can_upload ? upload : undefined}
              saved={list?.items.find(row => row.id === edit.id)?.draft} />
            {!edit.id && !edit.draft.products && <p>برای بارگذاری تصویر، پیش‌نویس را ذخیره و دوباره ویرایش کنید.</p>}
            </section>},
            ]}/>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={() => setEdit(undefined)}>{edit.readOnly ? "بستن" : "انصراف"}</Button>
          {!edit.readOnly && <Button type="submit" variant="contained" disabled={busy}>ذخیرهٔ پیش‌نویس</Button>}
        </DialogActions>
      </form>
    </Dialog>}
  </MediaEndpoint.Provider>;
}

function PaletteFields({ title, value, tone = false, onChange }: { title: string; value?: HomePalette; tone?: boolean; onChange: (value: HomePalette) => void }) {
  const colors = [["background","رنگ زمینه"],["background_end","رنگ دوم زمینه برای طیف"],["text","رنگ نوشته"],["accent","رنگ تأکید و حاشیه"]] as const;
  return <details>
    <summary>{title}</summary>
    <Stack spacing={2} sx={{ py: 2 }}>
      {tone && <TextField select label="قالب رنگ" value={value?.tone ?? ""} onChange={e =>
        onChange({ ...value, tone: e.target.value === "cherry" ? "cherry" : undefined })}>
        <MenuItem value="">پیش‌فرض روشن</MenuItem><MenuItem value="cherry">آلبالویی چریوا</MenuItem>
      </TextField>}
      {colors.map(([key,label]) => <TextField key={key} label={label} value={value?.[key] ?? ""} dir="ltr"
        helperText="اختیاری، کد شش‌رقمی مانند #8B2450"
        slotProps={{ htmlInput: { pattern: "#[0-9a-fA-F]{6}", maxLength: 7 } }}
        onChange={e => onChange({ ...value, [key]: e.target.value || undefined })} />)}
      <TextField label="گردی گوشه (پیکسل)" value={value?.radius ?? ""} type="number" slotProps={{ htmlInput: { min: 0, max: 48, step: 1 } }}
        onChange={e => onChange({ ...value, radius: e.target.value === "" ? undefined : Number(e.target.value) })} />
    </Stack>
  </details>;
}

function HomeSectionFields({ draft, change, upload, saved }: { draft: HomeSectionConfig; change: (draft: HomeSectionConfig) => void; upload?: UploadMedia; saved?: HomeSectionConfig }) {
  if (draft.legacy_source) return <Alert severity="info" action={<Button onClick={() => {
    const kind = draft.legacy_source === "categories" ? "category-tiles" : draft.legacy_source === "special" ? "special-offers" : draft.kind;
    const next = sectionDraft(kind, draft.title, draft.description);
    if (draft.banners) next.banners = draft.banners;
    if (draft.products?.mode === "category") next.products = draft.products;
    change(next);
  }}>تعریف محتوای تازه</Button>}>نمای فعلی از تنظیمات قبلی صفحهٔ اصلی استفاده می‌کند. محتوای تازه بعد از انتشار جایگزین می‌شود.</Alert>;
  const banners = draft.banners ?? [];
  const canUpload = saved?.legacy_source ? undefined : upload;
  if (draft.kind === "slideshow" || draft.banners) {
    const slideshow = draft.kind === "slideshow";
    const label = slideshow ? "اسلاید" : "بنر";
    const savedBanners = saved?.banners ?? [];
    // The upload route addresses persisted slots by index. New/reordered slots must be saved first.
    const slotsMatch = !slideshow || (banners.length === savedBanners.length && banners.every((item, index) => {
      const previous = savedBanners[index];
      return item.desktop_id === previous.desktop_id && item.mobile_id === previous.mobile_id &&
        item.link === previous.link && (item.alt ?? "") === (previous.alt ?? "");
    }));
    function move(index: number, step: number) {
      const next = [...banners];
      [next[index], next[index + step]] = [next[index + step], next[index]];
      change({ ...draft, banners: next });
    }
    return <>
      {slideshow && <TextField label="زمان نمایش هر اسلاید (ثانیه)" type="number" required
        value={draft.interval_seconds || ""} slotProps={{ htmlInput: { min: 3, max: 30, step: 1 } }}
        onChange={e => change({ ...draft, interval_seconds: Number(e.target.value) })} />}
      {(saved?.legacy_source || (canUpload && !slotsMatch)) &&
        <p>برای بارگذاری تصویر در جایگاه درست، تغییرات پیش‌نویس را ذخیره و دوباره ویرایش کنید.</p>}
      {banners.map((banner, index) => <Stack key={index} component="fieldset" spacing={2}>
        <legend>{label} {index + 1}</legend>
        <SectionMediaField lazy={slideshow} title="تصویر دسکتاپ" id={banner.desktop_id} slot={`desktop-${index}`} upload={slotsMatch ? canUpload : undefined} />
        <SectionMediaField lazy={slideshow} title="تصویر موبایل" id={banner.mobile_id} slot={`mobile-${index}`} upload={slotsMatch ? canUpload : undefined} />
        <TextField label={`لینک ${label} ${index + 1}`} dir="ltr" value={banner.link}
          helperText={slideshow ? "مسیر داخلی فروشگاه، مثل ‎/category/mobile" : undefined}
          onChange={e => change({ ...draft, banners: banners.map((item, i) => i === index ? { ...item, link: e.target.value } : item) })} />
        <PaletteFields title="ظاهر این آیتم" value={banner.appearance} onChange={appearance =>
          change({ ...draft, banners: banners.map((item, i) => i === index ? { ...item, appearance } : item) })} />
        <TextField label={`توضیح جایگزین تصویر ${index + 1}`} value={banner.alt ?? ""}
          onChange={e => change({ ...draft, banners: banners.map((item, i) => i === index ? { ...item, alt: e.target.value } : item) })} />
        {slideshow && <Stack direction="row">
            <Button aria-label={`انتقال اسلاید ${index + 1} به بالا`} disabled={index === 0} onClick={() => move(index, -1)}>بالا</Button>
            <Button aria-label={`انتقال اسلاید ${index + 1} به پایین`} disabled={index === banners.length - 1} onClick={() => move(index, 1)}>پایین</Button>
            <Button aria-label={`حذف اسلاید ${index + 1}`} onClick={() => change({ ...draft, banners: banners.filter((_, i) => i !== index) })}>حذف</Button>
        </Stack>}
      </Stack>)}
      {slideshow && <Button onClick={() => change({ ...draft, banners: [...banners, { desktop_id: "", mobile_id: "", link: "" }] })}>افزودن اسلاید</Button>}
    </>;
  }
  if (draft.products?.mode === "special") {
    const products = draft.products;
    return <>
      <TextField required label="حداکثر تعداد کالاهای تخفیف‌دار" type="number" value={products.limit || ""}
        slotProps={{ htmlInput: { min: 1, max: 100 } }}
        onChange={e => change({ ...draft, products: { ...products, limit: Number(e.target.value) } })} />
      <TextField required label="لینک مشاهدهٔ همهٔ تخفیف‌ها" dir="ltr" value={products.more_url}
        onChange={e => change({ ...draft, products: { ...products, more_url: e.target.value } })} />
    </>;
  }
  if (draft.products) return <>
    <ProductFields
      value={draft.products}
      onChange={products => change({ ...draft, products, campaign: products.mode === "manual" ? draft.campaign : undefined })}
    />
    {draft.products.mode === "manual" && <CampaignFields draft={draft} change={change}/>}
  </>;
  return <CircleFields items={draft.circles ?? []} saved={saved?.circles} upload={canUpload} tiles={draft.kind === "category-tiles"} logos={draft.kind === "brand-logos"}
    onChange={circles => change({ ...draft, circles })} />;
}

type CircleItem = NonNullable<HomeSectionConfig["circles"]>[number];

function CampaignFields({ draft, change }: { draft: HomeSectionConfig; change: (draft: HomeSectionConfig) => void }) {
  const campaign = draft.campaign;
  const path = draft.products?.more_url ?? "";
  const share = path.startsWith("/search?section=") && !path.includes("&")
    ? path + "&utm_source=social&utm_medium=organic&utm_campaign=" + encodeURIComponent(path.slice("/search?section=".length))
    : "";
  return <section className="settings-form-group">
    <FormControlLabel control={<Checkbox checked={!!campaign} onChange={e => change({ ...draft, campaign: e.target.checked ? {} : undefined })} />}
      label="لندینگ زمان‌دار کمپین"/>
    {campaign && <Stack spacing={2}>
      <p>عنوان را در اطلاعات پایه وارد کنید. نشانی بخش از نخستین انتشار ثابت است. برای توقف دستی، «لغو انتشار» را در فهرست بزنید.</p>
      <div className="settings-field-grid">
        <PersianDateField label="شروع نمایش (اختیاری)" dateTime value={campaign.starts_at ?? ""}
          onChange={starts_at => change({ ...draft, campaign: { ...campaign, starts_at: starts_at || undefined } })}/>
        <PersianDateField label="پایان نمایش" dateTime required value={campaign.ends_at ?? ""}
          onChange={ends_at => change({ ...draft, campaign: { ...campaign, ends_at: ends_at || undefined } })}/>
      </div>
      {share && <TextField label="نمونهٔ لینک اشتراک‌گذاری برای شبکهٔ اجتماعی" value={share}
        slotProps={{ htmlInput: { readOnly: true, dir: "ltr" } }} helperText="پس از انتشار، این نشانی را در همان میزبان سایت باز کنید."/>}
    </Stack>}
  </section>;
}

function CircleFields({ items, saved, upload, onChange, tiles, logos }: { items: CircleItem[]; saved?: CircleItem[]; upload?: UploadMedia; onChange: (items: CircleItem[]) => void; tiles?: boolean; logos?: boolean }) {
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
      <TextField label={logos ? `نام برند ${index + 1}` : `عنوان آیتم ${index + 1}`} value={item.title} onChange={e => update(index, { title: e.target.value })} />
      <TextField label={`لینک آیتم ${index + 1}`} dir="ltr" value={item.link} onChange={e => update(index, { link: e.target.value })} />
      {tiles && <TextField select label={`آیکن آیتم ${index + 1}`} value={item.icon ?? ""}
        onChange={e => update(index, { icon: e.target.value || undefined })}>
        {Object.entries({ "": "فقط تصویر بارگذاری‌شده", mobile:"موبایل", earbuds:"هدفون", "power-bank":"لوازم جانبی",
          smartwatch:"ساعت هوشمند", storage:"حافظه", jewelry:"طلا و جواهر", bag:"خرید", search:"جست‌وجو" }).map(([id,label]) =>
          <MenuItem key={id} value={id}>{label}</MenuItem>)}
      </TextField>}
      <SectionMediaField title={logos ? "تصویر لوگو" : "تصویر یا آیکن"} id={item.asset_id} slot={`circle-${index}`} upload={canUpload ? upload : undefined} />
      {tiles && item.asset_id && <Button onClick={() => update(index, { asset_id: "" })}>حذف تصویر بارگذاری‌شده</Button>}
      <PaletteFields title="ظاهر این آیتم" value={item.appearance} onChange={appearance => update(index, { appearance })} />
      <Stack direction="row">
        <Button aria-label={`انتقال آیتم ${index + 1} به بالا`} disabled={index === 0} onClick={() => move(index, -1)}>بالا</Button>
        <Button aria-label={`انتقال آیتم ${index + 1} به پایین`} disabled={index === items.length - 1} onClick={() => move(index, 1)}>پایین</Button>
        <Button aria-label={`حذف آیتم ${index + 1}`} onClick={() => onChange(items.filter((_, i) => i !== index))}>حذف</Button>
      </Stack>
    </Stack>)}
    <Button onClick={() => onChange([...items, { title: "", link: "", asset_id: "" }])}>افزودن آیتم</Button>
  </>;
}

function SectionMediaField({ title, id, slot, upload, lazy = false }: { title: string; id: string; slot: MediaSlot; upload?: UploadMedia; lazy?: boolean }) {
  const { authToken } = useWorkspace();
  const mediaEndpoint = useContext(MediaEndpoint);
  const [preview, setPreview] = useState("");
  const [nearViewport, setNearViewport] = useState(false);
  const field = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!lazy || nearViewport || !id || !field.current) return;
    const observer = new IntersectionObserver(([entry]) => {
      if (entry.isIntersecting) setNearViewport(true);
    }, { rootMargin: "160px" });
    observer.observe(field.current);
    return () => observer.disconnect();
  }, [id, lazy, nearViewport]);
  useEffect(() => {
    setPreview("");
    if (!id || !authToken || (lazy && !nearViewport)) return;
    let active = true;
    let url = "";
    void (mediaEndpoint ? loadVitrineAsset(mediaEndpoint, authToken, id) : api.bannerAsset(authToken, id)).then(blob => {
      if (!active) return;
      url = URL.createObjectURL(blob);
      setPreview(url);
    }).catch(() => undefined);
    return () => {
      active = false;
      if (url) URL.revokeObjectURL(url);
    };
  }, [authToken, id, lazy, nearViewport, mediaEndpoint]);
  return <Stack ref={field} direction="row" spacing={2} alignItems="center">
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
      <MenuItem value="seller">از نشانی فروشنده</MenuItem>
      <MenuItem value="manual">انتخاب دستی</MenuItem>
    </TextField>
    {value.mode === "category" ? (
      <TextField select label="دسته‌بندی" value={value.category_id ?? ""} onChange={e => onChange({ ...value, category_id: e.target.value })}>
        <MenuItem value="">انتخاب دسته‌بندی</MenuItem>
        {(state.categories ?? []).filter(category => category.published && !category.archived).map(category =>
          <MenuItem value={category.id} key={category.id}>{category.name}</MenuItem>)}
      </TextField>
    ) : value.mode === "manual" && <>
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
          <Button aria-label={`حذف ${names.get(id) ?? id}`} onClick={() => {
            const product_styles = { ...value.product_styles };
            delete product_styles[id];
            onChange({ ...value, product_styles, product_ids: selected.filter(item => item !== id) });
          }}>حذف</Button>
          <PaletteFields title="ظاهر این کارت محصول" value={value.product_styles?.[id]} onChange={appearance =>
            onChange({ ...value, product_styles: { ...value.product_styles, [id]: appearance } })} />
        </li>)}
      </ol>}
    </>}
    <TextField required type="number" label="تعداد نمایش در صفحهٔ اصلی" value={value.limit || ""}
      slotProps={{ htmlInput: { min: 1, max: 100 } }} onChange={e => onChange({ ...value, limit: Number(e.target.value) })} />
    <TextField label={value.mode === "seller" ? "نشانی صفحهٔ فروشنده" : "لینک مشاهدهٔ بیشتر"} dir="ltr" value={value.more_url}
      required={value.mode === "seller"}
      helperText={value.mode === "seller" ? "برای نمونه /seller/نیلز-گجت. محصولات موجود آن فروشنده خودکار نمایش داده می‌شوند." : value.mode === "manual" ? "برای نمونه /search?section=mobile-picks" : "نشانی صفحهٔ محصولات دستهٔ انتخاب‌شده"}
      onChange={e => onChange({ ...value, more_url: e.target.value })} />
  </>;
}
