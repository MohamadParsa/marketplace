import { GuidedFormTitle } from "../../shared/section-help";
import { SectionHelp } from "../../shared/section-help";
import { TaskSteps } from "../../shared/task-steps";
import { CreateButton } from "../../shared/create-button";
import { ChoiceField, MultiChoiceField } from "../../shared/option-select";
import { WorkMenu, WorkNavigation } from "../../shared/workspace-layout";
import { OptionSelect } from "../../shared/option-select";
import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import {
  Alert,
  Button,
  Checkbox,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControlLabel,
  LinearProgress,
  TextField,
} from "@mui/material";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useWorkspace } from "../../shared/workspace";
import { ApiError } from "../../shared/api";
import { DataTable, PageHeader, Status } from "../../shared/components";
import { CategoryTree, categoryPath } from "../management/category-tree";
import { WeeklyScheduleEditor, scheduleError } from "./weekly-schedule-editor";
import { StoreShippingPanel } from "./store-shipping-page";
import type {
  Shipping,
  Province,
} from "../../../../../packages/commerce-client/types";

export type Method = Shipping & {
  version: number;
  unresolved_cities?: string[];
};
type Directory = {
  rows: Method[];
  total: number;
  page: number;
  size: number;
  can_write: boolean;
  geography: Province[];
};
type Filters = {
  query: string;
  active: string;
  collection_mode: string;
  delivery_mode: string;
  category_id: string;
  city_id: string;
};
export class MethodError extends ApiError {
  constructor(
    status: number,
    code?: string,
    public fields: Record<string, string> = {},
  ) {
    super(status, code);
  }
}
const defaults: Filters = {
  query: "",
  active: "",
  collection_mode: "",
  delivery_mode: "",
  category_id: "",
  city_id: "",
};
const blank = (): Method => ({
  id: "ship-" + crypto.randomUUID(),
  version: 0,
  name: "",
  active: false,
  all_cities: true,
  cities: [],
  city_ids: [],
  store_ids: [],
  fee_toman: "0",
  min_days: 0,
  max_days: 0,
  day_basis: "working",
  collection_mode: "prepaid",
  dispatch_identifier: "",
  delivery_mode: "range",
  category_mode: "all",
  allowed_categories: [],
  denied_categories: [],
});

