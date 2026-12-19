import { catalogID, catalogReference } from "../../shared/catalog-links";
import { ScheduleOutlined } from "@mui/icons-material";
import { WorkQueueRow } from "../../shared/workspace-layout";
import { GuidedFormTitle } from "../../shared/section-help";
import { SectionHelp } from "../../shared/section-help";
import { ChoiceField, MultiChoiceField } from "../../shared/option-select";
import { OptionSelect } from "../../shared/option-select";
import { useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import {
  Alert,
  Button,
  Dialog,
  DialogContent,
  DialogActions,
  LinearProgress,
  TextField,
} from "@mui/material";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useWorkspace } from "../../shared/workspace";
import { ApiError } from "../../shared/api";
import { DataTable, PageHeader } from "../../shared/components";

type Calendar = {
  version: number;
  working_weekdays: number[];
  holidays: string[];
};
type Policy = {
  version: number;
  day_basis: "working" | "calendar";
  calendar_mode: "inherit" | "override";
  working_weekdays: number[];
};
export type StorePreparation = {
  id: string;
  name: string;
  version: number;
  lead_days: number;
  policy: Policy;
  site_calendar: Calendar;
  effective_calendar: Calendar;
  timing: {
    ready_time: string;
    cutoff_time: string;
    min_slot_lead_minutes: number;
    allow_same_day_slots: boolean;
  };
  can_write: boolean;
};
const weekdays = [
  [6, "شنبه"],
  [0, "یکشنبه"],
  [1, "دوشنبه"],
  [2, "سه‌شنبه"],
  [3, "چهارشنبه"],
  [4, "پنج‌شنبه"],
  [5, "جمعه"],
] as const;
const dateTime = (value: string) =>
  new Intl.DateTimeFormat("fa-IR", {
    timeZone: "Asia/Tehran",
    dateStyle: "full",
    timeStyle: "short",
  }).format(new Date(value));

function preparationLoadError(error: Error) {
  if (error instanceof ApiError) {
    if (error.status === 404)
      return "سرویس تقویم فروشگاه در دسترس نیست. نسخهٔ سرویس باید با رابط هماهنگ شود؛ پس از به‌روزرسانی، دوباره تلاش کنید.";
    if (error.status === 401 || error.status === 403) return error.message;
  }
  return "دریافت تنظیمات انجام نشد. ارتباط با سرور را بررسی و دوباره تلاش کنید.";
}

