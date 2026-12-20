import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Alert, Button, MenuItem, TextField } from "@mui/material";
import { AddOutlined } from "@mui/icons-material";
import { apiRequest } from "../../shared/api";
import { ChoiceField } from "../../shared/option-select";
import { DataTable } from "../../shared/components";
import { dateTime, number } from "../../shared/format";
import { useWorkspace } from "../../shared/workspace";
import { FinanceForm, type FinanceEditor, localStart, tehranDate, tehranToday, validMoney } from "./finance-form";
import { FinanceTabs } from "./finance-tabs";

type Choice = { id: string; name: string; parent_id?: string };
type Item = Choice & { active: boolean; basis: "sale" | "fee" | "markup"; markup_tax_bps?: number };
type Rate = { item_id: string; category_id?: string; include_descendants?: boolean; rate_bps: number; name: string; basis: string };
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
  const currentProfile = profiles.find(row => row.store_id === store && !row.valid_to);
  const byID = new Map(categories.map(item => [item.id, item]));
  function categoryPath(id: string) {
    const path: Choice[] = [];
    let item = byID.get(id);
    while (item && !path.some(part => part.id === item?.id)) {
      path.unshift(item);
      item = item.parent_id ? byID.get(item.parent_id) : undefined;
    }
    return path;
  }
  const categoryOptions = categories.map(item => ({ id: item.id, name: categoryPath(item.id).map(part => part.name).join(" / ") }));
  const path = categoryPath(category).reverse();
  const effective = Array.from(new Set((currentProfile?.rates ?? []).map(rate => rate.item_id))).flatMap(itemID => {
    const overrides = currentProfile?.rates.filter(rate => rate.item_id === itemID) ?? [];
    const nearest = path.map((part, depth) => overrides.find(rate => rate.category_id === part.id && (depth === 0 || rate.include_descendants))).find(Boolean);
    const rate = nearest ?? overrides.find(rate => !rate.category_id);
    return rate ? [rate] : [];
  });
  const saleRate = effective.filter(rate => rate.basis === "sale").reduce((sum, rate) => sum + rate.rate_bps, 0);
  const markupRate = effective.filter(rate => rate.basis === "markup").reduce((sum, rate) => sum + rate.rate_bps, 0);
  const feeRate = effective.filter(rate => rate.basis === "fee").reduce((sum, rate) => sum + rate.rate_bps, 0);
  function itemEditor(item?: Item) {
    setEditor({ title: item ? "ویرایش نوع آیتم" : "نوع آیتم کمیسیون",
      initial: { name: item?.name ?? "", basis: item?.basis ?? "sale", markup_tax_bps: String(item?.markup_tax_bps ?? 0), active: String(item?.active ?? true) },
      fields: [
        { key: "name", label: "عنوان", required: true },
        { key: "basis", label: "پایهٔ نرخ", options: [{ value: "sale", label: "مبلغ فروش پس از تخفیف" }, { value: "fee", label: "جمع هزینه‌های مشمول" }, { value: "markup", label: "مابه‌التفاوت قیمت فروش و نقدی، پیش از مالیات" }] },
        { key: "markup_tax_bps", label: "نرخ مالیات داخل مابه‌التفاوت (واحد ۰٫۰۱٪)", kind: "number", helper: "فقط برای پایهٔ مابه‌التفاوت. برای ۱۰٪ عدد ۱۰۰۰ را وارد کنید." },
        { key: "active", label: "فعال", kind: "boolean" },
      ],
      submit: async values => {
        await apiRequest(prefix + "commission-items", authToken, { id: item?.id, name: values.name, basis: values.basis, markup_tax_bps: values.basis === "markup" ? validMoney(values.markup_tax_bps) : 0, active: values.active === "true" });
        await query.refetch();
      } });
  }
  function deleteItem(item: Item) {
    setEditor({ title: "حذف آیتم بدون استفاده · " + item.name, fields: [], submitLabel: "تأیید حذف", destructive: true,
      submit: async () => {
        await apiRequest(prefix + "commission-items/" + encodeURIComponent(item.id) + "/delete", authToken, {});
        await query.refetch();
      },
    });
  }

  function profileEditor(forStore = store) {
    const current = profiles.find(row => row.store_id === forStore && !row.valid_to);
    const edit = !!current && Date.parse(current.valid_from) > Date.now();
    const active = items.filter(item => item.active);
    const keep = (current?.rates ?? []).filter(rate => (rate.category_id ?? "") !== category && active.some(item => item.id === rate.item_id));
    const initial: Record<string, string> = {
      valid_from: current ? (edit ? tehranDate(current.valid_from) : "") : tehranToday(),
      include_descendants: String((current?.rates ?? []).some(rate => rate.category_id === category && rate.include_descendants)),
    };
    (current?.rates ?? []).forEach(rate => {
      if ((rate.category_id ?? "") === category) initial[rate.item_id] = String(rate.rate_bps);
    });
    setEditor({ title: (edit ? "ویرایش نرخ زمان‌بندی‌شدهٔ " : "نرخ کمیسیون ") + (stores.find(item => item.id === forStore)?.name ?? "فروشگاه سابق"), initial,
      fields: [
        { key: "valid_from", label: "شروع اعتبار", kind: "date", required: true, disabled: edit },
        ...(category && categories.some(item => item.parent_id === category) ? [{ key: "include_descendants", label: "این نرخ‌ها برای زیردسته‌ها هم اعمال شود", kind: "boolean" as const }] : []),
        ...active.map(item => ({ key: item.id, label: item.name, kind: "number" as const, helper: "واحد ۰٫۰۱٪. فیلد خالی یعنی این نرخ تعریف نشده است." })),
      ],
      submit: async v => {
        const updated = active.filter(item => !!v[item.id]?.trim()).map(item => ({ item_id: item.id, category_id: category, include_descendants: Boolean(category) && v.include_descendants === "true", rate_bps: validMoney(v[item.id]) }));
        await apiRequest(prefix + "commission-profiles", authToken, { store_id: forStore, previous_version: current?.version ?? 0, edit_id: edit ? current?.id : undefined,
          valid_from: edit ? current?.valid_from : localStart(v.valid_from), rates: [...keep, ...updated] });
        await query.refetch();
      } });
  }
  return <>
    {query.isError && <Alert severity="error">{query.error.message}</Alert>}
    <FinanceTabs label="کمیسیون فروشندگان" views={[
      { id: "profiles", label: "پروفایل فروشگاه‌ها", content: <>
      {currentProfile && <Alert severity="info">
        جمع نرخ روی فروش {number(saleRate / 100)}٪{markupRate > 0 && " · سهم از مابه‌التفاوت خالص " + number(markupRate / 100) + "٪"} · جمع نرخ روی هزینه‌ها {number(feeRate / 100)}٪
      </Alert>}
      <DataTable rows={profiles.filter(profile => !store || profile.store_id === store)} loading={query.isPending} refresh={() => query.refetch()} showExport={false}
        filters={<div className="work-filter-bar">
          <TextField select label="فروشگاه" value={store} onChange={event => setStore(event.target.value)}><MenuItem value="">همهٔ فروشگاه‌ها</MenuItem>{stores.map(item => <MenuItem key={item.id} value={item.id}>{item.name}</MenuItem>)}</TextField>
          <ChoiceField label="دسته‌بندی کالا" value={category} clearLabel="همهٔ دسته‌ها (نرخ پیش‌فرض فروشگاه)"
            options={categoryOptions} onChange={setCategory} />
        </div>}
        actions={write && <Button variant="contained" startIcon={<AddOutlined />} disabled={!store || !items.some(item => item.active)} onClick={() => profileEditor()}>{currentProfile ? (Date.parse(currentProfile.valid_from) > Date.now() ? "ویرایش نرخ زمان‌بندی‌شده" : "تغییر نرخ از تاریخ…") : "پروفایل جدید"}</Button>}
        rowDetails={row => <ul>{row.rates.map(rate => <li key={rate.item_id + ":" + rate.category_id}>{rate.name} · {rate.category_id ? categories.find(item => item.id === rate.category_id)?.name ?? "دستهٔ سابق" : "همهٔ دسته‌ها"}{rate.category_id && rate.include_descendants ? " و زیردسته‌ها" : ""} · {number(rate.rate_bps / 100)}٪</li>)}</ul>}
        columns={[
          { title: "فروشگاه", render: row => stores.find(item => item.id === row.store_id)?.name ?? "فروشگاه سابق" },
          { title: "نسخه", render: row => number(row.version) }, { title: "شروع اعتبار", render: row => dateTime(row.valid_from) },
          { title: "پایان", render: row => row.valid_to ? dateTime(row.valid_to) : "—" },
          { title: "عملیات", render: row => write && !row.valid_to && <Button onClick={() => profileEditor(row.store_id)}>{Date.parse(row.valid_from) > Date.now() ? "ویرایش نرخ زمان‌بندی‌شده" : "تغییر نرخ از تاریخ…"}</Button> },
        ]} />
      </> },
      { id: "items", label: "نوع آیتم‌های کمیسیون", content: <DataTable rows={items} loading={query.isPending} refresh={() => query.refetch()} showExport={false}
      actions={write && <Button variant="contained" startIcon={<AddOutlined />} onClick={() => itemEditor()}>نوع آیتم جدید</Button>} columns={[
      { title: "آیتم", render: row => row.name }, { title: "پایه", render: row => row.basis === "sale" ? "فروش" : row.basis === "markup" ? "مابه‌التفاوت پیش از مالیات" : "جمع هزینه‌ها" },
      { title: "وضعیت", render: row => row.active ? "فعال" : "غیرفعال" }, { title: "عملیات", render: row => write && <div className="work-heading-actions">
        <Button onClick={() => itemEditor(row)}>ویرایش</Button>
        {!profiles.some(profile => profile.rates.some(rate => rate.item_id === row.id)) &&
          <Button color="error" onClick={() => deleteItem(row)}>حذف آیتم بدون استفاده</Button>}
      </div> },
    ]} /> },
    ]} />
    {editor && <FinanceForm editor={editor} close={() => setEditor(undefined)} />}
  </>;
}