export function ShippingMethodsPage() {
  const { authToken, state, can } = useWorkspace();
  const client = useQueryClient();
  const [filter, setFilter] = useState<Filters>(defaults),
    [page, setPage] = useState(0),
    [size, setSize] = useState(20),
    [notice, setNotice] = useState("");
  const [params, setParams] = useSearchParams();
  const [newMethod, setNewMethod] = useState(blank);
  const create = params.get("mode") === "create";
  const methodID = params.get("edit") ?? "";
  const storesTab = params.get("tab") === "stores";
  const [search, setSearch] = useState("");
  useEffect(() => {
    const timer = window.setTimeout(() => {
      setFilter(current => current.query === search ? current : { ...current, query: search });
      setPage(0);
    }, 350);
    return () => window.clearTimeout(timer);
  }, [search]);
  const [storeMethod, setStoreMethod] = useState<Method>();
  const [storeBusy, setStoreBusy] = useState(false);
  const root =
    (import.meta.env.VITE_API_BASE_URL ?? "") + "/backoffice/shipping/methods";
  async function request<T>(
    path: string,
    method = "GET",
    body?: unknown,
    key?: string,
    signal?: AbortSignal,
  ): Promise<T> {
    const response = await fetch(root + path, {
      method,
      cache: "no-store",
      signal,
      headers: {
        Authorization: `Bearer ${authToken}`,
        ...(body ? { "Content-Type": "application/json" } : {}),
        ...(key ? { "Idempotency-Key": key } : {}),
      },
      body: body ? JSON.stringify(body) : undefined,
    });
    if (!response.ok) {
      const error = await response.json().catch(() => null);
      throw new MethodError(response.status, error?.code, error?.fields);
    }
    return response.json();
  }
  const query = useQuery({
    queryKey: ["shipping-methods", authToken, filter, page, size],
    queryFn: ({ signal }) =>
      request<Directory>(
        "?" +
          new URLSearchParams({
            ...filter,
            page: String(page),
            size: String(size),
          }),
        "GET", undefined, undefined, signal,
      ),
  });

  const directory = query.data;
  const editQuery = useQuery({
    queryKey: ["shipping-method-editor", authToken, methodID],
    enabled: !!methodID && !create,
    queryFn: ({ signal }) => request<Directory>("?" + new URLSearchParams({ query: methodID, size: "100" }), "GET", undefined, undefined, signal),
    staleTime: 0,
    gcTime: 0,
  });
  const selected = create ? newMethod : editQuery.data?.rows.find(row => row.id === methodID);
  const editorDirectory = create ? directory : editQuery.data;
  const cities = (directory?.geography ?? []).flatMap(p => p.cities.map(c => ({ id: c.id, name: c.name })));
  const change = (patch: Partial<Filters>) => {
    setFilter(current => ({ ...current, ...patch }));
    setPage(0);
  };
  const nav = <WorkNavigation label="حمل و پوشش" items={[
    { to: "/shipping", label: "روش‌های ارسال", current: !storesTab },
    ...(can("stores.shipping.read", "management") ? [{ to: "/shipping?tab=stores", label: "تنظیمات فروشگاه", current: storesTab }] : []),
    { to: "/store-preparation", label: "ظرفیت و تقویم" },
  ]}/>;

  if (create || methodID) {
    if (selected && editorDirectory) return (
      <MethodEditor
        key={selected.id}
        initial={selected}
        create={create}
        allowed={editorDirectory.can_write}
        geography={editorDirectory.geography}
        standalone
        close={() => setParams({})}
        save={async (input, key) => {
          await request<Method>(create ? "" : "/" + encodeURIComponent(input.id), create ? "POST" : "PUT", input, key);
          await Promise.all([
            client.invalidateQueries({ queryKey: ["shipping-methods"] }),
            client.invalidateQueries({ queryKey: ["store-shipping"] }),
          ]);
          setParams({});
          setNotice("روش حمل ذخیره شد.");
        }}
        reload={async () => {
          const next = await editQuery.refetch({ throwOnError: true });
          const row = next.data?.rows.find(row => row.id === methodID);
          if (!row) throw new Error("Missing shipping method");
          return row;
        }}
      />
    );
    const loading = create ? query.isPending : editQuery.isPending;
    return <><PageHeader title="تعریف روش حمل" description="هر روش یک محدودهٔ مقصد و یک شیوهٔ دریافت هزینه دارد."
      action={<Button component={Link} to="/shipping" variant="outlined">فهرست روش‌ها</Button>} areaNavigation={false}/>
      {loading ? <LinearProgress aria-label="دریافت روش حمل"/> : <Alert severity="error">{(create ? query.error : editQuery.error) ? "دریافت روش حمل انجام نشد." : "این روش حمل پیدا نشد."}</Alert>}
    </>;
  }
  return (
    <div className="shipping-directory">
      <PageHeader title="حمل و پوشش"
        description="روش‌های سراسری، نحوهٔ ارسال هر فروشگاه و استثناها را جدا مدیریت کنید."
        areaNavigation={false}
        action={!storesTab && <CreateButton disabled={!directory?.can_write} variant="contained" onClick={() => {
          setNotice("");
          setNewMethod(blank());
          setParams({ mode: "create" });
        }}>روش ارسال جدید</CreateButton>}
      />
      {notice && <Alert severity="success">{notice}</Alert>}
      {storesTab ? <section className="work-queue" aria-label="تنظیمات ارسال فروشگاه">
        {nav}
        <div className="shipping-store-panel">
          <StoreShippingPanel allowBulk enabled={can("stores.shipping.read", "management")}/>
        </div>
      </section> : <>
      {!directory && query.isFetching && <LinearProgress aria-label="دریافت روش‌های حمل"/>}
      {query.error && <Alert severity="error" action={<Button onClick={() => void query.refetch()}>تلاش دوباره</Button>}>دریافت روش‌ها انجام نشد.</Alert>}
      {directory && (
          <DataTable
            intro={nav}
            compactToolbar
            countLabel="روش"
            loading={query.isFetching}
            empty="روشی با این فیلترها پیدا نشد."
            refresh={() => query.refetch({ throwOnError: true })}
            filters={<div className="shipping-filters">
              <form className="work-filter-bar" onSubmit={event => {
                event.preventDefault();
                change({ query: search });
              }}>
                <TextField placeholder="نام روش حمل" size="small" inputProps={{ "aria-label": "جست‌وجوی روش حمل", maxLength: 200 }} value={search} onChange={event => setSearch(event.target.value)}/>
                <ChoiceField compact label="مقصد" value={filter.city_id} clearLabel="همهٔ محدوده‌ها" options={cities} onChange={city_id => change({ city_id })}/>
                <ChoiceField compact label="وضعیت" value={filter.active} clearLabel="همهٔ وضعیت‌ها" options={[{ id: "true", name: "فعال" }, { id: "false", name: "غیرفعال" }]} onChange={active => change({ active })}/>
                <details className="work-inline-filter">
                  <summary>فیلترهای بیشتر</summary>
                  <div className="compact-editor-grid">
                    <ChoiceField label="دریافت هزینه" value={filter.collection_mode} clearLabel="همه" options={[{ id: "prepaid", name: "پیش‌کرایه" }, { id: "collect", name: "پس‌کرایه" }]} onChange={collection_mode => change({ collection_mode })}/>
                    <ChoiceField label="زمان تحویل" value={filter.delivery_mode} clearLabel="همه" options={[{ id: "range", name: "بازهٔ روز" }, { id: "slots", name: "انتخاب روز و ساعت" }]} onChange={delivery_mode => change({ delivery_mode })}/>
                    <CategoryTree categories={state.categories ?? []} value={filter.category_id} onChange={category_id => change({ category_id })}/>
                    <Button type="button" onClick={() => {setSearch("");setFilter(defaults);setPage(0);}}>پاک‌کردن فیلترها</Button>
                  </div>
                </details>
              </form>
            </div>}
            rows={directory.rows}
            remote={{
              controls: {
                page: directory.page,
                pages: Math.max(1, Math.ceil(directory.total / directory.size)),
                size: directory.size,
                total: directory.total,
                setPage,
                setSize: (value) => {
                  setSize(value);
                  setPage(0);
                },
              },
              filterKey: JSON.stringify(filter),
              exportRows: async (ids, signal) => {
                const records: Method[] = [];
                for (let current = 0; ; current++) {
                  const result = await request<Directory>(
                    "?" +
                      new URLSearchParams({
                        ...filter,
                        page: String(current),
                        size: "100",
                      }),
                    "GET",
                    undefined,
                    undefined,
                    signal,
                  );
                  records.push(...result.rows);
                  if (records.length >= result.total || !result.rows.length)
                    break;
                }
                return ids
                  ? records.filter((row) => ids.includes(row.id))
                  : records;
              },
            }}

            columns={[
              { title: "روش", render: row => <b>{row.name}</b>, exportValue: row => row.name },
              { title: "محدودهٔ مقصد", render: row => <>
                {destination(row, directory.geography)}
                {!!row.unresolved_cities?.length && <small>بعضی نام‌های شهر نیاز به اصلاح دارند.</small>}
              </>, exportValue: row => destination(row, directory.geography) },
              { title: "هزینهٔ مشتری", render: charge },
              { title: "وضعیت", render: row => <Status value={row.active ? "success" : "inactive"} text={row.active ? "فعال" : "غیرفعال"}/>, exportValue: row => row.active ? "فعال" : "غیرفعال" },
              { title: "عملیات", render: row => <div className="work-row-actions">
                <Button component={Link} to={"/shipping?" + new URLSearchParams({ edit: row.id })} size="small" variant="outlined">{directory.can_write ? "ویرایش" : "مشاهده"}</Button>
                {can("stores.shipping.read", "management") && <WorkMenu label={"سایر عملیات " + row.name} items={[{ label: "تنظیم فروشگاه‌ها", run: () => setStoreMethod(row) }]}/>}
              </div> },
            ]}
          />
      )}
      </>}
      {storeMethod && (
        <Dialog
          open
          fullWidth
          maxWidth="xl"
          onClose={() => !storeBusy && setStoreMethod(undefined)}
        >
          <GuidedFormTitle section="shipping-stores">{storeMethod.name} · تنظیم فروشگاه‌ها</GuidedFormTitle>
          <DialogContent>
            <StoreShippingPanel
              key={storeMethod.id}
              methodID={storeMethod.id}
              allowBulk
              onBusyChange={setStoreBusy}
            />
          </DialogContent>
          <DialogActions>
            <Button
              disabled={storeBusy}
              onClick={() => setStoreMethod(undefined)}
            >
              بستن
            </Button>
          </DialogActions>
        </Dialog>
      )}
    </div>
  );
}