export function StorePreparationPage({
  storeID,
  embedded = false,
  enabled = true,
  onBusyChange,
}: {
  storeID?: string;
  embedded?: boolean;
  enabled?: boolean;
  onBusyChange?: (busy: boolean) => void;
}) {
  const { authToken, surface } = useWorkspace();
  const client = useQueryClient();
  const [params, setParams] = useSearchParams();
  const selected = storeID ?? catalogID("s", params.get("store") ?? "");
  const [editing, setEditing] = useState(false);
  const editorTarget = useRef<HTMLDivElement>(null);
  const scrollToEditor = useRef(false);
  useEffect(() => {
    if (!selected || !scrollToEditor.current) return;
    scrollToEditor.current = false;
    editorTarget.current?.focus();
  }, [selected]);
  const [revision, setRevision] = useState(0);
  const [notice, setNotice] = useState("");
  const root = (import.meta.env.VITE_API_BASE_URL ?? "") + `/${surface}/stores`;
  const queryKey = ["store-preparation", surface, authToken];
  async function request<T>(
    path: string,
    method = "GET",
    body?: unknown,
    key?: string,
  ): Promise<T> {
    const response = await fetch(root + path, {
      method,
      cache: "no-store",
      headers: {
        Authorization: `Bearer ${authToken}`,
        ...(body ? { "Content-Type": "application/json" } : {}),
        ...(key ? { "Idempotency-Key": key } : {}),
      },
      body: body ? JSON.stringify(body) : undefined,
    });
    if (!response.ok) {
      const error = await response.json().catch(() => null);
      throw new ApiError(response.status, error?.code);
    }
    return response.json();
  }
  const query = useQuery({
    queryKey,
    enabled,
    queryFn: () => request<StorePreparation[]>("/preparation"),
    refetchOnWindowFocus: false,
  });
  const rows = query.data ?? [];
  function selectCalendar(id: string) {
    if (id === selected) { editorTarget.current?.focus(); return; }
    const next = new URLSearchParams(params);
    next.set("store", catalogReference("s", id));
    scrollToEditor.current = true;
    setParams(next, { replace: true });
    setNotice("");
  }
  const leadTime = (row: StorePreparation) => row.lead_days.toLocaleString("fa-IR") + (row.policy.day_basis === "working" ? " روز کاری" : " روز تقویمی");
  const calendarType = (row: StorePreparation) => row.policy.calendar_mode === "override" ? "تقویم اختصاصی" : "تقویم چریوا";
  const store = rows.find((row) => row.id === selected) ?? (!selected && surface==="seller" && rows.length===1 ? rows[0] : undefined);
  return (
    <div className="store-preparation-page">
      {!embedded && (
        <PageHeader
          title={surface === "seller" ? "روزهای کاری فروشگاه" : "وقفه تأمین و تقویم فروشگاه"}
          description={surface === "seller" && store ? store.name + " · برنامهٔ کار، تعطیلی و آماده‌سازی" : "روزهای کاری، واحد وقفه و زمان محاسبهٔ آماده‌سازی هر فروشگاه"}
          action={<div className="vitrine-actions">
            <SectionHelp section={surface === "seller" ? "calendar" : "shipping"} label="راهنمای تقویم فروشگاه" />
            <Button component={Link} size="small" variant="outlined" to={surface === "seller" ? "/my-stores" : "/stores"}>بازگشت به تنظیم فروشگاه</Button>
          </div>}
        />
      )}
      {query.isPending && enabled && (
        <LinearProgress aria-label="دریافت تقویم فروشگاه" />
      )}
      {query.error && (
        <Alert severity="error">
          {preparationLoadError(query.error)}{" "}
          <Button onClick={() => void query.refetch()}>تلاش دوباره</Button>
        </Alert>
      )}
      {notice && <Alert severity="success">{notice}</Alert>}
      {query.isSuccess && !rows.length && (
        <Alert severity="info">
          فروشگاهی با مجوز مشاهدهٔ وقفه تأمین در دسترس نیست. مدیر می‌تواند مجوز
          مشاهده و ویرایش را در نقش فروشگاه تعیین کند.
        </Alert>
      )}
      {!embedded && !!rows.length && (surface === "backoffice" || rows.length > 1 || !store) && (
        <DataTable
          refresh={() => query.refetch({ throwOnError: true })} rows={rows} showExport={false} searchPlacement="inline"
          intro={<div className="dashboard-queue-heading"><h2>فروشگاه‌ها</h2></div>}
          recordRow={row => <WorkQueueRow icon={<ScheduleOutlined/>} title={row.name}
            description={leadTime(row) + " · " + calendarType(row)}
            action={<Button size="small" variant={store?.id === row.id ? "contained" : "outlined"}
              disabled={editing || query.isFetching} onClick={() => selectCalendar(row.id)}>
              {store?.id === row.id ? "در حال مشاهده" : "مدیریت تقویم"}
            </Button>}/>}
          columns={[
            { title: "فروشگاه", render: row => row.name },
            { title: "وقفه تأمین", render: leadTime },
            { title: "تقویم", render: calendarType },
        ]} />
      )}
      {query.isSuccess && rows.length > 0 && !store && (
        <Alert severity={selected ? "warning" : "info"}>
          {selected
            ? "فروشگاه انتخاب‌شده وجود ندارد یا مجوز مشاهدهٔ تقویم آن را ندارید؛ فروشگاه دیگری انتخاب کنید."
            : "برای مشاهده یا تغییر وقفه و تقویم، فروشگاه موردنظر را انتخاب کنید. در فهرست فروشگاه‌ها نیز برای هر ردیف لینک مستقیم وجود دارد."}
        </Alert>
      )}
      {store && (
        <div className={embedded ? "work-stack" : "work-split"}><div ref={editorTarget} tabIndex={-1} aria-label={"تقویم " + store.name}><PreparationEditor
          key={`${store.id}:${store.version}:${store.site_calendar.version}:${revision}`}
          store={store}
          busyChanged={(value) => {
            setEditing(value);
            onBusyChange?.(value);
          }}
          batch={
            surface === "backoffice" && rows.every((row) => row.can_write)
              ? {
                  names: rows.map((row) => row.name),
                  save: async (body, key) => {
                    const next = await request<StorePreparation[]>(
                      "/preparation/batch",
                      "POST",
                      {
                        all: true,
                        stores: rows.map((row) => ({
                          id: row.id,
                          version: row.version,
                        })),
                        lead_days: body.lead_days,
                        day_basis: body.day_basis,
                        calendar_mode: body.calendar_mode,
                        working_weekdays: body.working_weekdays,
                      },
                      key,
                    );
                    client.setQueryData<StorePreparation[]>(queryKey, next);
                    setNotice(
                      `تنظیمات مشترک برای ${next.length.toLocaleString("fa-IR")} فروشگاه ذخیره شد.`,
                    );
                  },
                }
              : undefined
          }
          save={(body, key) =>
            request<StorePreparation>(
              `/${encodeURIComponent(store.id)}/preparation`,
              "PUT",
              body,
              key,
            )
          }
          preview={(body) =>
            request<{ ready_at: string; source_at: string }>(
              `/${encodeURIComponent(store.id)}/preparation/preview`,
              "POST",
              body,
            )
          }
          saved={(row) => {
            client.setQueryData<StorePreparation[]>(queryKey, (previous) =>
              previous?.map((old) => (old.id === row.id ? row : old)),
            );
            setNotice("تنظیمات وقفه و تقویم ذخیره شد.");
          }}
          reload={() =>
            void query.refetch().then((result) => {
              if (!result.isError) {
                setRevision((value) => value + 1);
                setNotice("");
              }
            })
          }
        /></div>
          {!embedded && <aside className="panel work-record-side">
            <h2>اثر در زمان ارسال</h2>
            <dl className="work-record-facts">
              <div><dt>فروشگاه</dt><dd>{store.name}</dd></div>
              <div><dt>وقفهٔ جاری</dt><dd>{store.lead_days.toLocaleString("fa-IR")} {store.policy.day_basis === "working" ? "روز کاری" : "روز تقویمی"}</dd></div>
              <div><dt>تقویم</dt><dd>{store.policy.calendar_mode === "override" ? "اختصاصی فروشگاه" : "تقویم چریوا"}</dd></div>
            </dl>
          </aside>}
        </div>
      )}
    </div>
  );
}

