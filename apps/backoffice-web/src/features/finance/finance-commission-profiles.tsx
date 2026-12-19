import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Alert, Button, MenuItem, TextField } from "@mui/material";
import { apiRequest } from "../../shared/api";
import { DataTable } from "../../shared/components";
import { dateTime, number } from "../../shared/format";
import { useWorkspace } from "../../shared/workspace";
import { FinanceForm, type FinanceEditor, localStart, tehranToday, validMoney } from "./finance-form";

type Choice = { id: string; name: string };
type Item = Choice & { active: boolean; basis: "sale" | "fee" };
type Rate = { item_id: string; category_id?: string; rate_bps: number; name: string; basis: string };
type Profile = { id: string; store_id: string; version: number; valid_from: string; valid_to?: string; rates: Rate[] };
const prefix = "/backoffice/finance/";

export function FinanceCommissionProfiles({ stores, categories }: { stores: Choice[]; categories: Choice[] }) {
  const { authToken, can } = useWorkspace();
  const write = can("finance.record", "finance");
  const [store, setStore] = useState("");
  const [category, setCategory] = useState("");
  const [editor, setEditor] = useState<FinanceEditor>();
  const query = useQuery({ queryKey: ["finance-profiles", authToken], queryFn: () => apiRequest<{ items?: Item[]; profiles?: Profile[] }>(prefix + "commission-profiles", authToken) });
  const items = query.data?.items ?? [];
  const profiles = query.data?.profiles ?? [];
  function itemEditor(item?: Item) {
    setEditor({ title: item ? "ویرایش نوع آیتم" : "نوع آیتم کمیسیون",
      initial: { name: item?.name ?? "", basis: item?.basis ?? "sale", active: String(item?.active ?? true) },
      fields: [
        { key: "name", label: "عنوان", required: true },
        { key: "basis", label: "پایهٔ نرخ", options: [{ value: "sale", label: "مبلغ فروش پس از تخفیف" }, { value: "fee", label: "جمع کارمزدهای مبتنی بر فروش" }] },
        { key: "active", label: "فعال", kind: "boolean" },
      ],
      submit: async values => {
        await apiRequest(prefix + "commission-items", authToken, { id: item?.id, name: values.name, basis: values.basis, active: values.active === "true" });
        await query.refetch();
      } });
  }
  function profileEditor() {
    const current = profiles.find(row => row.store_id === store && !row.valid_to);
    const active = items.filter(item => item.active);
    const keep = (current?.rates ?? []).filter(rate => (rate.category_id ?? "") !== category && active.some(item => item.id === rate.item_id));
    const initial: Record<string, string> = { valid_from: current ? "" : tehranToday() };
    (current?.rates ?? []).forEach(rate => {
      if ((rate.category_id ?? "") === category) initial[rate.item_id] = String(rate.rate_bps);
    });
    setEditor({ title: "نسخهٔ پروفایل " + (stores.find(item => item.id === store)?.name ?? store), initial,
      fields: [
        { key: "valid_from", label: "شروع اعتبار", kind: "date", required: true },
        ...active.map(item => ({ key: item.id, label: item.name, kind: "number" as const, helper: "واحد ۰٫۰۱٪. فیلد خالی یعنی این نرخ تعریف نشده است." })),
      ],
      submit: async v => {
        const updated = active.filter(item => !!v[item.id]?.trim()).map(item => ({ item_id: item.id, category_id: category, rate_bps: validMoney(v[item.id]) }));
        await apiRequest(prefix + "commission-profiles", authToken, { store_id: store, previous_version: current?.version ?? 0, valid_from: localStart(v.valid_from), rates: [...keep, ...updated] });
        await query.refetch();
      } });
  }
  return <>
    {query.isError && <Alert severity="error">{query.error.message}</Alert>}
    <DataTable rows={items} loading={query.isPending} refresh={() => query.refetch()} showExport={false}
      actions={write && <Button onClick={() => itemEditor()}>نوع آیتم جدید</Button>} columns={[
      { title: "آیتم", render: row => row.name }, { title: "پایه", render: row => row.basis === "sale" ? "فروش" : "کارمزد" },
      { title: "وضعیت", render: row => row.active ? "فعال" : "غیرفعال" }, { title: "ویرایش", render: row => write && <Button onClick={() => itemEditor(row)}>ویرایش</Button> },
    ]} />
    <DataTable rows={profiles.filter(profile => !store || profile.store_id === store)} showExport={false}
      filters={<div className="work-filter-bar">
        <TextField select label="فروشگاه" value={store} onChange={event => setStore(event.target.value)}><MenuItem value="">همهٔ فروشگاه‌ها</MenuItem>{stores.map(item => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}</TextField>
        <TextField select label="دامنهٔ نرخ جدید" value={category} onChange={event => setCategory(event.target.value)}><MenuItem value="">پیش‌فرض فروشگاه</MenuItem>{categories.map(item => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}</TextField>
      </div>}
      actions={write && store && items.some(item => item.active) && <Button onClick={profileEditor}>نسخهٔ جدید پروفایل</Button>}
      rowDetails={row => <ul>{row.rates.map(rate => <li key={rate.item_id + ":" + rate.category_id}>{rate.name} · {categories.find(item => item.id === rate.category_id)?.name ?? "پیش‌فرض"} · {number(rate.rate_bps / 100)}٪</li>)}</ul>}
      columns={[
        { title: "فروشگاه", render: row => stores.find(item => item.id === row.store_id)?.name ?? row.store_id },
        { title: "نسخه", render: row => number(row.version) }, { title: "شروع اعتبار", render: row => dateTime(row.valid_from) },
        { title: "پایان", render: row => row.valid_to ? dateTime(row.valid_to) : "—" },
      ]} />
    {editor && <FinanceForm editor={editor} close={() => setEditor(undefined)} />}
  </>;
}
