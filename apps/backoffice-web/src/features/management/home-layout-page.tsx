import { HomeContentNav } from "./home-content-nav";
import { Alert, Box, Button, Chip, Stack, TextField } from "@mui/material";
import DragIndicatorRounded from "@mui/icons-material/DragIndicatorRounded";
import { useState } from "react";
import { previewSortRows, useSmoothSort } from "../../shared/smooth-sort";
import { PageHeader } from "../../shared/components";
import { useWorkspace } from "../../shared/workspace";
import { apiRequest } from "../../shared/api";
import { sectionKinds, useHomeSections } from "./home-sections-page";

type LayoutDraft = { version: number; order: string[] };
type Zone = "available" | "chosen";
const searchText = (text: string) => text.replace(/[يى]/g, "ی").replace(/ك/g, "ک").replace(/\u200c/g, " ").trim().toLowerCase();

export function HomeLayoutPage({vitrineEndpoint, embedded}: {vitrineEndpoint?: string; embedded?: boolean} = {}) {
  const { execute, authToken } = useWorkspace();
  const query = useHomeSections(vitrineEndpoint);
  const [draft, setDraft] = useState<LayoutDraft>();
  const [announcement, setAnnouncement] = useState("");
  const [search, setSearch] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState(false);
  const list = query.data;
  const order = draft?.order ?? list?.order ?? [];
  const editable = Boolean(list?.can_publish) && !busy;
  const version = draft?.version ?? list?.layout_version ?? 0;
  const rows = new Map(list?.items.map(section => [section.id, section]));
  const available = (list?.items ?? []).filter(row => !order.includes(row.id));
  const visibleAvailable = available.filter(row => {
    const config = row.published ?? row.draft;
    return searchText(`${config.title} ${sectionKinds[config.kind]}`).includes(searchText(search));
  });

  function update(order: string[]) {
    setDraft({ version, order });
    setError("");
    setSaved(false);
  }
  function insert(id: string, before?: string) {
    if (!editable || id === before || !rows.has(id)) return;
    const next = order.filter(current => current !== id);
    const position = before ? next.indexOf(before) : -1;
    next.splice(position < 0 ? next.length : position, 0, id);
    if (next.length === order.length && next.every((value, index) => value === order[index])) return;
    update(next);
  }
  function move(index: number, step: number) {
    const next = [...order];
    [next[index], next[index + step]] = [next[index + step], next[index]];
    update(next);
  }
  const sort = useSmoothSort<Zone>({
    canDrop: (item, zone): zone is Zone => editable && (zone === "chosen" || (zone === "available" && item.zone === "chosen")),
    resolveTarget: ({ id }, target) => {
      if (target.zone !== "available") return target;
      const libraryOrder = list?.items.map(section => section.id) ?? [];
      const next = new Set(libraryOrder.slice(libraryOrder.indexOf(id) + 1));
      return { zone: target.zone, before: visibleAvailable.find(section => next.has(section.id))?.id };
    },
    onDrop: ({ id }, target) => {
      const row = rows.get(id);
      if (!row) return;
      const title = (row.published?.title ?? row.draft.title) || "بدون عنوان";
      if (target.zone === "available") {
        update(order.filter(item => item !== id));
        setAnnouncement(`«${title}» به سکشن‌های در دسترس برگشت.`);
      } else {
        insert(id, target.before);
        setAnnouncement(`جای «${title}» در چینش انتخاب شد.`);
      }
    },
  });
  const availablePreview = previewSortRows(visibleAvailable.map(row => row.id), "available", sort.preview, true);
  const chosenPreview = previewSortRows(order, "chosen", sort.preview, true);

  async function save() {
    if (!editable) return;
    setBusy(true);
    setError("");
    try {
      const action = { action: "home-section.layout", version, home_order: order };
      if(vitrineEndpoint)await apiRequest<void>(vitrineEndpoint+"/sections", authToken, action);
      else await execute(action);
      await query.refetch();
      setDraft(undefined);
      setSaved(true);
    } catch (e) {
      setError(e instanceof Error ? e.message : "ذخیرهٔ چینش انجام نشد.");
    } finally {
      setBusy(false);
    }
  }

  function card(id: string, index?: number) {
    const row = rows.get(id);
    if (!row) return null;
    const title = (row.published?.title ?? row.draft.title) || "بدون عنوان";
    return <Box component="li" key={id} className="home-layout-card" data-sort-item={id} sx={{ p: 1.25, border: "1px solid", borderColor: "divider", borderRadius: 2 }}>
      <Stack direction="row" gap={1} alignItems="center" flexWrap="wrap">
        {editable && <span className="home-layout-grip" title={`کشیدن ${title}`}
          onPointerDown={event => sort.start(event, { id, zone: index === undefined ? "available" : "chosen" })}
          aria-hidden="true"><DragIndicatorRounded fontSize="small" /></span>}
        {index !== undefined && <span className="home-layout-position" aria-label="اولویت نمایش">{(index + 1).toLocaleString("fa-IR")}</span>}
        <strong>{title}</strong>
        <Chip size="small" label={row.published ? "منتشرشده" : "پیش‌نویس"} />
        <span>{sectionKinds[row.published?.kind ?? row.draft.kind]}</span>
      </Stack>
      {index === undefined ? <Button disabled={!editable} onClick={() => insert(id)}>افزودن به چینش</Button> : <>
        <Button aria-label={`انتقال ${title} به بالا`} disabled={!editable || index === 0} onClick={() => move(index, -1)}>بالا</Button>
        <Button aria-label={`انتقال ${title} به پایین`} disabled={!editable || index === order.length - 1} onClick={() => move(index, 1)}>پایین</Button>
        <Button disabled={!editable} onClick={() => update(order.filter(item => item !== id))}>حذف از چینش</Button>
      </>}
    </Box>;
  }

  const placeholder = <li key="placeholder" aria-hidden="true" data-sort-placeholder
    style={{ height: sort.preview?.height }} />;

  return <>
    {embedded ? <div className="work-queue-toolbar">
      <p>سکشن‌های منتشرشده به ترتیب ستون «چینش صفحهٔ اصلی» نمایش داده می‌شوند.</p>
      <Button variant="contained" disabled={!editable || (!draft && version > 0)} onClick={() => void save()}>ذخیرهٔ چینش</Button>
    </div> : <PageHeader title="چینش صفحهٔ اصلی" areaNavigation={false} description="سکشن‌های منتشرشده طبق ترتیب ستون «چینش صفحهٔ اصلی» دیده می‌شوند."
      action={<Button variant="contained" disabled={!editable || (!draft && version > 0)} onClick={() => void save()}>ذخیرهٔ چینش</Button>} />}
    {!embedded && <div className="work-queue"><HomeContentNav current="layout"/></div>}
    {query.isPending && <p role="status">در حال دریافت سکشن‌ها…</p>}
    {query.isError && <Alert severity="error" action={<Button onClick={() => void query.refetch()}>تلاش مجدد</Button>}>دریافت چینش انجام نشد.</Alert>}
    {error && <Alert severity="error" action={<Button onClick={async () => {
      const latest = await query.refetch();
      if (latest.isSuccess && latest.data) {
        setDraft(current => current && ({ version: latest.data.layout_version, order: current.order }));
        setError("");
      }
    }}>بازخوانی نسخه و حفظ تغییرات</Button>}>{error}</Alert>}
    {saved && <Alert severity="success">چینش ذخیره شد.</Alert>}
    {editable && <p className="home-layout-hint">دستگیرهٔ کنار نام سکشن را بکشید. کارت‌ها هنگام حرکت جا باز می‌کنند تا جای رها کردن مشخص شود. برای اعمال ترتیب، «ذخیرهٔ چینش» را بزنید.</p>}
    <span className="home-layout-announcement" role="status">{announcement}</span>
    {list && <Box ref={sort.root} {...sort.pointerEvents} sx={{ display: "grid", gap: 2, gridTemplateColumns: { xs: "1fr", md: "repeat(2, minmax(0, 1fr))" } }}>
      <section className="panel home-layout-zone" data-zone="available" data-sort-zone="available"
        data-drop-active={sort.preview?.target?.zone === "available" || undefined}>
        <h2>سکشن‌های در دسترس</h2>
        {available.length > 0 && <TextField size="small" fullWidth label="جست‌وجوی عنوان یا نوع سکشن" value={search} onChange={event => setSearch(event.target.value)} />}
        {!availablePreview.length && <p>{available.length ? "سکشنی با این جست‌وجو پیدا نشد." : "سکشنی برای افزودن وجود ندارد."}</p>}
        <Stack component="ul" data-sort-list gap={1} sx={{ listStyle: "none", p: 0 }}>
          {availablePreview.map(id => id ? card(id) : placeholder)}
        </Stack>
      </section>
      <section className="panel home-layout-zone" data-zone="chosen" data-sort-zone="chosen"
        data-drop-active={sort.preview?.target?.zone === "chosen" || undefined}>
        <h2>چینش صفحهٔ اصلی</h2>
        {!chosenPreview.length && <p>سکشنی در چینش نیست. برای افزودن، سکشن را اینجا رها کنید.</p>}
        <Stack component="ol" data-sort-list gap={1} sx={{ listStyle: "none", p: 0, m: 0 }}>
          {chosenPreview.map((id, index) => id ? card(id, index) : placeholder)}
        </Stack>
      </section>
    </Box>}
  </>;
}