function destination(method: Method, geography: Province[]) {
  if (method.all_cities) return "همهٔ شهرهای فعال";
  const ids = method.city_ids ?? [];
  if (!ids.length) return "مقصد تعیین نشده";
  const names = geography.flatMap(p => p.cities.filter(c => ids.includes(c.id)).map(c => c.name));
  return ids.length <= 2 && names.length === ids.length ? names.join("، ") : ids.length.toLocaleString("fa-IR") + " شهر انتخاب‌شده";
}

function charge(method: Method) {
  if (method.collection_mode === "collect") return "پس‌کرایه · هنگام تحویل";
  if (method.fee_toman === "0") return "رایگان";
  return new Intl.NumberFormat("fa-IR").format(Number(method.fee_toman)) + " تومان · همراه سفارش";
}

const stepTitles = ["نام و شیوهٔ دریافت هزینه", "مقصد و دسته‌های مجاز", "زمان حمل و ظرفیت", "آنچه مشتری می‌بیند"];
const stepDescriptions = [
  "همین نام به مشتری در مرحلهٔ ارسال نشان داده می‌شود.",
  "شهرها و دسته‌هایی را که می‌توانند با این روش ارسال شوند مشخص کنید.",
  "زمان آماده‌سازی هر فروشگاه جداگانه محاسبه می‌شود.",
];

