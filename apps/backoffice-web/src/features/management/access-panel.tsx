import { GuidedFormTitle } from "../../shared/section-help";
import { CreateButton } from "../../shared/create-button";
import { ChoiceField, MultiChoiceField } from "../../shared/option-select";
import { OptionSelect } from "../../shared/option-select";
import { useRef, useState } from "react";
import {
  Alert,
  Button,
  Checkbox,
  Chip,
  Dialog,
  DialogContent,
  DialogActions,
  TextField,
} from "@mui/material";
import type { CustomRole, RoleScope } from "../../shared/types";
import { useWorkspace } from "../../shared/workspace";
import { DataTable, PageHeader } from "../../shared/components";
const names: Record<string, string> = {
  "catalog.cancellation.set": "مدیریت سیاست انصراف اختیاری دسته، محصول و تنوع",
  "stores.shipping.read": "مشاهدهٔ روش‌ها و نسخه‌های حمل فروشگاه",
  "stores.shipping.write": "انتساب و درخواست نسخهٔ اختصاصی حمل فروشگاه",
  "stores.shipping.review": "بررسی و انتشار نسخهٔ اختصاصی حمل فروشگاه",
  "category.axes.convert": "تبدیل کنترل‌شده محورهای تنوع",
  "stores.eligibility.write": "مدیریت مجوز دسته و روش فروش فروشگاه",
  "stores.preparation.read": "مشاهدهٔ وقفه و تقویم همین فروشگاه",
  "stores.preparation.write": "ویرایش وقفه و تقویم فروشگاه",
  "stores.read": "مشاهده پروفایل خصوصی فروشگاه‌ها",
  "stores.write": "ایجاد و ویرایش پروفایل فروشگاه",
  "stores.members.read": "مشاهده اعضای متصل به فروشگاه",
  "stores.media.write": "بارگذاری و حذف تصویر فروشگاه",
  "users.read": "مشاهده فهرست کاربران",
  "users.write": "ایجاد و ویرایش کاربران",
  "users.password.reset": "تعیین و بازنشانی رمز موقت",
  "grid.export": "خروجی Excel گرید",
  "workspace.read": "مشاهده بک‌آفیس",
  "finance.read": "مشاهده مالی",
  "finance.record": "ثبت مالی",
  "finance.approve": "تأیید مالی",
  "commerce.sales.read": "مشاهده روش فروش",
  "commerce.sales.write": "تنظیم روش فروش",
  "offers.read": "مشاهده عرضه‌ها",
  "stock.write": "ویرایش موجودی",
  "offers.create": "ایجاد عرضه",
  "offers.price.write": "ویرایش قیمت عرضه",
  "orders.read": "مشاهده سفارش فروشگاه",
  "orders.operate": "پردازش، تأمین و ارسال سفارش",
  "orders.requests.write": "ثبت درخواست کنسلی یا مرجوعی از طرف مشتری",
  "orders.requests.review": "رسیدگی کنسلی، دریافت و بازرسی مرجوعی",
  "orders.receive": "تأیید دریافت مشتری؛ مستقل از پردازش و ارسال",
  "orders.correct": "اصلاح مشخصات ارسال با دلیل مدیریتی",
  "products.content.write": "ویرایش محتوای فروشگاه",
};
const words: Record<string, string> = {
  commerce: "خرید و مالی",
  wallet: "کیف پول",
  credit: "شارژ اعتبار",
  coupons: "کد تخفیف",
  activate: "فعال‌سازی",
  create: "ایجاد",
  edit: "ویرایش",
  settings: "تنظیمات",
  payment: "پرداخت",
  shipping: "ارسال",
  geography: "استان و شهر",
  business: "تقویم کسب‌وکار",
  orders: "سفارش‌ها",
  confirm: "تأیید",
  deposits: "واریزها",
  review: "بررسی و تأیید",
  refunds: "بازپرداخت‌ها",
  resolve: "رسیدگی",
  store: "فروشگاه",
  content: "محتوا",
  policy: "سیاست",
  set: "تنظیم",
  product: "محصول",
  category: "دسته‌بندی",
  publish: "انتشار",
  banner: "بنر",
  save: "ذخیره",
  media: "رسانه",
  remove: "حذف",
  icon: "تصویر آیکن",
  brand: "برند",
  attribute: "خصوصیت",
  groups: "گروه‌ها",
  update: "ویرایش",
  delete: "حذف",
  bindings: "انتساب خصوصیات",
  card: "کارت",
  limit: "حداکثر",
  sales: "فروش",
  window: "بازه آمار",
  variant: "تنوع",
  offer: "عرضه",
  price: "قیمت",
  stock: "موجودی",
  homepage: "صفحه اصلی",
  catalog: "کاتالوگ",
  toggle: "تغییر وضعیت",
  archive: "بایگانی",
  reject: "رد",
  case: "پرونده پشتیبانی",
  start: "شروع رسیدگی",
  close: "بستن",
  refund: "بازپرداخت",
  assign: "ارجاع",
  order: "سفارش",
  deliver: "ثبت تحویل",
  transfer: "انتقال مالی",
  rule: "قانون قیمت",
  notification: "اعلان",
  retry: "تلاش مجدد",
  read: "مشاهده",
  write: "ویرایش",
};
export const permissionName = (key: string) =>
  names[key] ??
  key
    .split(/[.-]/)
    .map((part) => words[part] ?? part)
    .join(" / ");
