import { LocationCityOutlined, PlaceOutlined } from "@mui/icons-material";
import { useState, type FormEvent } from "react";
import { Alert, Button, Checkbox, Dialog, DialogActions, DialogContent, FormControlLabel, TextField } from "@mui/material";
import type { Province } from "../../../../../packages/commerce-client/types";
import { Status } from "../../shared/components";
import { CreateButton } from "../../shared/create-button";
import { GuidedFormTitle } from "../../shared/section-help";
import { ChoiceField } from "../../shared/option-select";
import { PaginationControls, usePagedRows } from "../../shared/pagination";
import { WorkQueue, WorkQueueRow } from "../../shared/workspace-layout";

type City = Province["cities"][number];
type Editor = { kind: "province"; record: Province } | { kind: "city"; record: City; province: string };
const searchKey = (text: string) => text.trim().replace(/ي/g, "ی").replace(/ك/g, "ک").replace(/[\s\u200c]+/g, "");
function replaceRecord<T extends { id: string }>(rows: T[], record: T): T[] {
  return rows.some(row => row.id === record.id)
    ? rows.map(row => row.id === record.id ? record : row)
    : [...rows, record];
}

export function GeographyEditor({ value, busy, allowed, saveError, save }: {
  value: Province[];
  busy: boolean;
  allowed: boolean;
  saveError: string;
  save: (geography: Province[]) => Promise<void>;
}) {
  const [search, setSearch] = useState("");
  const [scope, setScope] = useState("all");
  const [view, setView] = useState<"cities" | "provinces">("cities");
  const [draft, setDraft] = useState<Editor>();
  const query = searchKey(search);
  const writable = allowed && !busy;
  const matches = (name: string) => searchKey(name).includes(query);
  const destinations = value.flatMap(province => province.cities.map(city => ({
    id: province.id + ":" + city.id, city, province,
  }))).filter(({ city, province }) =>
    (scope !== "active" || (city.active && province.active)) &&
    (scope !== "inactive" || !city.active || !province.active) &&
    (matches(city.name) || matches(province.name)));
  const cities = usePagedRows(destinations);
  const provinces = usePagedRows(value.filter(province => matches(province.name)));
  const results = view === "cities" ? cities.controls : provinces.controls;
  function editRecord(patch: Partial<City>) {
    setDraft(current => current && (current.kind === "province"
      ? { ...current, record: { ...current.record, ...patch } }
      : { ...current, record: { ...current.record, ...patch } }));
  }
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!draft || !writable || !draft.record.name.trim()) return;
    if (draft.kind === "province") {
      await save(replaceRecord(value, { ...draft.record, name: draft.record.name.trim() }));
    } else {
      if (!value.some(province => province.id === draft.province)) return;
      await save(value.map(province => province.id === draft.province
        ? { ...province, cities: replaceRecord(province.cities, { ...draft.record, name: draft.record.name.trim() }) }
        : province));
    }
  }

  return <>
    <WorkQueue title="مدیریت استان و شهر" navigation={<>
      <div className="dashboard-queue-heading"><h2>مقصدهای ارسال</h2></div>
      <div className="work-sibling-nav" aria-label="نوع مقصد">
        <button type="button" aria-pressed={view === "cities"} onClick={() => setView("cities")}>شهرها</button>
        <button type="button" aria-pressed={view === "provinces"} onClick={() => setView("provinces")}>استان‌ها</button>
      </div>
    </>} filters={<div className="work-filter-bar">
      <TextField size="small" label="جست‌وجوی استان یا شهر" value={search} onChange={event => setSearch(event.target.value)} />
      {view === "cities" && <ChoiceField compact label="وضعیت مقصد" value={scope} onChange={setScope}
        options={[{ id: "all", name: "همهٔ مقصدها" }, { id: "active", name: "فقط فعال" }, { id: "inactive", name: "فقط غیرفعال" }]}/>}
      {view === "cities" && !!value.length && <CreateButton disabled={!writable} onClick={() =>
        setDraft({ kind: "city", province: value[0].id, record: { id: crypto.randomUUID(), name: "", active: true } })}>افزودن شهر</CreateButton>}
      <CreateButton variant={view === "provinces" ? "contained" : "outlined"} disabled={!writable} onClick={() =>
        setDraft({ kind: "province", record: { id: crypto.randomUUID(), name: "", active: true, cities: [] } })}>افزودن استان</CreateButton>
    </div>} footer={results.total > results.size && <PaginationControls {...results}/>}
      empty={!results.total ? value.length ? "مقصدی با این فیلترها پیدا نشد." : "برای تعریف شهر، ابتدا استان را اضافه کنید." : undefined}>
      {view === "cities" ? cities.rows.map(({ id, city, province }) =>
        <WorkQueueRow key={id} icon={<PlaceOutlined/>} title={city.name} description={"استان " + province.name}
          status={<Status value={city.active && province.active ? "success" : "inactive"} text={city.active && province.active ? "فعال" : "غیرفعال"}/>}
          action={<Button variant="outlined" size="small" disabled={!writable}
            onClick={() => setDraft({ kind: "city", province: province.id, record: city })}>ویرایش شهر</Button>}/>) :
        provinces.rows.map(province =>
          <WorkQueueRow key={province.id} icon={<LocationCityOutlined/>} title={province.name}
            description={province.cities.length.toLocaleString("fa-IR") + " شهر"}
            status={<Status value={province.active ? "success" : "inactive"} text={province.active ? "فعال" : "غیرفعال"}/>}
            action={<Button variant="outlined" size="small" disabled={!writable}
              onClick={() => setDraft({ kind: "province", record: province })}>ویرایش استان</Button>}/>)}
    </WorkQueue>
    {draft && <Dialog open fullWidth maxWidth="sm" onClose={() => !busy && setDraft(undefined)}>
      <form onSubmit={submit}>
        <GuidedFormTitle section="geography">{draft.record.name ? "ویرایش " : "افزودن "}{draft.kind === "city" ? "شهر" : "استان"}</GuidedFormTitle>
        <DialogContent className="compact-editor-stack">
          {saveError && <Alert severity="error">{saveError}</Alert>}
          {draft.kind === "city" && <ChoiceField label="استان" required
            disabled={busy || value.some(province => province.cities.some(city => city.id === draft.record.id))}
            value={draft.province} options={value.map(province => ({ id: province.id, name: province.name }))}
            onChange={province => setDraft({ ...draft, province })}/>}
          <TextField label={draft.kind === "city" ? "نام شهر" : "نام استان"} required value={draft.record.name}
            disabled={busy} onChange={event => editRecord({ name: event.target.value })} inputProps={{ maxLength: 100 }}/>
          <FormControlLabel label={draft.kind === "city" ? "شهر فعال" : "استان فعال"}
            control={<Checkbox checked={draft.record.active} disabled={busy} onChange={event => editRecord({ active: event.target.checked })}/>}/>
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={() => setDraft(undefined)}>انصراف</Button>
          <Button type="submit" variant="contained" disabled={!writable || !draft.record.name.trim()}>ذخیرهٔ مقصد</Button>
        </DialogActions>
      </form>
    </Dialog>}
  </>;
}
