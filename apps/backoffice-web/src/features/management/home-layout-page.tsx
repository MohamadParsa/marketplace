import { HomeContentNav } from "./home-content-nav";
import { Alert, Box, Button, Chip, Stack, TextField } from "@mui/material";
import DragIndicatorRounded from "@mui/icons-material/DragIndicatorRounded";
import { useRef, useState, type DragEvent, type PointerEvent } from "react";
import { PageHeader } from "../../shared/components";
import { useWorkspace } from "../../shared/workspace";
import { apiRequest } from "../../shared/api";
import { sectionKinds, useHomeSections } from "./home-sections-page";

type LayoutDraft = { version: number; order: string[] };
type Zone = "available" | "chosen";
type DropTarget = { zone: Zone; before?: string };
const searchText = (text: string) => text.replace(/[يى]/g, "ی").replace(/ك/g, "ک").replace(/\u200c/g, " ").trim().toLowerCase();

export function HomeLayoutPage({vitrineEndpoint, embedded}: {vitrineEndpoint?: string; embedded?: boolean} = {}) {
  const { execute, authToken } = useWorkspace();
  const query = useHomeSections(vitrineEndpoint);
  const [draft, setDraft] = useState<LayoutDraft>();
  const [dragged, setDragged] = useState<string>();
  const [destination, setDestination] = useState<DropTarget>();
  const [announcement, setAnnouncement] = useState("");
  const [search, setSearch] = useState("");
  const activeDrag = useRef<string>();
  const layout = useRef<HTMLDivElement>(null);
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
  function startDrag(id: string) {
    activeDrag.current = id;
    setDragged(id);
    setAnnouncement("");
  }
  function endDrag() {
    activeDrag.current = undefined;
    setDragged(undefined);
    setDestination(undefined);
  }
  function locateDrop(element: Element | null, y: number): DropTarget | undefined {
    const zone = element?.closest<HTMLElement>(".home-layout-zone[data-zone]");
    if (!zone || !layout.current?.contains(zone)) return;
    if (zone.dataset.zone === "available") return { zone: "available" };
    const slot = element?.closest<HTMLElement>("[data-home-drop-before]");
    if (slot) return { zone: "chosen", before: slot.dataset.homeDropBefore || undefined };
    const row = element?.closest<HTMLElement>("[data-home-order-row]");
    if (!row) return { zone: "chosen" };
    const index = order.indexOf(row.dataset.homeOrderRow ?? "");
    if (index < 0) return { zone: "chosen" };
    const box = row.getBoundingClientRect();
    return { zone: "chosen", before: y < box.top + box.height / 2 ? order[index] : order[index + 1] };
  }
  function previewDrop(target?: DropTarget) {
    setDestination(previous => previous?.zone === target?.zone && previous?.before === target?.before ? previous : target);
  }
  function commitDrop(target?: DropTarget) {
    const id = activeDrag.current;
    endDrag();
    if (!editable || !id || !target) return;
    const row = rows.get(id);
    if (!row) return;
    const title = (row.published?.title ?? row.draft.title) || "بدون عنوان";
    if (target.zone === "available") {
      if (!order.includes(id)) return;
      update(order.filter(item => item !== id));
      setAnnouncement(`«${title}» به سکشن‌های در دسترس برگشت.`);
    } else {
      insert(id, target.before);
      setAnnouncement(`جای «${title}» در چینش انتخاب شد.`);
    }
  }
  function dragOver(event: DragEvent) {
    if (!editable || !activeDrag.current || !(event.target instanceof Element)) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = "move";
    previewDrop(locateDrop(event.target, event.clientY));
  }
  function drop(event: DragEvent) {
    if (!activeDrag.current || !(event.target instanceof Element)) return;
    event.preventDefault();
    commitDrop(locateDrop(event.target, event.clientY));
  }
  function touchStart(event: PointerEvent<HTMLElement>, id: string) {
    if (!editable || event.pointerType !== "touch" || !event.isPrimary) return;
    event.currentTarget.setPointerCapture(event.pointerId);
    startDrag(id);
  }
  function touchMove(event: PointerEvent<HTMLElement>) {
    if (event.pointerType === "touch" && activeDrag.current) {
      previewDrop(locateDrop(document.elementFromPoint(event.clientX, event.clientY), event.clientY));
    }
  }
  function touchEnd(event: PointerEvent<HTMLElement>) {
    if (event.pointerType === "touch") {
      commitDrop(locateDrop(document.elementFromPoint(event.clientX, event.clientY), event.clientY));
    }
  }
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
    return <Box component="li" key={id} className="home-layout-card" data-home-order-row={index === undefined ? undefined : id}
      data-dragging={dragged === id || undefined} sx={{ p: 1.25, border: "1px solid", borderColor: "divider", borderRadius: 2 }}>
      <Stack direction="row" gap={1} alignItems="center" flexWrap="wrap">
        {editable && <span className="home-layout-grip" title={`کشیدن ${title}`} draggable onDragStart={event => {
          event.dataTransfer.setData("text/plain", id);
          event.dataTransfer.effectAllowed = "move";
          startDrag(id);
          const item = event.currentTarget.closest(".home-layout-card");
          if (item) event.dataTransfer.setDragImage(item, 20, 20);
        }} onDragEnd={endDrag} onPointerDown={event => touchStart(event, id)}
          onPointerMove={touchMove} onPointerUp={touchEnd} onPointerCancel={endDrag}
          onLostPointerCapture={event => { if (event.pointerType === "touch" && activeDrag.current === id) endDrag(); }}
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

  function slot(before?: string) {
    return <li key={before ? `before-${before}` : "end"} aria-hidden="true" className="home-layout-drop-slot"
      data-home-drop-before={before ?? ""} data-active={destination?.zone === "chosen" && destination.before === before || undefined} />;
  }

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
    {editable && <p className="home-layout-hint">دستگیرهٔ کنار نام سکشن را بکشید و آن را در جای دلخواه رها کنید. برای اعمال ترتیب، «ذخیرهٔ چینش» را بزنید.</p>}
    <span className="home-layout-announcement" role="status">{announcement}</span>
    {list && <Box ref={layout} sx={{ display: "grid", gap: 2, gridTemplateColumns: { xs: "1fr", md: "repeat(2, minmax(0, 1fr))" } }}>
      <section className="panel home-layout-zone" data-zone="available" data-drop-active={destination?.zone === "available" || undefined}
        onDragOver={dragOver} onDrop={drop} onDragLeave={event => {
          if (!(event.relatedTarget instanceof Node) || !event.currentTarget.contains(event.relatedTarget)) previewDrop();
        }}>
        <h2>سکشن‌های در دسترس</h2>
        {available.length > 0 && <TextField size="small" fullWidth label="جست‌وجوی عنوان یا نوع سکشن" value={search} onChange={event => setSearch(event.target.value)} />}
        {visibleAvailable.length ? <Stack component="ul" gap={1} sx={{ listStyle: "none", p: 0 }}>{visibleAvailable.map(row => card(row.id))}</Stack>
          : <p>{available.length ? "سکشنی با این جست‌وجو پیدا نشد." : "سکشنی برای افزودن وجود ندارد."}</p>}
      </section>
      <section className="panel home-layout-zone" data-zone="chosen" data-drop-active={destination?.zone === "chosen" || undefined}
        onDragOver={dragOver} onDrop={drop} onDragLeave={event => {
          if (!(event.relatedTarget instanceof Node) || !event.currentTarget.contains(event.relatedTarget)) previewDrop();
        }}>
        <h2>چینش صفحهٔ اصلی</h2>
        {!order.length && <p>سکشنی در چینش نیست. برای افزودن، سکشن را اینجا رها کنید.</p>}
        <Stack component="ol" sx={{ listStyle: "none", p: 0, m: 0 }}>
          {order.flatMap((id, index) => [slot(id), card(id, index)])}
          {slot()}
        </Stack>
      </section>
    </Box>}
  </>;
}