export function RolesPage() {
  const { state, role, execute } = useWorkspace();
  const access = state.access;
  const [draft, setDraft] = useState<CustomRole>(),
    [confirmDelete, setConfirmDelete] = useState(false),
    [scopeFilter, setScopeFilter] = useState(""),
    [error, setError] = useState(""),
    [busy, setBusy] = useState(false);
  const keys = useRef(new Map<string, string>());
  if (role !== "super-admin" || !access)
    return (
      <Alert severity="warning">مدیریت نقش‌ها فقط برای ادمین مجاز است.</Alert>
    );
  async function run(action: string, value: CustomRole) {
    if (busy) return;
    setError("");
    setBusy(true);
    const body = {
      action,
      target: value.id,
      version: value.version,
      name: value.name,
      scope: value.scope,
      permissions: value.permissions,
    };
    const signature = JSON.stringify(body);
    let key = keys.current.get(signature);
    if (!key) {
      key = crypto.randomUUID();
      keys.current.set(signature, key);
    }
    try {
      await execute({ ...body, idempotency_key: key });
      keys.current.delete(signature);
      setConfirmDelete(false);
      setDraft(undefined);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  const roles = access.roles ?? [];
  const used = (id: string) =>
    (access.grants ?? []).filter((g) => g.role_id === id).length;
  const scopes: { id: RoleScope; name: string }[] = [
    { id: "global", name: "بک‌آفیس" },
    { id: "store", name: "فروشگاه" },
  ];
  const registry = draft ? (access.registry[draft.scope] ?? []) : [];
  return (
    <>
      <PageHeader
        title="نقش‌ها و مجوزها"
        description="تعریف نقش مستقل از انتساب است؛ برای اختصاص نقش به یک حساب، فرم کاربران را باز کنید."
      />
      <div className="work-record-overview"><dl className="work-record-facts"><div><dt>نقش سراسری</dt><dd>مجوز کار با بک‌آفیس</dd></div><div><dt>نقش فروشگاه</dt><dd>مجوز کار فقط برای فروشگاهی که نقش به آن داده شده است</dd></div></dl></div>
      <section className="panel">
        <DataTable
          actions={
            <CreateButton
              variant="contained"
              onClick={() => {
                setDraft({
                  id: "",
                  name: "",
                  scope: "global",
                  permissions: [],
                  version: 0,
                });
                setError("");
              }}
            >
              نقش جدید
            </CreateButton>
          }
          refresh={true}
          rows={scopeFilter ? roles.filter(role => role.scope === scopeFilter) : roles}
          compactToolbar
          filters={<div className="work-filter-bar"><ChoiceField compact label="محدودهٔ نقش" clearLabel="همهٔ نقش‌ها"
            value={scopeFilter} options={scopes} onChange={setScopeFilter}/></div>}
          columns={[
            { title: "نام نقش", render: (r) => <b>{r.name}</b> },
            {
              title: "محدوده",
              render: (r) => (r.scope === "global" ? "بک‌آفیس" : "فروشگاه"),
            },
            { title: "تعداد مجوز", render: (r) => r.permissions.length },
            { title: "انتساب فعال", render: (r) => used(r.id) },
            {
              title: "عملیات",
              render: (r) => (
                <Button
                  onClick={() => {
                    setDraft({ ...r, permissions: [...r.permissions] });
                    setError("");
                  }}
                >
                  مشاهده و ویرایش نقش
                </Button>
              ),
            },
          ]}
        />
      </section>
      {draft && (
        <Dialog
          open
          fullWidth
          maxWidth="md"
          onClose={() => {
            if (!busy) {
              setConfirmDelete(false);
              setDraft(undefined);
            }
          }}
        >
          <GuidedFormTitle section="role-editor">{draft.id ? "ویرایش نقش" : "تعریف نقش"}</GuidedFormTitle>
          <DialogContent className="user-editor work-role-editor">
            {error && <Alert severity="error">{error}</Alert>}
            <div className="compact-editor-grid">
            <TextField
              fullWidth size="small"
              label="نام نقش"
              value={draft.name}
              disabled={busy}
              inputProps={{ maxLength: 160 }}
              onChange={(e) => setDraft({ ...draft, name: e.target.value })}
            />
            <ChoiceField
              label="محدوده نقش"
              value={draft.scope}
              options={scopes}
              disabled={busy || !!draft.id}
              onChange={(scope) =>
                setDraft({
                  ...draft,
                  scope: scope as RoleScope,
                  permissions: [],
                })
              }
            />

            </div>
            <section className="compact-editor-box work-content-body">
            <h3>اختیارهای این نقش</h3>
            <p>{draft.scope === "store" ? "اختیارهای انتخاب‌شده فقط برای فروشگاهِ محل انتساب اعمال می‌شوند." : "اختیارهای انتخاب‌شده در بک‌آفیس اعمال می‌شوند."}</p>

            <MultiChoiceField
              label="مجوزهای نقش" compactSummary
              value={draft.permissions}
              options={registry.map((p) => ({
                id: p,
                name: permissionName(p),
              }))}
              disabled={busy}
              onChange={(permissions) => setDraft({ ...draft, permissions })}
            />
            </section>
            {draft.id && (
              <p>
                این نقش {used(draft.id).toLocaleString("fa-IR")} انتساب دارد؛
                نقش در حال استفاده حذف نمی‌شود.
              </p>
            )}
          </DialogContent>
          <DialogActions>
            <Button disabled={busy} onClick={() => {setConfirmDelete(false); setDraft(undefined);}}>
              انصراف
            </Button>
            {draft.id && (
              <Button
                color="error"
                disabled={busy || used(draft.id) > 0}
                onClick={() => {setError(""); setConfirmDelete(true);}}
              >
                حذف نقش بدون انتساب
              </Button>
            )}
            <Button
              variant="contained"
              disabled={busy || !draft.name.trim() || !draft.permissions.length}
              onClick={() =>
                void run(draft.id ? "role.update" : "role.create", draft)
              }
            >
              ذخیره نقش
            </Button>
          </DialogActions>
          {confirmDelete && <Dialog open fullWidth maxWidth="xs" onClose={() => !busy && setConfirmDelete(false)}>
            <GuidedFormTitle section="role-editor">حذف نقش</GuidedFormTitle>
            <DialogContent className="compact-editor-stack">
              <p>نقش «{draft.name}» از فهرست حذف می‌شود. هیچ کاربری به این نقش منتسب نیست.</p>
              {error && <Alert severity="error">{error}</Alert>}
            </DialogContent>
            <DialogActions>
              <Button disabled={busy} onClick={() => setConfirmDelete(false)}>انصراف</Button>
              <Button color="error" variant="contained" disabled={busy || used(draft.id) > 0}
                onClick={() => void run("role.delete", draft)}>
                تأیید حذف نقش
              </Button>
            </DialogActions>
          </Dialog>}
        </Dialog>
      )}
    </>
  );
}
