import { GuidedFormTitle } from "../../shared/section-help";
import { ChoiceField } from "../../shared/option-select";
import { persianText } from "../../../../../packages/commerce-client/presentation";
import { WorkMenu } from "../../shared/workspace-layout";
import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Checkbox,
  Dialog,
  DialogContent,
  DialogActions,
  LinearProgress,
  TextField,
} from "@mui/material";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useWorkspace } from "../../shared/workspace";
import { ShippingCapacityDialog } from "./shipping-capacity-dialog";
import { DataTable, Status } from "../../shared/components";
import {
  MethodEditor,
  MethodError,
  type Method,
} from "./shipping-methods-page";
import { money, type Province } from "../../../../../packages/commerce-client/types";

type Revision = {
  number: number;
  status: string;
  base: Method;
  method: Method;
  reason: string;
  at: string;
};
type Binding = {
  effective_source: "public"|"custom"|"unavailable";
  unavailable_reason?:string;
  base: Method;
  enabled: boolean;
  mode: string;
  effective?: Method;
  live?: Revision;
  draft?: Revision;
  history: Revision[];
  base_changed: boolean;
};
type StoreRow = {
  packaging_fee_toman?: string;
  id: string;
  name: string;
  version: number;
  can_write: boolean;
  can_review: boolean;
  methods: Binding[];
};
export type StoreShippingDirectory = {
  packaging_fee_toman?: string;
  stores: StoreRow[];
  geography: Province[];
};
type Target = { id: string; version: number };
type MethodChange = { method_id: string; base_version: number; enabled: boolean };
type Command = {
  packaging_fee_toman?: string;
  action: string;
  method_id: string;
  base_version: number;
  all: boolean;
  stores: Target[];
  reason: string;
  method?: Method;
  method_changes?: MethodChange[];
};
const statuses: Record<string, string> = {
  public: "استفاده از عمومی",
  draft: "پیش‌نویس اختصاصی",
  submitted: "در انتظار بررسی",
  approved: "اختصاصی تأییدشده",
  rejected: "اصلاحات ردشده",
  disabled: "غیرفعال",
  withdrawn: "کنارگذاشته‌شده",
};
const stateOf = (row: Binding) =>
  !row.enabled
    ? "disabled"
    : (row.draft?.status ?? (row.mode === "public" ? "public" : "approved"));
const initialMethod = (row: Binding, bulk = false): Method => {
  const method = bulk
    ? row.base
    : (row.draft?.method ?? row.live?.method ?? row.base);
  return {
    ...method,
    id: row.base.id,
    name: row.base.name,
    active: true,
    collection_mode: row.base.collection_mode,
    dispatch_identifier: row.base.dispatch_identifier,
    store_ids: [],
    fee_toman: row.base.collection_mode === "collect" ? "" : method.fee_toman,
  };
};