type Input = {
  version: number;
  lead_days: number;
  day_basis: Policy["day_basis"];
  calendar_mode: Policy["calendar_mode"];
  working_weekdays: number[];
};
function PreparationEditor({
  store,
  save,
  preview,
  saved,
  reload,
  busyChanged,
  batch,
}: {
  store: StorePreparation;
  save: (body: Input, key: string) => Promise<StorePreparation>;
  preview: (body: Input) => Promise<{ ready_at: string; source_at: string }>;
  saved: (row: StorePreparation) => void;
  reload: () => void;
  busyChanged: (busy: boolean) => void;
  batch?: {
    names: string[];
    save: (body: Input, key: string) => Promise<void>;
  };
}) {
  const [lead, setLead] = useState(String(store.lead_days));
  const [basis, setBasis] = useState(store.policy.day_basis);
  const [mode, setMode] = useState(store.policy.calendar_mode);
  const [days, setDays] = useState(store.policy.working_weekdays ?? []);
  const [key, setKey] = useState(crypto.randomUUID());
  const [busy, setBusy] = useState(false);
  const [dirty, setDirty] = useState(false);
  const [error, setError] = useState("");
  const [conflict, setConflict] = useState(false);
  const [notice, setNotice] = useState("");
  const [all, setAll] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [example, setExample] = useState<{
    ready_at: string;
    source_at: string;
  }>();
  const effective =
    mode === "inherit" ? store.site_calendar.working_weekdays : days;
  const valid =
    /^\d+$/.test(lead) &&
    Number(lead) <= 365 &&
    (mode === "inherit" || days.length > 0);
  function change() {
    setDirty(true);
    setKey(crypto.randomUUID());
    setNotice("");
    setExample(undefined);
  }
  const input = (): Input => ({
    version: store.version,
    lead_days: Number(lead),
    day_basis: basis,
    calendar_mode: mode,
    working_weekdays: mode === "inherit" ? [] : days,
  });
  async function run(saving: boolean) {
    if (busy || !valid || (saving && !store.can_write)) return;
    setBusy(true);
    busyChanged(true);
    setError("");
    setConflict(false);
    try {
      if (saving) {
        if (all && batch) {
          await batch.save(input(), key);
          setDirty(false);
          return;
        }
        const next = await save(input(), key);
        setDirty(false);
        setNotice("تنظیمات ذخیره شد.");
        saved(next);
      } else setExample(await preview(input()));
    } catch (error) {
      setConflict(error instanceof ApiError && error.status === 409);
      setError(
        error instanceof ApiError && error.status === 403
          ? "مجوز تغییر این فروشگاه را ندارید؛ تنظیمات و دسترسی را تازه کنید."
          : error instanceof ApiError && error.status === 409
            ? "نسخهٔ تنظیمات تغییر کرده است؛ پیش از ذخیره دوباره نسخهٔ تازه را دریافت کنید."
            : "عملیات انجام نشد؛ ورودی‌ها را بررسی و دوباره تلاش کنید. پیش‌نویس حفظ شده است.",
      );
    } finally {
      setBusy(false);
      busyChanged(false);
    }
  }
  return (
    <section
      className="store-detail-box preparation-editor compact-editor-stack"
      aria-label={`تنظیم وقفه ${store.name}`}
    >
      <h2>{store.name}</h2>
      {batch && (
        <ChoiceField
          label="محدوده اعمال تنظیمات"
          value={all ? "all" : "one"}
          disabled={busy}
          options={[
            { id: "one", name: "همین فروشگاه" },
            { id: "all", name: "همه فروشگاه‌ها" },
          ]}
          onChange={(value) => {
            setAll(value === "all");
            change();
          }}
        />
      )}
      {all && batch && (
        <Alert severity="warning">
          مقادیر این فرم جایگزین وقفه، واحد و منبع روزهای کاری همهٔ فروشگاه‌ها
          می‌شود؛ فروشگاه‌های غیرفعال هم شامل‌اند. پیش‌نمایش بر اساس همین مقادیر
          مشترک است.
        </Alert>
      )}
      {!store.can_write && (
        <Alert severity="info">
          مجوز ویرایش ندارید؛ فقط مشاهده و پیش‌نمایش در دسترس است.
        </Alert>
      )}
      {notice && <Alert severity="success">{notice}</Alert>}
      {error && (
        <Alert severity="error">
          {error}
          {conflict && (
            <Button disabled={busy} onClick={reload}>
              دریافت نسخهٔ تازه (حذف پیش‌نویس)
            </Button>
          )}
        </Alert>
      )}
      {busy && <LinearProgress aria-label="محاسبه یا ذخیرهٔ وقفه" />}
      <fieldset disabled={busy || !store.can_write} className="compact-editor-grid preparation-fields">
        <legend>وقفهٔ تأمین فروشگاه</legend>
        <TextField
          label="تعداد روز وقفه"
          type="number"
          inputProps={{ min: 0, max: 365 }}
          value={lead}
          error={!/^\d+$/.test(lead) || Number(lead) > 365}
          helperText="از صفر تا ۳۶۵ روز؛ مبدأ، پرداخت قطعی سفارش است."
          onChange={(event) => {
            setLead(event.target.value);
            change();
          }}
        />
        <div className="toolbar" role="group" aria-label="واحد وقفه تأمین">
          <OptionSelect
            label={"واحد وقفه تأمین"}
            multiple={false}
            options={(
              [
                ["working", "روز کاری"],
                ["calendar", "روز تقویمی"],
              ] as const
            ).map(([value, label]) => ({
              id: String(value),
              name: String("" + label + ""),
              selected: basis === value,
              disabled: false,
              onSelect: () => {
                setBasis(value);
                change();
              },
            }))}
          />
        </div>
        <div className="toolbar" role="group" aria-label="منبع روزهای کاری">
          <OptionSelect
            label={"منبع روزهای کاری"}
            multiple={false}
            options={(
              [
                ["inherit", "ارث‌بری از سایت"],
                ["override", "روزهای اختصاصی فروشگاه"],
              ] as const
            ).map(([value, label]) => ({
              id: String(value),
              name: String("" + label + ""),
              selected: mode === value,
              disabled: false,
              onSelect: () => {
                setMode(value);
                if (value === "override" && !days.length)
                  setDays(store.site_calendar.working_weekdays);
                change();
              },
            }))}
          />
        </div>
        {mode === "override" && (
          <div
            className="toolbar"
            role="group"
            aria-label="روزهای کاری اختصاصی"
            style={{ flexWrap: "wrap" }}
          >
            <OptionSelect
              label={"روزهای کاری اختصاصی"}
              multiple={true}
              options={weekdays.map(([day, label]) => ({
                id: String(day),
                name: String("" + label + ""),
                selected: days.includes(day),
                disabled: false,
                onSelect: () => {
                  setDays(
                    days.includes(day)
                      ? days.filter((value) => value !== day)
                      : [...days, day],
                  );
                  change();
                },
              }))}
            />
          </div>
        )}
      </fieldset>
      {!valid && (
        <Alert severity="warning">
          تعداد روز باید بین صفر و ۳۶۵ باشد و حداقل یک روز کاری انتخاب شود.
        </Alert>
      )}
      <div className="compact-editor-box"><h3>تقویم مؤثر</h3>
      <p>
        {weekdays
          .filter(([day]) => effective.includes(day))
          .map(([, label]) => label)
          .join("، ") || "هیچ روز کاری انتخاب نشده است."}
      </p>
      <p>
        تعطیلات عمومی سایت در هر دو حالت اعمال می‌شوند (
        {store.site_calendar.holidays.length.toLocaleString("fa-IR")} تاریخ).
      </p>
      {store.site_calendar.holidays.length > 0 && (
        <details>
          <summary>مشاهدهٔ تعطیلات عمومی</summary>
          {store.site_calendar.holidays.map((value) => (
            <p key={value}>
              {new Intl.DateTimeFormat("fa-IR", {
                timeZone: "Asia/Tehran",
                dateStyle: "full",
              }).format(new Date(value + "T12:00:00+03:30"))}
            </p>
          ))}
        </details>
      )}
      <p>
        زمان تهران · آماده‌سازی {store.timing.ready_time} · مهلت شروع همان روز{" "}
        {store.timing.cutoff_time}. پایان وقفه در تعطیلی به اولین روز کاری منتقل
        می‌شود.
      </p>
      <details><summary>جزئیات محاسبهٔ وقفه</summary><p>
        پرداخت از ساعت مهلت به بعد، از اولین روز کاری بعد محاسبه می‌شود. روز
        شروع در وقفهٔ مثبت شمرده نمی‌شود؛ وقفهٔ صفر زودتر از زمان پرداخت آماده
        نمی‌شود.
      </p></details></div>
      <div className="toolbar" style={{ flexWrap: "wrap" }}>
        <Button disabled={busy || !valid} onClick={() => void run(false)}>
          پیش‌نمایش با فرض پرداخت الان
        </Button>
        <Button
          variant="contained"
          disabled={busy || !valid || !dirty || !store.can_write || conflict}
          onClick={() => (all && batch ? setConfirm(true) : void run(true))}
        >
          {all ? "ثبت تنظیمات برای همهٔ فروشگاه‌ها" : "ذخیرهٔ وقفه و تقویم"}
        </Button>
        <Button disabled={busy} onClick={reload}>
          دریافت آخرین تنظیمات
        </Button>
      </div>
      {example && (
        <Alert severity="info">
          با فرض پرداخت در {dateTime(example.source_at)}، آماده‌سازی در{" "}
          {dateTime(example.ready_at)} است. زمان تحویل به مشتری پس از افزودن مدت
          حمل محاسبه می‌شود.
        </Alert>
      )}
      <Dialog
        open={confirm}
        onClose={() => !busy && setConfirm(false)}
        fullWidth
        maxWidth="sm"
      >
        <GuidedFormTitle section="calendar">اعمال تنظیم مشترک روی همهٔ فروشگاه‌ها</GuidedFormTitle>
        <DialogContent>
          <p>
            {batch?.names.length.toLocaleString("fa-IR")} فروشگاه · وقفه {lead}{" "}
            روز {basis === "calendar" ? "تقویمی" : "کاری"} ·{" "}
            {mode === "inherit" ? "ارث‌بری از سایت" : "روزهای اختصاصی مشترک"}
          </p>
          <p>
            {weekdays
              .filter(([day]) => effective.includes(day))
              .map(([, label]) => label)
              .join("، ")}
          </p>
          <details>
            <summary>فروشگاه‌های تحت تأثیر</summary>
            <p>{batch?.names.join("، ")}</p>
          </details>
          <p>
            تنظیم قبلی این فروشگاه‌ها جایگزین می‌شود. سفارش‌های قطعی گذشته تغییر
            نمی‌کنند. اگر نسخهٔ هر فروشگاه تغییر کرده باشد، کل عملیات رد می‌شود.
          </p>
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={() => setConfirm(false)}>
            بازگشت
          </Button>
          <Button
            variant="contained"
            disabled={busy}
            onClick={() => {
              setConfirm(false);
              void run(true);
            }}
          >
            اعمال روی همهٔ فروشگاه‌ها
          </Button>
        </DialogActions>
      </Dialog>
    </section>
  );
}
