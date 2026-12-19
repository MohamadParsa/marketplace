import { HomeContentNav } from "./home-content-nav";
import { Alert, Box, Button, Chip, Stack } from "@mui/material";
import { useState, type DragEvent } from "react";
import { PageHeader } from "../../shared/components";
import { useWorkspace } from "../../shared/workspace";
import { apiRequest } from "../../shared/api";
import { sectionKinds, useHomeSections } from "./home-sections-page";

type LayoutDraft = { version: number; order: string[] };

export function HomeLayoutPage({vitrineEndpoint, embedded}: {vitrineEndpoint?: string; embedded?: boolean} = {}) {
  const { execute, authToken } = useWorkspace();
  const query = useHomeSections(vitrineEndpoint);
  const [draft, setDraft] = useState<LayoutDraft>();
  const [dragged, setDragged] = useState<string>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState(false);
  const list = query.data;
  const order = draft?.order ?? list?.order ?? [];
  const editable = Boolean(list?.can_publish) && !busy;
  const version = draft?.version ?? list?.layout_version ?? 0;
  const rows = new Map(list?.items.map(section => [section.id, section]));
  const available = (list?.items ?? []).filter(row => !order.includes(row.id));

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
    update(next);
  }
  function move(index: number, step: number) {
    const next = [...order];
    [next[index], next[index + step]] = [next[index + step], next[index]];
    update(next);
  }
  function drop(event: DragEvent, before?: string, remove = false) {
    event.preventDefault();
    event.stopPropagation();
    if (!editable || !dragged) return;
    if (remove) {
      if (order.includes(dragged)) update(order.filter(id => id !== dragged));
    } else {
      insert(dragged, before);
    }
    setDragged(undefined);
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
    return <Box component="li" key={id} draggable={editable} onDragStart={event => {
      event.dataTransfer.setData("text/plain", id);
      event.dataTransfer.effectAllowed = "move";
      setDragged(id);
    }} onDragEnd={() => setDragged(undefined)} onDragOver={index === undefined ? undefined : event => event.preventDefault()}
      onDrop={index === undefined ? undefined : event => drop(event, id)}
      sx={{ p: 1.5, border: "1px solid", borderColor: "divider", borderRadius: 2, cursor: editable ? "grab" : "default" }}>
      <Stack direction="row" gap={1} alignItems="center" flexWrap="wrap">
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
    {list && <Box sx={{ display: "grid", gap: 2, gridTemplateColumns: { xs: "1fr", md: "repeat(2, minmax(0, 1fr))" } }}>
      <section className="panel home-layout-zone" onDragOver={event => event.preventDefault()} onDrop={event => drop(event, undefined, true)}>
        <h2>سکشن‌های در دسترس</h2>
        {available.length ? <Stack component="ul" gap={1} sx={{ listStyle: "none", p: 0 }}>{available.map(row => card(row.id))}</Stack> : <p>سکشنی برای افزودن وجود ندارد.</p>}
      </section>
      <section className="panel home-layout-zone" data-zone="chosen" onDragOver={event => event.preventDefault()} onDrop={event => drop(event)}>
        <h2>چینش صفحهٔ اصلی</h2>
        {order.length ? <Stack component="ol" gap={1} sx={{ listStyle: "none", p: 0 }}>{order.map(card)}</Stack> : <p>سکشنی در چینش نیست.</p>}
      </section>
    </Box>}
  </>;
}