export function useStoreShippingDirectory(enabled = true) {
  const { authToken, surface } = useWorkspace();
  const queryKey = ["store-shipping", surface, authToken];
  const root =
    (import.meta.env.VITE_API_BASE_URL ?? "") +
    "/" +
    surface +
    "/stores/shipping";
  async function request(
    body?: Command,
    key?: string,
    signal?: AbortSignal,
  ): Promise<StoreShippingDirectory> {
    const response = await fetch(root, {
      method: body ? "POST" : "GET",
      signal,
      cache: "no-store",
      headers: {
        Authorization: "Bearer " + authToken,
        ...(body
          ? {
              "Content-Type": "application/json",
              "Idempotency-Key": key ?? crypto.randomUUID(),
            }
          : {}),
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
    queryKey,
    queryFn: ({ signal }) => request(undefined, undefined, signal),
    enabled,
    refetchOnWindowFocus: false,
  });
  return { query, request, queryKey };
}

function PackagingFeeEditor({ store, defaultFee, disabled, save }: {
  store: StoreRow;
  defaultFee: string;
  disabled: boolean;
  save: (amount: string) => Promise<void>;
}) {
  const [amount, setAmount] = useState(store.packaging_fee_toman ?? "");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  async function submit() {
    setSaving(true);
    setError("");
    try {
      await save(amount.trim());
    } catch (error) {
      setError(error instanceof MethodError && error.status === 409
        ? "تنظیمات فروشگاه تغییر کرده است. فهرست را به‌روز کنید و دوباره تلاش کنید."
        : "ذخیره انجام نشد. مبلغ را به تومان وارد کنید.");
    } finally {
      setSaving(false);
    }
  }
  return <section className="compact-editor-box work-content-body compact-editor-stack" aria-label="هزینه بسته‌بندی و عملیات فروشگاه">
    <h3>هزینه بسته‌بندی و عملیات</h3>
    <p>پیش‌فرض چریوا {money(defaultFee)} است. فیلد خالی یعنی استفاده از پیش‌فرض. برای بسته‌بندی رایگان، صفر وارد کنید.</p>
    <div className="toolbar">
      <TextField size="small" label="هزینه هر سفارش این فروشگاه (تومان)" value={amount}
        disabled={disabled || saving || !store.can_write} inputProps={{ inputMode: "decimal" }}
        onChange={event => setAmount(event.target.value)} />
      <Button variant="contained" disabled={disabled || saving || !store.can_write || amount.trim() === (store.packaging_fee_toman ?? "")}
        onClick={() => void submit()}>ذخیره هزینه</Button>
    </div>
    {error && <Alert severity="error">{error}</Alert>}
  </section>;
}

export function StoreShippingPanel({
  storeID,
  methodID,
  allowBulk = false,
  enabled = true,
  onBusyChange,
}: {
  storeID?: string;
  methodID?: string;
  allowBulk?: boolean;
  enabled?: boolean;
  onBusyChange?: (busy: boolean) => void;
}) {
  const { surface } = useWorkspace();
  const client = useQueryClient();
  const { query, request, queryKey } = useStoreShippingDirectory(enabled);
  const directory = query.data;
  const [selected, setSelected] = useState(""),
    [all, setAll] = useState(false),
    [notice, setNotice] = useState("");
  const [storeSearch, setStoreSearch] = useState("");
  const [methodSearch, setMethodSearch] = useState(""),
    [status, setStatus] = useState(""),
    [draftMethodSearch, setDraftMethodSearch] = useState(""),
    [draftStatus, setDraftStatus] = useState("");
  const [editing, setEditing] = useState<{
    row: Binding;
    targets: Target[];
    all: boolean;
  }>();
  const [decision, setDecision] = useState<{
    row: Binding;
    command: Command;
    scopeLabel: string;
  }>();
  const [capacity, setCapacity] = useState<Binding>();
  const [selection, setSelection] = useState<{ target: Target; key: string; changes: MethodChange[] }>();
  const [savingSelection, setSavingSelection] = useState(false);
  const [selectionError, setSelectionError] = useState("");
  const busy = !!editing || !!decision || !!capacity || savingSelection;
  useEffect(() => {
    onBusyChange?.(busy);
    return () => onBusyChange?.(false);
  }, [busy, onBusyChange]);
  const allAllowed =
    allowBulk &&
    !storeID &&
    surface === "backoffice" &&
    !!directory?.stores.length &&
    directory.stores.every((s) => s.can_write);
  const bulk = all && allAllowed;
  const store =
    directory?.stores.find((s) => s.id === (storeID ?? selected)) ??
    (bulk ? directory?.stores[0] : undefined);
  const singleStore = !bulk && !methodID;
  const edits = singleStore && selection?.target.id === store?.id ? selection : undefined;
  const dirty = Boolean(edits?.changes.length);
  const scopeLabel = bulk
    ? "همهٔ " + directory!.stores.length.toLocaleString("fa-IR") + " فروشگاه"
    : (store?.name ?? "");
  const targets = (): Target[] =>
    (bulk ? directory!.stores : store ? [store] : []).map((s) => ({
      id: s.id,
      version: s.version,
    }));
  function action(row: Binding, action: string) {
    const review = action === "approve" || action === "reject";
    setDecision({
      row,
      scopeLabel,
      command: {
        action,
        method_id: row.base.id,
        base_version: row.base.version,
        all: !review && bulk,
        stores:
          review && store
            ? [{ id: store.id, version: store.version }]
            : targets(),
        reason: "",
      },
    });
  }
  async function refresh(next: StoreShippingDirectory) {
    client.setQueryData(queryKey, next);
    await client.invalidateQueries({ queryKey: ["checkout-prepare"] });
  }
  function changeEnabled(row: Binding, enabled: boolean) {
    if (!store?.can_write) return;
    const changes = (edits?.changes ?? []).filter(change => change.method_id !== row.base.id);
    if (enabled !== row.enabled) changes.push({ method_id: row.base.id, base_version: row.base.version, enabled });
    setSelection(changes.length ? {
      target: edits?.target ?? { id: store.id, version: store.version },
      changes,
      key: crypto.randomUUID(),
    } : undefined);
    setSelectionError("");
    setNotice("");
  }
  async function saveSelection() {
    if (!edits || busy) return;
    setSavingSelection(true);
    setSelectionError("");
    try {
      const next = await request({ action: "set-enabled", method_id: "", base_version: 0,
        all: false, stores: [edits.target], reason: "", method_changes: edits.changes }, edits.key);
      await refresh(next);
      setSelection(undefined);
      setNotice("روش‌های ارسال فروشگاه ذخیره شدند.");
    } catch (error) {
      setSelectionError(error instanceof MethodError && error.status === 409
        ? "روش‌های ارسال تغییر کرده‌اند. تغییرات ثبت‌نشده را کنار بگذارید، فهرست را به‌روز کنید و دوباره انتخاب کنید."
        : "روش‌های ارسال ذخیره نشدند. انتخاب‌های شما برای تلاش دوباره باقی مانده‌اند.");
    } finally {
      setSavingSelection(false);
    }
  }
  return (
    <section
      className="store-shipping-panel"
      aria-label="تنظیم روش‌های حمل فروشگاه"
    >
      <div className="toolbar">
        <Button
          disabled={busy || query.isFetching}
          onClick={() => void query.refetch()}
        >
          به‌روزرسانی روش‌های حمل
        </Button>
      </div>
      {query.isPending && enabled && (
        <LinearProgress aria-label="دریافت روش‌های حمل فروشگاه" />
      )}
      {query.error && (
        <Alert severity="error">
          دریافت تنظیمات حمل انجام نشد. {query.error.message}
          <Button onClick={() => void query.refetch()}>تلاش دوباره</Button>
        </Alert>
      )}
      {notice && <Alert severity="success">{notice}</Alert>}
      {directory && !directory.stores.length && (
        <Alert severity="info">
          فروشگاهی با مجوز مشاهدهٔ حمل در دسترس نیست.
        </Alert>
      )}

      {!storeID && !!directory?.stores.length && (
        <section className="store-shipping-picker" aria-label="انتخاب فروشگاه">
          <div className="shipping-picker-head">
            <h2>{bulk ? "همهٔ فروشگاه‌ها" : store?.name || "فروشگاه موردنظر را پیدا کنید"}</h2>
            <div className="work-row-actions">
              {store && !bulk && <Button variant="outlined" size="small" disabled={busy || dirty} onClick={() => {setSelected("");setNotice("");}}>تغییر فروشگاه</Button>}
              {allAllowed && <Button variant="outlined" size="small" aria-pressed={bulk} disabled={busy || dirty}
                onClick={() => {setAll(!bulk);setNotice("");}}>{bulk ? "انتخاب یک فروشگاه" : "تنظیم مشترک همهٔ فروشگاه‌ها"}</Button>}
            </div>
          </div>
          {!store && <>
            <TextField size="small" placeholder="نام فروشگاه" inputProps={{"aria-label":"جست‌وجوی فروشگاه"}} value={storeSearch} onChange={event => setStoreSearch(event.target.value)}/>
            <div className="shipping-picker-results">
              {directory.stores.filter(row => row.name.includes(storeSearch.trim())).map(row => (
                <button key={row.id} type="button" disabled={busy} onClick={() => {
                  setSelected(row.id);
                  setNotice("");
                }}>
                  <strong>{row.name}</strong><span>روش‌های ارسال</span>
                </button>
              ))}
              {!directory.stores.some(row => row.name.includes(storeSearch.trim())) && <p>فروشگاهی با این نام پیدا نشد.</p>}
            </div>
          </>}
        </section>
      )}
      {storeID && directory && !!directory.stores.length && !store && (
        <Alert severity={storeID ? "warning" : "info"}>
          مجوز مشاهدهٔ حمل این فروشگاه را ندارید یا فروشگاه در دسترس نیست.
        </Alert>
      )}
      {store && (
        <>
          {surface !== "seller" && <Alert severity={bulk ? "warning" : "info"}>
            {bulk
              ? "تغییرات مشترک برای همهٔ فروشگاه‌ها اعمال می‌شوند؛ بررسی اصلاحات و ظرفیت روز برای هر فروشگاه جداست."
              : "برای هر روش، تنظیمات عمومی را بپذیرید یا اصلاحات اختصاصی پیشنهاد دهید. اصلاحات پس از تأیید قابل استفاده می‌شوند."}
          </Alert>}

          {!methodID && !bulk && <PackagingFeeEditor key={store.id + ":" + (store.packaging_fee_toman ?? "")}
            store={store} defaultFee={directory?.packaging_fee_toman ?? "0"} disabled={busy || dirty}
            save={async amount => {
              const next = await request({ action: "packaging-fee", method_id: "", base_version: 0,
                all: false, stores: [{ id: store.id, version: store.version }], reason: "", packaging_fee_toman: amount });
              await refresh(next);
              setNotice("هزینه بسته‌بندی و عملیات ذخیره شد.");
            }} />}
          {singleStore && store.can_write && <div className="work-row-actions">
            <Button size="small" variant="contained" disabled={busy || !dirty} onClick={() => void saveSelection()}>
              {savingSelection ? "در حال ذخیره…" : "ذخیرهٔ روش‌های ارسال"}
            </Button>
            {dirty && <Button size="small" disabled={busy} onClick={() => {setSelection(undefined);setSelectionError("");}}>لغو تغییرات</Button>}
          </div>}
          {selectionError && <Alert severity="error">{selectionError}</Alert>}
          <DataTable
            key={store.id + ":" + status + ":" + methodSearch + ":" + bulk}
            intro={surface === "seller" && <div className="dashboard-queue-heading"><div>
              <h2>شرایط ارسال برای مشتری</h2>
              <p>کرایه و زمان فعلی را ببینید و درخواست تغییر هر روش را از همان ردیف پیگیری کنید.</p>
            </div></div>}
            searchable={false}
            showExport={!singleStore}
            compactToolbar
            countLabel="روش"
            empty="روش ارسالی در این محدوده پیدا نشد."
            filters={!methodID && <form className="work-filter-bar" onSubmit={event => {
              event.preventDefault();
              setMethodSearch(draftMethodSearch.trim());
              setStatus(draftStatus);
            }}>
              <TextField size="small" placeholder="نام روش ارسال" inputProps={{"aria-label":"جست‌وجوی روش حمل فروشگاه"}}
                value={draftMethodSearch} onChange={event => setDraftMethodSearch(event.target.value)}/>
              {!bulk && <ChoiceField compact label="وضعیت روش حمل" value={draftStatus} clearLabel="همهٔ وضعیت‌ها"
                options={Object.entries(statuses).filter(([id]) => id !== "withdrawn").map(([id,name]) => ({id,name}))}
                onChange={value => {setDraftStatus(value);setStatus(value);}}/>}
              <Button size="small" variant="outlined" type="submit">جست‌وجو</Button>
            </form>}
            rows={store.methods
              .filter(
                (row) =>
                  (!methodID || row.base.id === methodID) &&
                  (!singleStore || row.base.active) &&
                  (bulk || !status || stateOf(row) === status) &&
                  row.base.name.includes(methodSearch),
              )
              .map((row) => ({ ...row, id: row.base.id }))}

            columns={[
              { title: "روش", render: row => <>
                {singleStore && <Checkbox size="small"
                  inputProps={{ "aria-label": `فعال بودن ${row.base.name} برای ${store.name}` }}
                  checked={edits?.changes.find(change => change.method_id === row.base.id)?.enabled ?? row.enabled}
                  disabled={busy || !store.can_write || (!!row.base.store_ids?.length && !row.base.store_ids.includes(store.id))}
                  onChange={event => changeEnabled(row, event.target.checked)} />}
                <b>{row.base.name}</b>{!row.base.active && <small>روش سراسری غیرفعال است</small>}
              </> },
              {
                title: "شرایط جاری",
                render: row => {
                  const current = row.effective;
                  if (bulk) return "جداگانه برای هر فروشگاه";
                  if (!current) return <>در خرید نمایش داده نمی‌شود{row.unavailable_reason && <small>{row.unavailable_reason}</small>}</>;
                  const price = current.collection_mode === "collect" ? "پس‌کرایه" :
                    current.fee_toman === "0" ? "رایگان" : persianText(current.fee_toman) + " تومان";
                  const timing = current.delivery_mode === "slots" ? "انتخاب روز و ساعت" :
                    current.min_days.toLocaleString("fa-IR") + " تا " + current.max_days.toLocaleString("fa-IR") +
                    (current.day_basis === "calendar" ? " روز تقویمی" : " روز کاری");
                  return <>{price} · {row.effective_source === "custom" ? "اختصاصی" : "عمومی"}<small>{timing}</small></>;
                },
              },
              {
                title: "تغییر درخواستی",
                render: row => bulk ? "جداگانه برای هر فروشگاه" : row.draft ? <>
                  <Status value={row.draft.status === "submitted" ? "pending" : row.draft.status} text={statuses[row.draft.status] ?? row.draft.status}/>
                  <small>نسخهٔ {row.draft.number.toLocaleString("fa-IR")}{row.base_changed && " · نیازمند بازبینی"}</small>
                </> : "درخواست ندارد",
              },
              {
                title: "عملیات",
                render: row => {
                  const writable = bulk || store.can_write;
                  const changeDisabled = busy || dirty || !row.base.active;
                  const submitReady = bulk
                    ? directory!.stores.every(s => {
                        const method = s.methods.find(item => item.base.id === row.base.id);
                        return method?.draft?.status === "draft" && !method.base_changed;
                      })
                    : row.draft?.status === "draft";
                  const review = !bulk && store.can_review && row.draft?.status === "submitted";
                  const edit = () => setEditing({ row, targets: targets(), all: bulk });
                  return <div className="work-row-actions">
                    {review ?
                      <Button size="small" variant="outlined" disabled={changeDisabled || row.base_changed} onClick={() => action(row,"approve")}>بررسی و تأیید</Button> :
                      submitReady && writable ?
                      <Button size="small" variant="contained" disabled={changeDisabled || (!bulk && row.base_changed)} onClick={() => action(row,"submit")}>ارسال برای بررسی</Button> :
                      !bulk && (row.draft || row.live) ?
                      <Button size="small" variant="outlined" disabled={busy} onClick={() => action(row,"view")}>مشاهدهٔ درخواست</Button> :
                      writable && row.base.active ?
                      <Button size="small" variant="outlined" disabled={changeDisabled} onClick={edit}>اصلاح تنظیمات</Button> : null}
                    <WorkMenu label={"سایر عملیات " + row.base.name} items={[
                      ...(writable ? [
                        { label:"استفاده از تنظیمات عمومی", disabled:changeDisabled || (!bulk && row.enabled && row.mode === "public" && !row.draft), run:() => action(row,"public") },
                        ...(!singleStore ? [{ label:row.enabled ? "غیرفعال‌کردن" : "فعال‌سازی روش مؤثر", disabled:changeDisabled, run:() => action(row,row.enabled ? "disable" : "enable") }] : []),
                        { label:"اصلاح تنظیمات", disabled:changeDisabled, run:edit },
                      ] : []),
                      ...(!bulk && (row.draft || row.live) && (review || submitReady) ? [{ label:"مشاهدهٔ درخواست", disabled:busy, run:() => action(row,"view") }] : []),
                      ...(!bulk ? [{ label:"ظرفیت روز", disabled:busy, run:() => setCapacity(row) }] : []),
                      ...(review ? [{ label:"بررسی و رد", disabled:busy, run:() => action(row,"reject") }] : []),
                    ]}/>
                  </div>;
                },
              },
            ]}

          />
        </>
      )}
      {editing && (
        <MethodEditor
          key={editing.row.base.id}
          initial={initialMethod(editing.row, editing.all)}
          create={false}
          custom
          allowed={store?.can_write ?? false}
          geography={directory?.geography ?? []}
          bulk={editing.targets.length > 1}
          scopeLabel={scopeLabel}
          close={() => setEditing(undefined)}
          save={async (method, key) => {
            const next = await request(
              {
                action: "draft",
                method_id: editing.row.base.id,
                base_version: editing.row.base.version,
                all: editing.all,
                stores: editing.targets,
                reason: "",
                method,
              },
              key,
            );
            await refresh(next);
            setEditing(undefined);
            setNotice(
              "اصلاحات ذخیره شد؛ برای انتشار آن را برای بررسی ارسال کنید.",
            );
          }}
          reload={async () => {
            const next = await request();
            await refresh(next);
            const freshStore = next.stores.find((s) => s.id === store?.id);
            const fresh = freshStore?.methods.find(
              (row) => row.base.id === editing.row.base.id,
            );
            if (!fresh || !freshStore)
              throw Error("تنظیمات دیگر در دسترس نیست");
            setEditing({
              ...editing,
              row: fresh,
              targets: (editing.all ? next.stores : [freshStore]).map((s) => ({
                id: s.id,
                version: s.version,
              })),
            });
            return initialMethod(fresh, editing.all);
          }}
        />
      )}
      {decision && (
        <ShippingDecision
          geography={directory?.geography ?? []}
          row={decision.row}
          command={decision.command}
          scopeLabel={decision.scopeLabel}
          close={() => setDecision(undefined)}
          save={async (command, key) => {
            const next = await request(command, key);
            await refresh(next);
            setDecision(undefined);
            setNotice("تنظیم روش حمل ثبت شد.");
          }}
        />
      )}
      {capacity && store && (
        <ShippingCapacityDialog
          storeID={store.id}
          methodID={capacity.base.id}
          name={store.name + " / " + capacity.base.name}
          close={() => setCapacity(undefined)}
        />
      )}
    </section>
  );
}

function ShippingDecision({
  row,
  command,
  save,
  close,
  geography,
  scopeLabel,
}: {
  row: Binding;
  command: Command;
  save: (command: Command, key: string) => Promise<void>;
  close: () => void;
  geography: Province[];
  scopeLabel: string;
}) {
  const [reason, setReason] = useState(""),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const [key, setKey] = useState(crypto.randomUUID());
  const review = command.action === "approve" || command.action === "reject";
  const view = command.action === "view";
  const showDiff = view || review;
  const actionLabel = (
    {
      public: "استفاده از تنظیمات عمومی",
      enable: "فعال‌سازی روش مؤثر",
      disable: "غیرفعال‌کردن این روش",
      submit: "ارسال اصلاحات برای بررسی",
      approve: "تأیید و انتشار اصلاحات",
      reject: "رد اصلاحات",
    } as Record<string, string>
  )[command.action];
  const fields: [keyof Method, string][] = [
    ["dispatch_identifier","شناسه لازم هنگام ارسال؛ ارث‌بری از عمومی"],
    ["schedule", "برنامهٔ روزها و ساعت"],
    ["collection_mode", "دریافت هزینه"],
    ["delivery_mode", "نوع تحویل"],
    ["fee_toman", "پیش‌کرایه (تومان)"],
    ["min_days", "حداقل مدت حمل"],
    ["max_days", "حداکثر مدت حمل"],
    ["day_basis", "واحد مدت"],
    ["daily_capacity", "سقف روزانه"],
    ["all_cities", "همهٔ شهرها"],
    ["city_ids", "شهرهای انتخابی"],
    ["category_mode", "محدودهٔ دسته"],
    ["allowed_categories", "دسته‌های مجاز"],
    ["denied_categories", "دسته‌های ممنوع"],
  ];
  const names: Record<string, string> = {
    tracking:"کد رهگیری",delivery:"کد تحویل",none:"بدون کد",
    prepaid: "پیش‌کرایه",
    collect: "پس‌کرایه",
    range: "بازهٔ روز",
    slots: "بازهٔ ساعت",
    working: "روز کاری",
    calendar: "روز تقویمی",
    all: "همه",
    selected: "انتخابی",
  };
  const { state } = useWorkspace();
  const display = (value: unknown) => {
    if (
      value &&
      typeof value === "object" &&
      "windows" in value &&
      "days" in value
    ) {
      const schedule = value as NonNullable<Method["schedule"]>;
      const days = [
        "یکشنبه",
        "دوشنبه",
        "سه‌شنبه",
        "چهارشنبه",
        "پنج‌شنبه",
        "جمعه",
        "شنبه",
      ];
      return (
        schedule.days
          .map(
            (day) =>
              `${days[day.weekday]} ${day.active ? "باز" : "بسته"}: ${day.slots
                .map((slot) => {
                  const window = schedule.windows.find(
                    (w) => w.id === slot.window_id,
                  );
                  return `${window?.start ?? "—"} تا ${window?.end ?? "—"} / ظرفیت ${slot.capacity ?? "—"}`;
                })
                .join("، ")}`,
          )
          .join("؛ ") || "برنامهٔ خالی"
      );
    }
    if (Array.isArray(value))
      return (
        value
          .map(
            (v) =>
              (state.categories ?? []).find((c) => c.id === v)?.name ??
              geography.flatMap((p) => p.cities).find((c) => c.id === v)
                ?.name ??
              v,
          )
          .join("، ") || "—"
      );
    if (typeof value === "boolean") return value ? "بله" : "خیر";
    return value == null || value === ""
      ? "—"
      : (names[String(value)] ?? String(value));
  };
  return (
    <Dialog
      open
      fullWidth
      maxWidth={showDiff ? "lg" : "sm"}
      onClose={() => !busy && close()}
    >
      <GuidedFormTitle section="shipping">
        {showDiff ? "بررسی اصلاحات " + row.base.name : actionLabel}
      </GuidedFormTitle>
      <DialogContent>
        {error && <Alert severity="error">{error}</Alert>}
        <p>
          <strong>{row.base.name}</strong> · {scopeLabel}
        </p>
        {showDiff && row.base_changed && (
          <Alert severity="warning">
            روش عمومی از زمان ساخت درخواست تغییر کرده است؛ پیش از تأیید باید
            اصلاحات بازبینی و دوباره ارسال شوند.
          </Alert>
        )}
        {!view && (
          <Alert severity={command.all ? "warning" : "info"}>
            {command.action === "public"
              ? "این روش با تنظیمات عمومی جاری استفاده می‌شود و درخواست اختصاصی جاری کنار گذاشته خواهد شد."
              : command.action === "disable"
                ? "این روش فقط در محدودهٔ انتخاب‌شده ارائه نمی‌شود؛ تعریف عمومی روش تغییر نمی‌کند."
                : command.action === "enable"
                  ? "همان نسخه مؤثر عمومی یا اختصاصی تأییدشده فعال می‌شود؛ پیش‌نویس منتشر نمی‌شود."
                : command.action === "submit"
                  ? "اصلاحات برای بررسی ارسال می‌شوند؛ تنظیمات قابل استفادهٔ قبلی تا تأیید حفظ خواهند شد."
                  : "تصمیم با دلیل ثبت می‌شود؛ سفارش‌های قبلی تغییر نمی‌کنند."}
            {command.all && (
              <p>
                این عملیات برای همهٔ{" "}
                {command.stores.length.toLocaleString("fa-IR")} فروشگاه اعمال
                می‌شود.
              </p>
            )}
          </Alert>
        )}
        {showDiff && (
          <>
            <div className="store-shipping-diff">
              <table>
                <thead>
                  <tr>
                    <th>تنظیم</th>
                    <th>عمومی جاری</th>
                    <th>مبنای درخواست</th>
                    <th>نسخهٔ منتشرشده</th>
                    <th>درخواست جاری</th>
                  </tr>
                </thead>
                <tbody>
                  {fields.map(([field, label]) => (
                    <tr key={field}>
                      <th>{label}</th>
                      {[
                        row.base,
                        row.draft?.base,
                        row.live?.method,
                        row.draft?.method,
                      ].map((method, i) => (
                        <td key={i}>{method ? display(method[field]) : "—"}</td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {row.draft?.reason && <p>دلیل تصمیم اخیر: {row.draft.reason}</p>}
            <details>
              <summary>
                تاریخچه نسخه‌ها ({row.history.length.toLocaleString("fa-IR")})
              </summary>
              {row.history.map((r, i) => (
                <p key={i}>
                  نسخه {r.number.toLocaleString("fa-IR")} ·{" "}
                  {statuses[r.status] ?? r.status} ·{" "}
                  {new Date(r.at).toLocaleString("fa-IR")} · {r.reason}
                </p>
              ))}
            </details>
          </>
        )}
        {review && (
          <TextField
            fullWidth
            multiline
            required
            label="دلیل بررسی و تصمیم"
            value={reason}
            disabled={busy}
            onChange={(e) => {
              setReason(e.target.value);
              setKey(crypto.randomUUID());
            }}
            inputProps={{ maxLength: 1000 }}
          />
        )}
      </DialogContent>
      <DialogActions>
        <Button disabled={busy} onClick={close}>
          بستن
        </Button>
        {!view && (
          <Button
            variant="contained"
            disabled={busy || (review && !reason.trim())}
            onClick={() => {
              setBusy(true);
              setError("");
              void save({ ...command, reason }, key)
                .catch((error) =>
                  setError(
                    error instanceof MethodError && error.status === 409
                      ? "اطلاعات تغییر کرده است؛ پنجره را ببندید و آخرین تنظیمات را دریافت کنید."
                      : error.message,
                  ),
                )
                .finally(() => setBusy(false));
            }}
          >
            {busy ? "در حال ثبت…" : actionLabel}
          </Button>
        )}
      </DialogActions>
    </Dialog>
  );
}
