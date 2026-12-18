import { PercentOutlined } from "@mui/icons-material";
import { WorkMenu, WorkQueueRow } from "../../shared/workspace-layout";
import { EditorTabs } from "../../shared/editor-tabs";
import { GuidedFormTitle } from "../../shared/section-help";
import { PersianDateField } from "../../../../../packages/date-controls/persian-date-field";
import { validISOInstant } from "../../../../../packages/date-controls/calendar";
import { CreateButton } from "../../shared/create-button";
import { ChoiceField, MultiChoiceField } from "../../shared/option-select";
import { OptionSelect } from "../../shared/option-select";
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Checkbox,
  Dialog,
  DialogActions,
  DialogContent,
  TextField,
} from "@mui/material";
import { useWorkspace } from "../../shared/workspace";
import { DataTable, PageHeader, Status } from "../../shared/components";
import { money } from "../../../../../packages/commerce-client/types";
import { recordNumber } from "../../shared/format";

type Coupon = {
  sale_method_ids?: string[];
  payment_targets?: { kind: "method" | "gateway"; id: string }[];
  store_ids?: string[];
  id: string;
  version: number;
  code: string;
  name: string;
  active: boolean;
  kind: "fixed" | "percent";
  value: string;
  target: "items" | "order" | "shipping";
  all_categories: boolean;
  categories: string[];
  min_toman: string;
  max_toman: string;
  cap_toman: string;
  starts_at: string | null;
  ends_at: string | null;
  global_limit: number;
  user_limit: number;
  global_unlimited: boolean;
  user_unlimited: boolean;
  platform_bps: number;
  reserved?: number;
  consumed?: number;
};
type RestrictionChoice = {
  id: string;
  name: string;
  kind?: "method" | "gateway";
};
type Directory = {
  items: Coupon[];
  permissions: Record<string, boolean>;
  choices: {
    sales: RestrictionChoice[];
    payments: RestrictionChoice[];
    stores: RestrictionChoice[];
  };
};
const targets = {
  items: "کالاهای واجد شرایط",
  order: "کالاها و ارسال واجد شرایط",
  shipping: "فقط ارسال واجد شرایط",
};
const empty = (): Coupon => ({
  sale_method_ids: [],
  payment_targets: [],
  store_ids: [],
  id: "",
  version: 0,
  code: "",
  name: "",
  active: false,
  kind: "percent",
  value: "10",
  target: "items",
  all_categories: true,
  categories: [],
  min_toman: "0",
  max_toman: "0",
  cap_toman: "0",
  starts_at: null,
  ends_at: null,
  global_limit: 0,
  user_limit: 0,
  global_unlimited: true,
  user_unlimited: true,
  platform_bps: 10000,
});
const base = import.meta.env.VITE_API_BASE_URL ?? "";
async function api<T>(
  token: string,
  path: string,
  body?: unknown,
  key?: string,
): Promise<T> {
  const r = await fetch(base + "/backoffice/commerce/coupons" + path, {
    method: body ? "POST" : "GET",
    cache: "no-store",
    headers: {
      Authorization: "Bearer " + token,
      "Content-Type": "application/json",
      ...(key ? { "Idempotency-Key": key } : {}),
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!r.ok) {
    const e = await r.json().catch(() => ({}));
    throw Error(
      (
        {
          forbidden: "دسترسی این عملیات را ندارید.",
          state_conflict:
            "نسخه یا کد تکراری است؛ فهرست را تازه کنید. ورودی شما حفظ شد.",
          coupon_not_eligible:
            "شرایط دسته، تاریخ، مبلغ یا سهمیه این کوپن برقرار نیست.",
          coupon_payment_mismatch:
            "این کد به استفادهٔ واقعی از روش پرداخت یا درگاه مجاز نیاز دارد؛ پرداخت کامل از کیف پول یا ماندهٔ صفر معتبر نیست.",
          coupon_sale_mismatch:
            "روش فروش انتخاب‌شده با این کد تخفیف سازگار نیست.",
          coupon_store_mismatch:
            "هیچ کالایی از فروشگاه‌های مشمول این کد در خرید وجود ندارد.",
          invalid_request:
            "اطلاعات کوپن معتبر نیست؛ مبلغ، بازه، سهم هزینه و سهمیه‌ها را بررسی کنید.",
          session_required: "نشست معتبر نیست؛ دوباره وارد شوید.",
        } as Record<string, string>
      )[e.code] ?? "ارتباط برقرار نشد؛ ورودی حفظ شد، دوباره تلاش کنید.",
    );
  }
  return r.json();
}
export function CouponsPage({ token }: { token: string }) {
  const { state, surface } = useWorkspace();
  const [data, setData] = useState<Directory>(),
    [draft, setDraft] = useState<Coupon>(),
    [search, setSearch] = useState(""),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false),
    [key, setKey] = useState(crypto.randomUUID());
  const [preview, setPreview] = useState(""),
    [offer, setOffer] = useState(""),
    [shipping, setShipping] = useState("0");
  const [previewMethod, setPreviewMethod] = useState("");
  const [previewWallet, setPreviewWallet] = useState("0");
  const [previewError, setPreviewError] = useState("");
  const load = useCallback(async () => {
    setBusy(true);
    setError("");
    try {
      setData(await api<Directory>(token, ""));
    } catch (e) {
      setError(String((e as Error).message));
    } finally {
      setBusy(false);
    }
  }, [token]);
  useEffect(() => {
    if (surface !== "seller") void load();
  }, [load, surface]);
  useEffect(() => {
    setPreviewError("");
  }, [draft?.id]);
  if (surface === "seller")
    return <Alert severity="error">مدیریت کوپن مختص بک‌آفیس است.</Alert>;
  const permitted = (action: string) =>
    !!data?.permissions["commerce.coupons." + action];
  const change = <K extends keyof Coupon>(field: K, value: Coupon[K]) => {
    setDraft((d) => (d ? { ...d, [field]: value } : d));
    setKey(crypto.randomUUID());
    setPreview("");
  };
  const [editorTab, setEditorTab] = useState("rule");
  const editable = !!draft && permitted(draft.id ? "edit" : "create");
  const save = async () => {
    if (!draft || busy || !editable) return;
    if (
      [draft.starts_at, draft.ends_at].some(
        (value) => !!value && !validISOInstant(value),
      )
    ) {
      setError(
        "تاریخ و ساعت شروع یا پایان معتبر نیست؛ ورودی شمسی را اصلاح کنید.",
      );
      return;
    }
    setBusy(true);
    setError("");
    try {
      const { reserved: _, consumed: __, ...input } = draft;
      void _;
      void __;
      await api(token, "", input, key);
      setDraft(undefined);
      await load();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  const [searchDraft, setSearchDraft] = useState(search);
  const discount = (coupon: Coupon) => coupon.kind === "percent" ? coupon.value + "٪" : money(coupon.value);
  function startEdit(coupon: Coupon) {
    setEditorTab("rule");
    setDraft({ ...coupon, categories: [...coupon.categories] });
    setPreview("");
    setError("");
    setKey(crypto.randomUUID());
  }
  async function toggleActive(coupon: Coupon) {
    if (busy || !permitted("activate")) return;
    setBusy(true);
    setError("");
    try {
      await api(token, "/activate", { id: coupon.id, version: coupon.version, active: !coupon.active }, crypto.randomUUID());
      await load();
    } catch (problem) {
      setError((problem as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <PageHeader
        title="کدهای تخفیف"
        description="قانون نسخه‌دار؛ رزرو سهمیه همراه سفارش و ثبت سهم هزینه چریوا و فروشنده"
      />
      {!draft && error && <Alert severity="error">{error}</Alert>}
      <section className="coupon-directory">
        {!data ? (
          <p role="status">
            {busy ? "در حال دریافت کوپن‌ها…" : "فهرست دریافت نشد."}
          </p>
        ) : (
          <DataTable compactToolbar
            intro={<div className="dashboard-queue-heading"><h2>کوپن‌ها</h2></div>}
            empty="کد تخفیفی با این فیلترها پیدا نشد."
            recordRow={coupon => <WorkQueueRow icon={<PercentOutlined/>} title={<>{coupon.name} · <bdi>{coupon.code}</bdi></>}
              description={<>{discount(coupon)} · {targets[coupon.target]} · {(coupon.reserved ?? 0).toLocaleString("fa-IR")} رزرو · {(coupon.consumed ?? 0).toLocaleString("fa-IR")} مصرف</>}
              status={<Status value={coupon.active ? "success" : "inactive"} text={coupon.active ? "فعال" : "غیرفعال"}/>}
              action={<div className="work-row-actions">
                <Button variant="outlined" size="small" onClick={() => startEdit(coupon)}>ویرایش کوپن</Button>
                <WorkMenu label={"سایر عملیات " + coupon.code} items={[{ label: coupon.active ? "غیرفعال‌کردن" : "فعال‌کردن",
                  disabled: busy || !permitted("activate"), run: () => void toggleActive(coupon) }]}/>
              </div>}/>}
            actions={
              <CreateButton
                variant="contained"
                disabled={busy || !permitted("create")}
                onClick={() => {
                  setEditorTab("rule");
                  setDraft(empty());
                  setKey(crypto.randomUUID());
                  setPreview("");
                  setError("");
                }}
              >
                کد تخفیف جدید
              </CreateButton>
            }
            refresh={load}

            filters={<form className="work-filter-bar" onSubmit={event => {event.preventDefault();setSearch(searchDraft.trim());}}>
              <TextField size="small" placeholder="نام یا کد تخفیف" inputProps={{"aria-label":"جست‌وجوی کد تخفیف"}} value={searchDraft} onChange={event => setSearchDraft(event.target.value)}/>
              <Button type="submit" variant="outlined" size="small">جست‌وجو</Button>
            </form>}
            searchable={false}
            rows={data.items.filter((c) =>
              (c.name + " " + c.code)
                .toLowerCase()
                .includes(search.toLowerCase()),
            )}
            columns={[
              {
                title: "کد / عنوان",
                render: (c) => (
                  <>
                    <b dir="ltr">{c.code}</b>
                    <small>{c.name}</small>
                  </>
                ),
              },
              {
                title: "تخفیف",
                render: discount,
              },
              {
                title: "هدف / وضعیت",
                render: (c) => (
                  <>
                    {targets[c.target]}
                    <small>{c.active ? "فعال" : "غیرفعال"}</small>
                  </>
                ),
              },
              {
                title: "سهمیه",
                render: (c) => (
                  <>
                    {c.reserved} رزرو · {c.consumed} مصرف
                    <small>
                      {c.global_unlimited
                        ? "کل نامحدود"
                        : "کل " + c.global_limit}{" "}
                      ·{" "}
                      {c.user_unlimited
                        ? "هر مشتری نامحدود"
                        : "هر مشتری " + c.user_limit}
                    </small>
                  </>
                ),
              },

            ]}
          />
        )}
      </section>
      {draft && (
        <Dialog
          open
          maxWidth="md"
          fullWidth
          className="coupon-dialog"
          onClose={() => {
            if (!busy) setDraft(undefined);
          }}
        >
          <GuidedFormTitle>{draft.id ? "ویرایش کد تخفیف" : "کد تخفیف جدید"}</GuidedFormTitle>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void save();
            }}
          >
            <DialogContent className="coupon-form">
              {error && <Alert severity="error">{error}</Alert>}
<EditorTabs contained label="بخش‌های کد تخفیف" value={editorTab} onChange={setEditorTab} disabled={busy} panels={[
{ id: "rule", label: "قانون", content: <div className="coupon-tab-content"><fieldset disabled={!editable || busy}>
                <legend>تعریف قانون</legend>
                <TextField
                  label="کد کوپن"
                  value={draft.code}
                  required
                  inputProps={{
                    dir: "ltr",
                    maxLength: 64,
                    pattern: "[A-Za-z0-9][A-Za-z0-9\\-]{2,63}",
                  }}
                  onChange={(e) => change("code", e.target.value)}
                />
                <TextField
                  label="عنوان کوپن"
                  value={draft.name}
                  required
                  inputProps={{ maxLength: 120 }}
                  onChange={(e) => change("name", e.target.value)}
                />
                <div className="coupon-choices">
                  <OptionSelect
                    label="نوع تخفیف"
                    multiple={false}
                    options={(["percent", "fixed"] as const).map((k) => ({
                      id: String(k),
                      name: k === "percent" ? "درصدی" : "مبلغ ثابت تومان",
                      selected: draft.kind === k,
                      disabled: false,
                      onSelect: () => {
                        change("kind", k);
                        change("cap_toman", "0");
                      },
                    }))}
                  />
                </div>
                <TextField
                  label={
                    draft.kind === "percent"
                      ? "درصد تخفیف"
                      : "مبلغ ثابت (تومان)"
                  }
                  value={draft.value}
                  required
                  inputProps={{ inputMode: "decimal" }}
                  onChange={(e) => change("value", e.target.value)}
                />
                <div className="coupon-choices">
                  <OptionSelect
                    label="هدف تخفیف"
                    multiple={false}
                    options={Object.entries(targets).map(([k, n]) => ({
                      id: String(k),
                      name: String("" + n + ""),
                      selected: draft.target === k,
                      disabled: false,
                      onSelect: () => change("target", k as Coupon["target"]),
                    }))}
                  />
                </div>
                <TextField
                  label="حداقل مبلغ مبنا (تومان)"
                  value={draft.min_toman}
                  onChange={(e) => change("min_toman", e.target.value)}
                />
                <TextField
                  label="حداکثر مبلغ مبنا (۰ = نامحدود)"
                  value={draft.max_toman}
                  onChange={(e) => change("max_toman", e.target.value)}
                />
                {draft.kind === "percent" && (
                  <TextField
                    label="سقف تخفیف تومان (۰ = بدون سقف)"
                    value={draft.cap_toman}
                    onChange={(e) => change("cap_toman", e.target.value)}
                  />
                )}
                <p>
                  مبنای درصد و بازه: مبلغ واجد شرایط پس از تخفیف مستقیم و
                  مارکاپ، پیش از خود کوپن. روش‌های نقدی فعلی مارکاپ ندارند.
                  ارسال فقط برای فروشگاه‌های دارای کالای واجد شرایط پوشش داده
                  می‌شود.
                </p>
              </fieldset></div> },
{ id: "scope", label: "فروش و فروشگاه", content: <div className="coupon-tab-content"><fieldset disabled={!editable || busy} className="coupon-scope">
                <legend>محدودیت روش فروش، پرداخت و فروشگاه</legend>
                <p>
                  انتخاب خالی یعنی بدون محدودیت همان بخش. انتخاب‌های داخل هر بخش
                  «یا» و میان بخش‌ها «و» هستند. کوپن وابسته به روش پرداخت/درگاه
                  به سهم واقعی مثبت از همان روش در همین خرید نیاز دارد؛ کیف پول
                  کامل واجد شرایط نیست.
                </p>
                <MultiChoiceField
                  label="روش‌های فروش مجاز"
                  value={draft.sale_method_ids ?? []}
                  options={data?.choices.sales ?? []}
                  disabled={!editable || busy}
                  onChange={(ids) => change("sale_method_ids", ids)}
                />
                <MultiChoiceField
                  label="روش‌های پرداخت یا درگاه‌های مجاز"
                  value={(draft.payment_targets ?? []).map(
                    (p) => p.kind + ":" + p.id,
                  )}
                  options={(data?.choices.payments ?? []).map((p) => ({
                    id: p.kind + ":" + p.id,
                    name: p.name,
                  }))}
                  disabled={!editable || busy}
                  onChange={(ids) =>
                    change(
                      "payment_targets",
                      ids.map((value) => {
                        const pos = value.indexOf(":");
                        return {
                          kind: value.slice(0, pos) as "method" | "gateway",
                          id: value.slice(pos + 1),
                        };
                      }),
                    )
                  }
                />
                <MultiChoiceField
                  label="فروشگاه‌های مشمول"
                  value={draft.store_ids ?? []}
                  options={data?.choices.stores ?? []}
                  disabled={!editable || busy}
                  onChange={(ids) => change("store_ids", ids)}
                />
                <p>
                  در سبد مشترک فقط کالاها و/یا ارسال فروشگاه‌های مشمول مطابق هدف
                  کد تخفیف می‌گیرند. درگاه‌های با اتصال آماده‌نشده صرفاً قابل
                  پیکربندی‌اند و پرداخت واقعی با آن‌ها هنوز فعال نیست.
                </p>
              </fieldset></div> },
{ id: "catalog", label: "دسته‌ها", content: <div className="coupon-tab-content"><fieldset disabled={!editable || busy} className="coupon-scope">
                <legend>دسته‌ها و زیرشاخه‌ها</legend>
                <label>
                  <Checkbox
                    checked={draft.all_categories}
                    onChange={(e) => {
                      change("all_categories", e.target.checked);
                      change("categories", []);
                    }}
                  />
                  همه دسته‌ها
                </label>
                {!draft.all_categories && (
                  <MultiChoiceField
                    label="دسته‌های مشمول"
                    value={draft.categories}
                    options={(state.categories ?? [])
                      .filter((c) => !c.archived)
                      .map((c) => ({ id: c.id, name: c.name }))}
                    disabled={!editable || busy}
                    onChange={(ids) => change("categories", ids)}
                  />
                )}
              </fieldset></div> },
{ id: "limits", label: "زمان و سهمیه", content: <div className="coupon-tab-content"><fieldset disabled={!editable || busy}>
                <legend>زمان و سهمیه</legend>
                <p>
                  تاریخ‌ها شمسی و ساعت‌ها به وقت تهران هستند؛ بدون زمان یعنی
                  بدون محدودیت همان طرف بازه.
                </p>
                {(["starts_at", "ends_at"] as const).map((field) => (
                  <PersianDateField
                    key={field}
                    label={
                      field === "starts_at" ? "شروع اعتبار" : "پایان اعتبار"
                    }
                    dateTime
                    value={draft[field] ?? ""}
                    onChange={(value) => change(field, value || null)}
                  />
                ))}
                <label>
                  <Checkbox
                    checked={draft.global_unlimited}
                    onChange={(e) => {
                      change("global_unlimited", e.target.checked);
                      change("global_limit", e.target.checked ? 0 : 1);
                    }}
                  />
                  سهمیه کل نامحدود
                </label>
                {!draft.global_unlimited && (
                  <TextField
                    label="سهمیه کل"
                    type="number"
                    value={draft.global_limit}
                    inputProps={{ min: 1, step: 1, max: 1000000000 }}
                    onChange={(e) =>
                      change("global_limit", Number(e.target.value))
                    }
                  />
                )}
                <label>
                  <Checkbox
                    checked={draft.user_unlimited}
                    onChange={(e) => {
                      change("user_unlimited", e.target.checked);
                      change("user_limit", e.target.checked ? 0 : 1);
                    }}
                  />
                  سهمیه هر مشتری نامحدود
                </label>
                {!draft.user_unlimited && (
                  <TextField
                    label="سهمیه هر مشتری"
                    type="number"
                    value={draft.user_limit}
                    inputProps={{ min: 1, step: 1, max: 1000000000 }}
                    onChange={(e) =>
                      change("user_limit", Number(e.target.value))
                    }
                  />
                )}
              </fieldset></div> },
{ id: "funding", label: "تأمین هزینه", content: <div className="coupon-tab-content"><fieldset disabled={!editable || busy}>
                <legend>تأمین هزینه</legend>
                <ChoiceField
                  label="تأمین‌کننده هزینه"
                  value={
                    draft.platform_bps === 10000
                      ? "platform"
                      : draft.platform_bps === 0
                        ? "seller"
                        : "shared"
                  }
                  options={[
                    { id: "platform", name: "چریوا" },
                    { id: "seller", name: "فروشنده" },
                    { id: "shared", name: "ترکیبی" },
                  ]}
                  onChange={(value) =>
                    change(
                      "platform_bps",
                      value === "platform"
                        ? 10000
                        : value === "seller"
                          ? 0
                          : 5000,
                    )
                  }
                />
                <TextField
                  label="سهم چریوا (درصد)"
                  type="number"
                  value={draft.platform_bps / 100}
                  inputProps={{ min: 0, max: 100, step: 0.01 }}
                  onChange={(e) =>
                    change(
                      "platform_bps",
                      Math.round(Number(e.target.value) * 100),
                    )
                  }
                />
                <p>
                  باقی سهم فروشنده است؛ جمع سهم‌ها در snapshot خرید ثبت می‌شود.
                </p>
              </fieldset>
              <label>
                <Checkbox
                  disabled={!editable || busy || !permitted("activate")}
                  checked={draft.active}
                  onChange={(e) => change("active", e.target.checked)}
                />
                کوپن فعال باشد
              </label>
              <Alert severity="info">
                <strong>خلاصهٔ کد {draft.code || "جدید"}</strong>
                <div>{draft.kind === "percent" ? draft.value + "٪" : money(draft.value)} برای {targets[draft.target]}</div>
                <div>{draft.all_categories ? "همهٔ دسته‌ها" : draft.categories.length.toLocaleString("fa-IR") + " دسته"} · {draft.store_ids?.length ? draft.store_ids.length.toLocaleString("fa-IR") + " فروشگاه" : "همهٔ فروشگاه‌ها"}</div>
              </Alert></div> },
...(draft.id ? [{id:"preview",label:"پیش‌نمایش",content:<div className="coupon-tab-content"><fieldset disabled={busy}>
                  <legend>پیش‌نمایش قانون ذخیره‌شده</legend>
                  <p>
                    تغییرات فرم ابتدا ذخیره شوند. این محاسبه سهمیه رزرو نمی‌کند
                    و فعال بودن را نادیده می‌گیرد.
                  </p>
                  <ChoiceField
                    label="عرضه برای آزمون"
                    value={offer}
                    options={(state.offers ?? [])
                      .filter((o) => o.price > 0)
                      .map((o) => ({
                        id: o.id,
                        name:
                          (state.products?.find((p) => p.id === o.product_id)
                            ?.name ?? "محصول") +
                          " · " +
                          (state.variants
                            ?.find((v) => v.id === o.variant_id)
                            ?.values.map((v) => v.value)
                            .join(" / ") || "بدون محور") +
                          " · " +
                          (state.stores?.find((s) => s.id === o.store_id)
                            ?.name ?? "فروشگاه") +
                          " · عرضه " +
                          recordNumber(state, "offer", o.id),
                      }))}
                    onChange={(value) => {
                      setOffer(value);
                      setPreview("");
                    }}
                  />
                  <ChoiceField
                    label="روش پرداخت آزمون"
                    value={previewMethod}
                    clearLabel="بدون تأمین وجه بیرونی"
                    options={(data?.choices.payments ?? []).filter(
                      (p) => p.kind === "method",
                    )}
                    onChange={(value) => {
                      setPreviewMethod(value);
                      setPreview("");
                    }}
                  />
                  <TextField
                    label="اعتبار قبلی کیف پول در آزمون (تومان)"
                    value={previewWallet}
                    onChange={(e) => {
                      setPreviewWallet(e.target.value);
                      setPreview("");
                    }}
                  />
                  <TextField
                    label="هزینه ارسال آزمون (تومان)"
                    value={shipping}
                    onChange={(e) => {
                      setShipping(e.target.value);
                      setPreview("");
                    }}
                  />
                  <Button
                    disabled={!offer}
                    onClick={async () => {
                      setBusy(true);
                      setError("");
                      setPreview("");
                      setPreviewError("");
                      try {
                        const v = await api<Record<string, string>>(
                          token,
                          "/preview",
                          {
                            coupon_id: draft.id,
                            offer_id: offer,
                            quantity: 1,
                            shipping_toman: shipping,
                            payment_method_id: previewMethod,
                            wallet_toman: previewWallet,
                          },
                        );
                        setPreview(
                          `تخفیف ${money(v.discount_toman)}؛ نهایی ${money(v.total_toman)}`,
                        );
                      } catch (e) {
                        setPreviewError((e as Error).message);
                      } finally {
                        setBusy(false);
                      }
                    }}
                  >
                    محاسبه پیش‌نمایش
                  </Button>
                  {preview && <Alert severity="success">{preview}</Alert>}
                  {previewError && (
                    <Alert severity="error">{previewError}</Alert>
                  )}
                </fieldset></div>}] : []),
]}/>
            </DialogContent>
            <DialogActions>
              <Button disabled={busy} onClick={() => setDraft(undefined)}>
                بستن
              </Button>
              <Button
                disabled={busy || !editable}
                type="submit"
                variant="contained"
              >
                ذخیرهٔ کد تخفیف
              </Button>
            </DialogActions>
          </form>
        </Dialog>
      )}
    </>
  );
}