export function MethodEditor({
  initial,
  create,
  allowed,
  geography,
  close,
  save,
  reload,
  custom = false,
  scopeLabel,
  bulk = false,
  standalone = false,
}: {
  initial: Method;
  create: boolean;
  allowed: boolean;
  geography: Province[];
  close: () => void;
  save: (body: Method, key: string) => Promise<void>;
  reload: () => Promise<Method>;
  custom?: boolean;
  scopeLabel?: string;
  bulk?: boolean;
  standalone?: boolean;
}) {
  const { state } = useWorkspace();
  const categories = state.categories ?? [];
  const [draft, setDraft] = useState(initial),
    [key, setKey] = useState(crypto.randomUUID()),
    [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [fields, setFields] = useState<Record<string, string>>({}),
    [stale, setStale] = useState(false),
    [category, setCategory] = useState(""),
    [citySearch, setCitySearch] = useState("");
  const [batchConfirmed, setBatchConfirmed] = useState(false);
  const [step, setStep] = useState(0);
  const wizard = standalone || (create && !custom && allowed);
  function patch(value: Partial<Method>) {
    setDraft({ ...draft, ...value });
    setKey(crypto.randomUUID());
    setFields({});
  }
  const dayValid =
    Number.isInteger(draft.min_days) &&
    Number.isInteger(draft.max_days) &&
    draft.min_days >= 0 &&
    draft.max_days >= draft.min_days &&
    draft.max_days <= 60;
  const capacityValid =
    draft.daily_capacity != null &&
    Number.isInteger(draft.daily_capacity) &&
    draft.daily_capacity >= 0 &&
    draft.daily_capacity <= 1000000;
  const valid =
    ["tracking","delivery","none"].includes(draft.dispatch_identifier??"") &&
    (draft.delivery_mode !== "slots" || !scheduleError(draft.schedule)) &&
    (!bulk || batchConfirmed) &&
    !!draft.name.trim() &&
    dayValid &&
    capacityValid &&
    (!draft.active || draft.all_cities || !!draft.city_ids?.length) &&
    (!draft.active ||
      draft.category_mode !== "selected" ||
      !!draft.allowed_categories?.length);
  async function submit() {
    if (!valid || busy || !allowed || stale) return;
    setBusy(true);
    setError("");
    setFields({});
    try {
      const { unresolved_cities: _legacy, ...input } = draft;
      await save(
        {
          ...input,
          cities: [],
          city_ids: draft.all_cities ? [] : draft.city_ids,
        },
        key,
      );
    } catch (error) {
      if (error instanceof MethodError) {
        setFields(error.fields);
        setStale(error.status === 409);
        setError(
          error.status === 409
            ? "نسخهٔ روش تغییر کرده؛ پیش‌نویس حفظ شده است. نسخهٔ تازه را دریافت کنید."
            : Object.values(error.fields).join(" ") || error.message,
        );
      } else
        setError("ذخیره انجام نشد؛ پیش‌نویس حفظ شده است. دوباره تلاش کنید.");
    } finally {
      setBusy(false);
    }
  }
  const list = (field: "allowed_categories" | "denied_categories") => (
    <MultiChoiceField
      label={
        field === "allowed_categories" ? "دسته‌های مجاز" : "دسته‌های ممنوع"
      }
      value={draft[field] ?? []}
      options={categories.map((c) => ({
        id: c.id,
        name: categoryPath(categories, c.id),
      }))}
      disabled={busy || !allowed}
      onChange={(ids) => patch({ [field]: ids })}
    />
  );
  const title = custom ? "پیش‌نویس اختصاصی " + draft.name : create ? "تعریف روش حمل" : "ویرایش روش حمل";
  const content = <>
        {wizard && <TaskSteps labels={["روش و هزینه", "پوشش", "زمان و ظرفیت", "بازبینی"]} current={step} onStep={setStep} busy={busy} />}
        {wizard && <div className="work-step-heading"><h2>{stepTitles[step]}</h2>{stepDescriptions[step] && <p>{stepDescriptions[step]}</p>}</div>}
        {custom && (
          <Alert severity="info">
            نوع دریافت هزینه از روش عمومی ارث می‌رسد و فقط‌خواندنی است. پوشش
            شهر/دسته فقط می‌تواند محدودتر شود. ذخیره، پیش‌نویس می‌سازد؛ انتشار
            پس از ارسال و تأیید پلتفرم است. {scopeLabel}
          </Alert>
        )}
        {bulk && (
          <FormControlLabel
            label="ساخت پیش‌نویس برای همهٔ فروشگاه‌های نمایش‌داده‌شده را تأیید می‌کنم"
            control={
              <Checkbox
                checked={batchConfirmed}
                onChange={(e) => setBatchConfirmed(e.target.checked)}
                disabled={busy}
              />
            }
          />
        )}
        {!allowed && (
          <Alert severity="info">فقط مشاهده؛ دسترسی ویرایش ندارید.</Alert>
        )}
        {error && <Alert severity="error">{error}</Alert>}
        {stale && (
          <Button
            disabled={busy}
            onClick={() => {
              setBusy(true);
              void reload()
                .then((next) => {
                  setDraft(next);
                  setKey(crypto.randomUUID());
                  setStale(false);
                  setError("");
                  setFields({});
                })
                .catch(() =>
                  setError(
                    "دریافت نسخهٔ تازه انجام نشد؛ پیش‌نویس حفظ شده است.",
                  ),
                )
                .finally(() => setBusy(false));
            }}
          >
            دریافت نسخهٔ تازه (حذف پیش‌نویس)
          </Button>
        )}
        {!!draft.unresolved_cities?.length && (
          <Alert severity="warning">
            نام‌های شهر قدیمی به شناسه یکتا نگاشت نشدند:{" "}
            {draft.unresolved_cities.join("، ")}. پوشش را از فهرست شهرها دوباره
            انتخاب کنید.
          </Alert>
        )}
        {busy && <LinearProgress aria-label="ثبت روش حمل" />}
        <fieldset disabled={busy || !allowed} className={"compact-editor-stack shipping-editor-sections" + (standalone ? " shipping-editor-standalone" : "")} data-stage={wizard ? step : undefined}>
          <details open data-part="0" className="compact-editor-box"><summary>مشخصات و نوع رهگیری</summary>
          <div className="compact-editor-grid editor-section-body"><TextField size="small"
            fullWidth
            label="نام روش حمل"
            disabled={custom}
            value={draft.name}
            error={!!fields.name}
            helperText={fields.name}
            onChange={(event) => patch({ name: event.target.value })}
          />
          <ChoiceField
            label="شناسه لازم هنگام ارسال"
              required
            value={draft.dispatch_identifier ?? ""}
              clearLabel="انتخاب کنید"
            disabled={custom}
              error={!!fields.dispatch_identifier}
              helperText={fields.dispatch_identifier || (custom ? "از روش عمومی ارث می‌رسد؛ اگر تعیین نشده، ادمین باید روش عمومی را تکمیل کند." : "نوع کد را صریح انتخاب کنید؛ نام روش تعیین‌کننده نیست.")}
            options={[{id:"tracking",name:"کد رهگیری"},{id:"delivery",name:"کد تحویل"},{id:"none",name:"بدون کد"}]}
            onChange={value => patch({dispatch_identifier:value as Method["dispatch_identifier"]})}
          />
          {!standalone && <FormControlLabel label="فعال" control={<Checkbox disabled={custom} checked={draft.active} onChange={event => patch({ active: event.target.checked })}/>}/>}
          </div></details>
          <details open data-part="0" className="compact-editor-box"><summary>هزینهٔ ارسال</summary>
          <div className="compact-editor-grid editor-section-body"><div className="shipping-charge-options" role="group" aria-label="شیوه دریافت هزینه">
            {([
              ["collect", "پس‌کرایه", "مشتری کرایه را هنگام تحویل به حمل‌کننده می‌دهد."],
              ["prepaid", "پیش‌کرایه", "چریوا هزینه را همراه سفارش دریافت می‌کند."],
            ] as const).map(([value, name, description]) => (
              <button key={value} type="button" aria-pressed={draft.collection_mode === value} disabled={custom}
                onClick={() => patch({ collection_mode: value, fee_toman: value === "collect" ? "" : draft.fee_toman || "0" })}>
                <strong>{name}</strong><small>{description}</small>
              </button>
            ))}
          </div>
          {draft.collection_mode === "collect" ? (!standalone && (
            <Alert severity="info">
              هزینه را حمل‌کننده هنگام تحویل دریافت می‌کند؛ مبلغ آن در چریوا
              وصول نمی‌شود و این روش رایگان نیست.
            </Alert>
          )) : (
            <TextField
              label="هزینه هر مرسوله (تومان)"
              value={draft.fee_toman}
              error={!!fields.fee_toman}
              helperText={fields.fee_toman || "صفر یعنی پیش‌کرایه رایگان."}
              onChange={(event) => patch({ fee_toman: event.target.value })}
            />
          )}
          </div></details>
          <details open data-part="2" className="compact-editor-box"><summary>زمان تحویل و ظرفیت</summary><div className="compact-editor-stack editor-section-body">
          <div className="toolbar" role="group" aria-label="نوع زمان تحویل">
            <OptionSelect
              label={"نوع زمان تحویل"}
              multiple={false}
              options={(
                [
                  ["range", "بازهٔ روز"],
                  ["slots", "بازهٔ ساعت"],
                ] as const
              ).map(([value, label]) => ({
                id: String(value),
                name: String("" + label + ""),
                selected: draft.delivery_mode === value,
                disabled: false,
                onSelect: () =>
                  patch({
                    delivery_mode: value,
                    ...(value === "slots"
                      ? {
                          min_days: 0,
                          max_days: 0,
                          schedule: draft.schedule ?? { windows: [], days: [] },
                        }
                      : {}),
                  }),
              }))}
            />
          </div>
          {draft.delivery_mode === "range" ? (
            <>
              <div className="commerce-grid">
                <TextField
                  type="number"
                  label="حداقل مدت حمل"
                  value={draft.min_days}
                  inputProps={{ min: 0, max: 60 }}
                  error={!!fields.min_days || !dayValid}
                  onChange={(event) =>
                    patch({ min_days: Number(event.target.value) })
                  }
                />
                <TextField
                  type="number"
                  label="حداکثر مدت حمل"
                  value={draft.max_days}
                  inputProps={{ min: 0, max: 60 }}
                  error={!dayValid}
                  onChange={(event) =>
                    patch({ max_days: Number(event.target.value) })
                  }
                />
              </div>
              <div className="toolbar" role="group" aria-label="واحد مدت حمل">
                <OptionSelect
                  label={"واحد مدت حمل"}
                  multiple={false}
                  options={(
                    [
                      ["working", "روز کاری"],
                      ["calendar", "روز تقویمی"],
                    ] as const
                  ).map(([value, label]) => ({
                    id: String(value),
                    name: String("" + label + ""),
                    selected: draft.day_basis === value,
                    disabled: false,
                    onSelect: () => patch({ day_basis: value }),
                  }))}
                />
              </div>
            </>
          ) : (
            <>
              <div className="commerce-grid">
                <TextField
                  type="number"
                  label="حداقل فرصت حمل تا بازه (روز)"
                  value={draft.min_days}
                  inputProps={{ min: 0, max: 60 }}
                  onChange={(e) =>
                    patch({
                      min_days: Number(e.target.value),
                      max_days: Number(e.target.value),
                    })
                  }
                />
                <div
                  className="toolbar"
                  role="group"
                  aria-label="واحد فرصت حمل"
                >
                  <OptionSelect
                    label={"واحد فرصت حمل"}
                    multiple={false}
                    options={(
                      [
                        ["working", "روز کاری"],
                        ["calendar", "روز تقویمی"],
                      ] as const
                    ).map(([value, label]) => ({
                      id: String(value),
                      name: String(label),
                      selected: draft.day_basis === value,
                      disabled: false,
                      onSelect: () => patch({ day_basis: value }),
                    }))}
                  />
                </div>
              </div>
              <WeeklyScheduleEditor
                value={draft.schedule ?? { windows: [], days: [] }}
                onChange={(schedule) => patch({ schedule })}
                disabled={busy || !allowed}
                error={fields.schedule}
              />
            </>
          )}
          <TextField
            type="number"
            label="ظرفیت روزانه هر فروشگاه و روش"
            inputProps={{ min: 0, max: 1000000, step: 1 }}
            value={draft.daily_capacity ?? ""}
            error={
              !!fields.daily_capacity ||
              (draft.daily_capacity != null && !capacityValid)
            }
            helperText={
              fields.daily_capacity ||
              "هر مرسوله یک واحد؛ صفر یعنی ظرفیت بسته. مقدار را خودتان تعیین کنید."
            }
            onChange={(event) =>
              patch({
                daily_capacity:
                  event.target.value === "" ? null : Number(event.target.value),
              })
            }
          />
          </div></details>
          <details open={wizard || undefined} data-part="1" className="compact-editor-box"><summary>پوشش شهر{fields.city_ids ? " · نیاز به بررسی" : ""}</summary><div className="compact-editor-stack editor-section-body">
          <ChoiceField
            label="پوشش شهر"
            value={draft.all_cities ? "all" : "selected"}
            options={[
              { id: "all", name: "همه شهرهای فعال" },
              { id: "selected", name: "شهرهای انتخابی" },
            ]}
            onChange={(mode) =>
              patch(
                mode === "all"
                  ? { all_cities: true, city_ids: [], cities: [] }
                  : { all_cities: false },
              )
            }
          />
          {draft.all_cities ? (
            <p>شهر فعال تازه نیز خودکار پوشش داده می‌شود.</p>
          ) : (
            <MultiChoiceField
              compactSummary label="شهرهای تحت پوشش"
              value={draft.city_ids ?? []}
              options={geography.flatMap((p) =>
                p.cities.map((c) => ({
                  id: c.id,
                  name: p.name + " / " + c.name,
                })),
              )}
              disabled={busy || !allowed}
              onChange={(city_ids) => patch({ city_ids })}
            />
          )}
          {!draft.all_cities && <></>}
          </div></details>
          <details open={wizard || undefined} data-part="1" className="compact-editor-box"><summary>پوشش دسته</summary><div className="compact-editor-stack editor-section-body">
          <div className="toolbar" role="group" aria-label="حالت پوشش دسته">
            <OptionSelect
              label={"حالت پوشش دسته"}
              multiple={false}
              options={(
                [
                  ["all", "همهٔ دسته‌ها"],
                  ["selected", "فقط دسته‌های انتخابی"],
                ] as const
              ).map(([value, label]) => ({
                id: String(value),
                name: String("" + label + ""),
                selected: draft.category_mode === value,
                disabled: false,
                onSelect: () => patch({ category_mode: value }),
              }))}
            />
          </div>
          <p>زیرشاخه‌ها نیز تابع انتخاب‌اند؛ ممنوعیت بر مجازبودن مقدم است.</p>
          <CategoryTree
            categories={categories}
            value={category}
            onChange={setCategory}
            allowRoot={false}
            disabled={busy || !allowed}
          />
          <div className="toolbar">
            <CreateButton
              disabled={!category || draft.category_mode !== "selected"}
              onClick={() =>
                patch({
                  allowed_categories: Array.from(
                    new Set([...(draft.allowed_categories ?? []), category]),
                  ),
                })
              }
            >
              افزودن به مجازها
            </CreateButton>
            <CreateButton
              disabled={!category}
              onClick={() =>
                patch({
                  denied_categories: Array.from(
                    new Set([...(draft.denied_categories ?? []), category]),
                  ),
                })
              }
            >
              افزودن به ممنوع‌ها
            </CreateButton>
          </div>
          {draft.category_mode === "selected" && (
            <>
              <h4>دسته‌های مجاز</h4>
              {list("allowed_categories")}
            </>
          )}
          <h4>دسته‌های ممنوع</h4>
          {list("denied_categories")}
          </div></details>
        </fieldset>
        {wizard && step === 3 && <section className="panel wizard-review" aria-label="بازبینی روش حمل">
          <h2>{draft.name || "نام روش هنوز وارد نشده"}</h2>
          <dl>
            <div><dt>هزینهٔ مشتری</dt><dd>{draft.collection_mode === "collect" ? "پس‌کرایه؛ پرداخت به حمل‌کننده هنگام تحویل" : draft.fee_toman + " تومان؛ همراه سفارش"}</dd></div>
            <div><dt>مقصد</dt><dd>{draft.all_cities ? "همهٔ شهرهای فعال" : (draft.city_ids?.length ?? 0).toLocaleString("fa-IR") + " شهر انتخاب‌شده"}</dd></div>
            <div><dt>پوشش کالا</dt><dd>{draft.category_mode === "selected" ? "دسته‌های انتخاب‌شده" : "همهٔ دسته‌های مجاز"} · {(draft.denied_categories?.length ?? 0).toLocaleString("fa-IR")} استثنا</dd></div>
            <div><dt>زمان تحویل</dt><dd>{draft.delivery_mode === "slots" ? "انتخاب روز و ساعت" : draft.min_days.toLocaleString("fa-IR") + " تا " + draft.max_days.toLocaleString("fa-IR") + " روز"}</dd></div>
            <div><dt>وضعیت</dt><dd>{draft.active ? "فعال" : "غیرفعال"}</dd></div>
          </dl>
          {standalone && <FormControlLabel label="این روش فعال باشد" control={<Checkbox disabled={busy || !allowed} checked={draft.active} onChange={event => patch({ active: event.target.checked })}/>}/>}
          {!valid && <Alert severity="warning">برای ذخیره، نام، نوع رهگیری، پوشش مقصد و دسته، زمان و ظرفیت را کامل کنید.</Alert>}
        </section>}
      </>;
  const actions = <>
        <Button disabled={busy} onClick={close}>
          بستن
        </Button>
        {wizard && step > 0 && <Button disabled={busy} onClick={() => setStep(step - 1)}>مرحلهٔ قبل</Button>}
        {wizard && step < 3 && <Button variant="contained" disabled={busy} onClick={() => setStep(step + 1)}>مرحلهٔ بعد</Button>}
        {allowed && (!wizard || step === 3) && (
          <Button
            variant="contained"
            disabled={busy || !valid || stale}
            onClick={() => void submit()}
          >
            {custom ? "ذخیرهٔ پیش‌نویس اختصاصی" : "ذخیرهٔ روش حمل"}
          </Button>
        )}
      </>;
  const help = <SectionHelp section={custom ? "store-shipping" : "shipping-editor"} label="راهنمای تعریف روش حمل" />;
  if (standalone) return <>
    <PageHeader title={title} description="هر روش یک محدودهٔ مقصد و یک شیوهٔ دریافت هزینه دارد." areaNavigation={false}
      action={<>{help}<Button onClick={close} disabled={busy} variant="outlined">فهرست روش‌ها</Button></>}/>
    <div className="work-editor-layout">
      <section className="work-editor-main shipping-methods-page" aria-label="فرم روش ارسال">
        {content}
        <div className="work-editor-actions">{actions}</div>
      </section>
      <aside className="work-editor-preview" aria-label="پیش‌نمایش مسیر خرید">
        <h2>پیش‌نمایش مسیر خرید</h2>
        <dl>
          <div><dt>عنوان</dt><dd>{draft.name || "نام روش ارسال"}</dd></div>
          <div><dt>دریافت هزینه</dt><dd>{charge(draft)}</dd></div>
          <div><dt>مقصد</dt><dd>{destination(draft, geography)}</dd></div>
        </dl>
      </aside>
    </div>
  </>;
  return <Dialog open fullWidth maxWidth="md" onClose={() => !busy && close()}>
    <DialogTitle className="form-guide-title"><span>{title}</span>{help}</DialogTitle>
    <DialogContent className="shipping-methods-page">{content}</DialogContent>
    <DialogActions>{actions}</DialogActions>
  </Dialog>;
}
