import { catalogID, catalogReference } from "../../shared/catalog-links";
import { SettingsOutlined, EventAvailableOutlined, PeopleAltOutlined } from "@mui/icons-material";
import { WorkTopics } from "../../shared/workspace-layout";
import { SectionHelp } from "../../shared/section-help";
import { TaskSteps } from "../../shared/task-steps";
import { recordNumber } from "../../shared/format";
import { CreateButton } from "../../shared/create-button";
import { EditorTabs } from "../../shared/editor-tabs";
import { ChoiceField, MultiChoiceField } from "../../shared/option-select";
import { FilterPanel } from "../../shared/filter-panel";
import { OptionSelect } from "../../shared/option-select";
import { StoreEligibilityEditor } from "./store-eligibility-editor";
import { StoreOrderAlerts } from "./store-order-alerts";
import { StorePaymentsPanel } from "./store-payments-panel";
import { StoreShippingPanel } from "../commerce/store-shipping-page";
import { useEffect, useRef, useState } from "react";
import {
  Alert,
  Button,
  Checkbox,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  LinearProgress,
  TextField,
} from "@mui/material";
import { StorefrontOutlined } from "@mui/icons-material";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useSearchParams } from "react-router-dom";
import { useWorkspace } from "../../shared/workspace";
import { ApiError } from "../../shared/api";
import { DataTable, PageHeader } from "../../shared/components";
import type {
  Store,
  StoreProfile,
  StoreSaleMethodChoice,
} from "../../shared/types";
import type { Province } from "../../../../../packages/commerce-client/types";

type StoreMember = {
  user_id: string;
  name: string;
  active: boolean;
  roles: string[];
};
type ManagedStore = Store & { version: number; members?: StoreMember[] };
type Filter = {
  name: string;
  active: string;
  province: string;
  city: string;
  member: string;
  sales_method: string;
};
type Directory = {
  can_eligibility: boolean;
  sales_methods: StoreSaleMethodChoice[];
  rows: ManagedStore[];
  total: number;
  page: number;
  size: number;
  can_write: boolean;
  can_media: boolean;
  can_members: boolean;
  can_users: boolean;
  geography: Province[];
};
const defaults: Filter = {
  name: "",
  active: "",
  province: "",
  city: "",
  member: "",
  sales_method: "",
};
const apiRoot =
  (import.meta.env.VITE_API_BASE_URL ?? "") + "/backoffice/stores";
async function request<T>(
  token: string,
  path: string,
  data?: unknown,
  key?: string,
  method = "POST",
  signal?: AbortSignal,
): Promise<T> {
  const r = await fetch(apiRoot + path, {
    method,
    signal,
    cache: "no-store",
    headers: {
      Authorization: `Bearer ${token}`,
      ...(data instanceof FormData
        ? {}
        : { "Content-Type": "application/json" }),
      ...(key ? { "Idempotency-Key": key } : {}),
    },
    body:
      data instanceof FormData
        ? data
        : data === undefined
          ? undefined
          : JSON.stringify(data),
  });
  if (!r.ok) {
    const body = await r.json().catch(() => null);
    throw new ApiError(r.status, body?.code);
  }
  return (
    r.headers.get("Content-Type")?.includes("image/") ? r.blob() : r.json()
  ) as Promise<T>;
}
const message = (e: unknown) =>
  e instanceof Error ? e.message : "ذخیره انجام نشد؛ دوباره تلاش کنید.";
function StorePhoto({ row, token }: { row: ManagedStore; token: string }) {
  const [src, setSrc] = useState("");
  useEffect(() => {
    let alive = true,
      url = "";
    setSrc("");
    if (row.profile?.image_id)
      void request<Blob>(
        token,
        `/${encodeURIComponent(row.id)}/image`,
        undefined,
        undefined,
        "GET",
      )
        .then((blob) => {
          url = URL.createObjectURL(blob);
          if (alive) setSrc(url);
          else URL.revokeObjectURL(url);
        })
        .catch(() => {});
    return () => {
      alive = false;
      if (url) URL.revokeObjectURL(url);
    };
  }, [row.id, row.profile?.image_id, token]);
  return src ? (
    <img
      className="store-photo"
      src={src}
      alt={`تصویر ${row.name}`}
      onError={() => setSrc("")}
    />
  ) : (
    <span
      className="store-photo fallback"
      aria-label={`تصویر پیش‌فرض ${row.name}`}
    >
      <StorefrontOutlined />
    </span>
  );
}
export function StoresPage() {
  const { authToken, can } = useWorkspace(),
    cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const linkedStore = catalogID("s", params.get("store") ?? "");
  const linkedOpened = useRef("");
  const [draft, setDraft] = useState(defaults),
    [filter, setFilter] = useState(defaults),
    [page, setPage] = useState(0),
    [size, setSize] = useState(20),
    [editing, setEditing] = useState<ManagedStore | "new">();
  const query = useQuery<Directory>({
    queryKey: ["managed-stores", authToken, filter, page, size, linkedStore],
    placeholderData: (old) => old,
    queryFn: ({ signal }) =>
      request<Directory>(
        authToken,
        "/query",
        {
          filter: {
            ...filter,
            id: linkedStore ?? undefined,
            page: linkedStore ? 0 : page,
            size,
          },
        },
        undefined,
        "POST",
        signal,
      ),
  });
  const data = query.data;
  useEffect(() => {
    if (!linkedStore) {
      linkedOpened.current = "";
      return;
    }
    const row = data?.rows.find((store) => store.id === linkedStore);
    if (row && linkedOpened.current !== linkedStore) {
      linkedOpened.current = linkedStore;
      setEditing(row);
    }
  }, [linkedStore, data]);
  const closeEditing = () => {
    setEditing(undefined);
    if (linkedStore) {
      const next = new URLSearchParams(params);
      next.delete("store");
      next.delete("tab");
      setParams(next, { replace: true });
    }
  };
  const refresh = () => {
    void cache.invalidateQueries({ queryKey: ["managed-stores"] });
    void cache.invalidateQueries({ queryKey: ["workspace"] });
    void cache.invalidateQueries({ queryKey: ["product"] });
    void cache.invalidateQueries({ queryKey: ["variant-resolution"] });
  };
  if (query.isError && !data)
    return (
      <Alert
        severity="error"
        action={<Button onClick={() => void query.refetch()}>تلاش مجدد</Button>}
      >
        {message(query.error)}
      </Alert>
    );
  return (
    <>
      <PageHeader
        title="فروشگاه‌ها و دسترسی"
        description="فروشگاه‌ها، اعضا، مجوزها و روزهای کاری را از همین بخش پیدا کنید."
        areaNavigation={false}
      />

      {!linkedStore && <WorkTopics label="بخش‌های مدیریت فروشگاه" items={[
        ...(can("users.read", "management") ? [{ to: "/users", label: "کاربران و نقش‌ها", description: "عضویت فروشگاه و دسترسی سراسری", icon: <PeopleAltOutlined/> }] : []),
        { to: "/store-preparation", label: "وقفه و تقویم", description: "زمان آماده‌سازی و روزهای کاری هر فروشگاه", icon: <EventAvailableOutlined/> },
        ...(can("stores.shipping.read", "management") && can("commerce.settings.read","management") ? [{ to: "/shipping?tab=stores", label: "تنظیمات ارسال", description: "روش عمومی و تغییرات اختصاصی فروشگاه‌ها", icon: <SettingsOutlined/> }] : []),
      ]}/>}
      {linkedStore &&
        query.isSuccess &&
        !query.isFetching &&
        !data?.rows.some((store) => store.id === linkedStore) && (
          <Alert severity="warning">
            فروشگاه در دسترس نیست یا مجوز مشاهدهٔ آن را ندارید.
            <Button onClick={closeEditing}>نمایش همهٔ فروشگاه‌ها</Button>
          </Alert>
        )}
      <section className="panel store-directory">
        {query.isFetching && <LinearProgress aria-label="دریافت فروشگاه‌ها" />}
        {query.isError && (
          <Alert severity="error">{message(query.error)}</Alert>
        )}
        {data && (
          <fieldset className="store-grid-region" disabled={query.isFetching}>
            <DataTable
              actions={
                <CreateButton
                  variant="contained"
                  disabled={!data?.can_write}
                  onClick={() => {
                    closeEditing();
                    setEditing("new");
                  }}
                >
                  فروشگاه جدید
                </CreateButton>
              }
              refresh={() => query.refetch({ throwOnError: true })}
              filters={<>
<form className="work-filter-bar" onSubmit={event=>{event.preventDefault();setFilter({...draft});setPage(0);}}>
  <TextField placeholder="نام فروشگاه" inputProps={{"aria-label":"جست‌وجوی فروشگاه"}} value={draft.name} onChange={event=>setDraft({...draft,name:event.target.value})}/>
  <Button type="submit" variant="outlined">جست‌وجو</Button>
</form>

                <FilterPanel title="فیلترهای بیشتر">
                  <form
                    className="user-filter-form"
                    onSubmit={(e) => {
                      e.preventDefault();
                      if (JSON.stringify(filter) === JSON.stringify(draft))
                        void query.refetch();
                      else setFilter({ ...draft });
                      setPage(0);
                    }}
                  >
                    <h2 className="filter-panel-title">فیلترهای فروشگاه</h2>
                    <div className="user-form-grid">
                      {(
                        [
                          ["name", "نام فروشگاه"],
                          ["city", "شهر"],
                          ["member", "عضو فروشگاه"],
                        ] as const
                      )
                        .filter(([key]) => key !== "member" || data?.can_members)
                        .map(([key, label]) => (
                          <TextField
                            key={key}
                            size="small"
                            label={`فیلتر ${label}`}
                            value={draft[key]}
                            onChange={(e) =>
                              setDraft({ ...draft, [key]: e.target.value })
                            }
                          />
                        ))}
                      <div
                        className="toolbar"
                        role="group"
                        aria-label="فیلتر وضعیت فروشگاه"
                      >
                        <OptionSelect
                          label={"فیلتر وضعیت فروشگاه"}
                          multiple={false}
                          options={[
                            ["", "همه وضعیت‌ها"],
                            ["true", "فعال"],
                            ["false", "غیرفعال"],
                          ].map(([id, name]) => ({
                            id: String(id),
                            name: String("" + name + ""),
                            selected: draft.active === id,
                            disabled: false,
                            onSelect: () => setDraft({ ...draft, active: id }),
                          }))}
                        />
                      </div>
                      <ChoiceField
                        label="استان"
                        value={draft.province}
                        clearLabel="همه استان‌ها"
                        options={(data?.geography ?? []).map((p) => ({
                          id: p.name,
                          name: p.name,
                        }))}
                        onChange={(province) => setDraft({ ...draft, province })}
                      />
                      <ChoiceField
                        label="روش فروش"
                        value={draft.sales_method}
                        clearLabel="همه روش‌ها"
                        options={(data?.sales_methods ?? []).map((m) => ({
                          id: m.id,
                          name: m.name,
                        }))}
                        onChange={(sales_method) =>
                          setDraft({ ...draft, sales_method })
                        }
                      />
                    </div>
                    <div className="toolbar">
                      <Button
                        variant="contained"
                        type="submit"
                        disabled={query.isFetching}
                      >
                        جست‌وجو
                      </Button>
                      <Button
                        onClick={() => {
                          setDraft(defaults);
                          setFilter(defaults);
                          setPage(0);
                        }}
                      >
                        پاک‌کردن فیلترهای فروشگاه
                      </Button>
                    </div>
                  </form>
                </FilterPanel></>
              }
              rows={data.rows}
              remote={{
                filterKey: JSON.stringify(filter),
                controls: {
                  page: data.page,
                  pages: Math.max(1, Math.ceil(data.total / data.size)),
                  size: data.size,
                  total: data.total,
                  setPage,
                  setSize,
                },
                exportRows: async (ids, signal) =>
                  (
                    await request<Directory>(
                      authToken,
                      "/export",
                      { filter, ids: ids ?? [] },
                      undefined,
                      "POST",
                      signal,
                    )
                  ).rows,
              }}
              columns={[
                {
                  title: "فروشگاه",
                  render: (s) => (
                    <div className="catalog-name">
                      <StorePhoto row={s} token={authToken} />
                      <div>
                        <b>{s.name}</b>
                        <small>
                          {s.model === "independent"
                            ? "کاتالوگ مستقل"
                            : "کاتالوگ مشترک"}
                        </small>
                      </div>
                    </div>
                  ),
                },
                {
                  title: "وضعیت",
                  render: (s) => (s.active ? "فعال" : "غیرفعال"),
                },
                {
                  title: "موقعیت",
                  render: (s) =>
                    [s.profile?.province, s.city].filter(Boolean).join(" / ") ||
                    "ثبت نشده",
                },
                {
                  title: "اعضا",
                  render: (s) =>
                    data.can_members
                      ? (s.members ?? []).map((m) => m.name).join("، ") ||
                        "بدون عضو"
                      : "بدون دسترسی مشاهده اعضا",
                },
                {
                  title: "عملیات",
                  render: (s) => (
                    <>
                      <Button onClick={() => setEditing(s)}>
                        مشاهده و ویرایش
                      </Button>
                      {can("stores.shipping.read", "management") && (
                        <Button
                          component={Link}
                          to={
                            "/stores?store=" +
                            encodeURIComponent(catalogReference("s", s.id)) +
                            "&tab=shipping"
                          }
                          aria-label={"روش‌های حمل " + s.name}
                        >
                          روش‌های حمل
                        </Button>
                      )}
                      {can("stores.preparation.read", "management") && (
                        <Button
                          component={Link}
                          to={
                            "/store-preparation?store=" +
                            encodeURIComponent(catalogReference("s", s.id))
                          }
                          aria-label={"وقفه و تقویم " + s.name}
                        >
                          وقفه و تقویم
                        </Button>
                      )}
                    </>
                  ),
                },
              ]}
            />
          </fieldset>
        )}
      </section>
      {editing &&
        data &&
        (!linkedStore || editing === "new" || editing.id === linkedStore) && (
          <StoreEditor
            key={typeof editing === "string" ? "new" : editing.id}
            row={editing === "new" ? undefined : editing}
            directory={data}
            token={authToken}
            policyAllowed={can("store.content-policy.set", "management")}
            initialTab={
              linkedStore === (typeof editing === "string" ? "" : editing.id)
                ? (params.get("tab") ?? undefined)
                : undefined
            }
            close={closeEditing}
            saved={refresh}
          />
        )}
    </>
  );
}
function StoreEditor({
  row,
  directory,
  token,
  policyAllowed,
  initialTab,
  close,
  saved,
}: {
  row?: ManagedStore;
  directory: Directory;
  token: string;
  policyAllowed: boolean;
  initialTab?: string;
  close: () => void;
  saved: () => void;
}) {
  const { execute, can, state } = useWorkspace();
  const shippingAllowed = can("stores.shipping.read", "management");
  const [current, setCurrent] = useState(row),
    [name, setName] = useState(row?.name ?? ""),
    [slug, setSlug] = useState(row?.slug ?? ""),
    [active, setActive] = useState(row?.active ?? true),
    [city, setCity] = useState(row?.city ?? ""),
    [profile, setProfile] = useState<StoreProfile>(row?.profile ?? {}),
    [profileBusy, setBusy] = useState(false),
    [shippingBusy, setShippingBusy] = useState(false),
    [alertsBusy, setAlertsBusy] = useState(false),
    [paymentsBusy, setPaymentsBusy] = useState(false),
    [error, setError] = useState(""),
    [notice, setNotice] = useState(""),
    [key, setKey] = useState(crypto.randomUUID()),
    [file, setFile] = useState<File>(),
    [preview, setPreview] = useState(""),
    [imageKey, setImageKey] = useState(crypto.randomUUID()),
    [policy, setPolicy] = useState(row?.content_policy ?? "review"),
    [tab, setTab] = useState(
      initialTab === "shipping" && shippingAllowed ? "shipping" :
        initialTab === "order-alerts" && directory.can_members ? "order-alerts" :
          initialTab === "payments" ? "payments" : "details",
    );
  const busy = profileBusy || shippingBusy || alertsBusy || paymentsBusy;
  const fileInput = useRef<HTMLInputElement>(null);
  const province = directory.geography?.find(
      (p) => p.name === profile.province,
    ),
    cities = province?.cities ?? [];
  const change = (field: keyof StoreProfile, value: string) => {
    setProfile({ ...profile, [field]: value });
    setKey(crypto.randomUUID());
  };
  useEffect(() => {
    if (!file) {
      setPreview("");
      return;
    }
    const url = URL.createObjectURL(file);
    setPreview(url);
    return () => URL.revokeObjectURL(url);
  }, [file]);
  async function save() {
    if (busy || !directory.can_write || (!current && tab !== "review")) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const { image_id, ...fields } = profile;
      void image_id;
      const value = await request<ManagedStore>(
        token,
        "/save",
        {
          id: current?.id ?? "",
          version: current?.version ?? 0,
          name,
          slug:slug||undefined,
          active,
          city,
          profile: {
            description: "",
            email: "",
            province: "",
            address: "",
            postal_code: "",
            phone: "",
            mobile: "",
            ...fields,
          },
        },
        key,
      );
      setCurrent(value);
      if (!current) setTab("details");
      setProfile(value.profile ?? {});
      setName(value.name);
      setSlug(value.slug??"");
      setCity(value.city);
      setActive(value.active);
      setKey(crypto.randomUUID());
      setNotice("فروشگاه ذخیره شد.");
      saved();
    } catch (e) {
      setError(message(e));
    } finally {
      setBusy(false);
    }
  }
  const profileField = (
    field: keyof StoreProfile,
    label: string,
    limit: number,
    multiline = false,
  ) => (
    <TextField
      key={field}
      label={label}
      value={profile[field] ?? ""}
      multiline={multiline}
      minRows={multiline ? 3 : undefined}
      inputProps={{ maxLength: limit, form: "store-profile-form" }}
      onChange={(e) => change(field, e.target.value)}
    />
  );
  const detailsContent = (
    <>
      <form
        id="store-profile-form"
        onSubmit={(e) => {
          e.preventDefault();
          void save();
        }}
      >
        <fieldset
          disabled={busy || !directory.can_write}
          className="store-form-grid"
        >
          <TextField
            label="نام فروشگاه"
            required
            value={name}
            inputProps={{ maxLength: 160 }}
            onChange={(e) => {
              setName(e.target.value);
              setKey(crypto.randomUUID());
            }}
          />
          <TextField label="آدرس عمومی فروشگاه" placeholder="nilz" value={slug}
            inputProps={{dir:"ltr",maxLength:80}}
            helperText={slug ? "/seller/"+slug : "خالی یعنی حفظ آدرس فعلی یا ساخت آدرس خودکار."}
            onChange={e=>{setSlug(e.target.value);setKey(crypto.randomUUID());}} />
          <label className="store-active">
            <Checkbox
              checked={active}
              onChange={(e) => {
                setActive(e.target.checked);
                setKey(crypto.randomUUID());
              }}
            />
            فروشگاه فعال است
          </label>
          <div className="store-form-wide">
            {profileField("description", "توضیحات فروشگاه", 4000, true)}
          </div>
        </fieldset>
      </form>
      {current && (
        <>
          <section className="store-detail-box">
            <h3>اطلاعات موجود</h3>
            <p>شناسه ثابت · {recordNumber(state, "store", current.id)}</p>
            <p>
              مالک ثبت‌شده: {current.owner || "ثبت نشده"} · وقفه تأمین:{" "}
              {current.lead_days} روز{" "}
              {current.preparation?.day_basis === "calendar"
                ? "تقویمی"
                : "کاری"}{" "}
              · مدل: {current.model === "independent" ? "مستقل" : "مشترک"}
            </p>
            <p>این اطلاعات با ویرایش پروفایل بازنویسی نمی‌شوند.</p>
            <Button
              component={Link}
              to={"/store-preparation?store=" + encodeURIComponent(catalogReference("s", current.id))}
            >
              تنظیم وقفه و تقویم فروشگاه
            </Button>
          </section>
        </>
      )}
    </>
  );
  const contactContent = (
    <>
      <fieldset
        disabled={busy || !directory.can_write}
        className="store-form-grid"
      >
        {profileField("email", "ایمیل فروشگاه", 254)}
        {profileField("phone", "تلفن ثابت فروشگاه", 16)}
        {profileField("mobile", "موبایل فروشگاه", 11)}
        <label className="store-geo-field">
          استان
          <select
            form="store-profile-form"
            aria-label="استان فروشگاه"
            value={profile.province ?? ""}
            onChange={(e) => {
              change("province", e.target.value);
              setCity("");
            }}
          >
            <option value="">انتخاب استان</option>
            {directory.geography?.map((p) => (
              <option key={p.id} value={p.name}>
                {p.name}
              </option>
            ))}
          </select>
        </label>
        <label className="store-geo-field">
          شهر
          <select
            form="store-profile-form"
            aria-label="شهر فروشگاه"
            disabled={!province}
            required={!!profile.province}
            value={cities.some((c) => c.name === city) ? city : ""}
            onChange={(e) => {
              setCity(e.target.value);
              setKey(crypto.randomUUID());
            }}
          >
            <option value="">انتخاب شهر</option>
            {cities.map((c) => (
              <option key={c.id} value={c.name}>
                {c.name}
              </option>
            ))}
          </select>
        </label>
        {!profile.province && current?.city && (
          <p className="store-form-wide muted">
            شهر قدیمی «{current.city}» تا انتخاب استان حفظ می‌شود؛ استان از روی
            نام شهر حدس زده نمی‌شود.
          </p>
        )}
        <div className="store-form-wide">
          {profileField("address", "آدرس کامل فروشگاه", 1500, true)}
        </div>
        {profileField("postal_code", "کد پستی فروشگاه", 10)}
      </fieldset>
    </>
  );
  const imageContent = current && (
    <>
      <section className="store-detail-box">
        <h3>تصویر فروشگاه</h3>
        {preview ? (
          <img
            className="store-photo large"
            src={preview}
            alt="پیش‌نمایش تصویر فروشگاه"
          />
        ) : (
          <StorePhoto row={current} token={token} />
        )}
        <p>PNG، JPEG یا WebP؛ حداکثر۱MiB و هر ضلع۱۰۲۴پیکسل.</p>
        <input
          ref={fileInput}
          type="file"
          aria-label="انتخاب تصویر فروشگاه"
          disabled={busy || !directory.can_media}
          accept="image/png,image/jpeg,image/webp"
          onChange={(e) => {
            setFile(e.target.files?.[0]);
            setImageKey(crypto.randomUUID());
          }}
        />
        <div className="toolbar">
          <Button
            disabled={busy || !directory.can_media || !file}
            onClick={async () => {
              if (!file || busy) return;
              setBusy(true);
              setError("");
              try {
                const form = new FormData();
                form.set("version", String(current.version));
                form.set("file", file);
                const next = await request<ManagedStore>(
                  token,
                  `/${current.id}/image`,
                  form,
                  imageKey,
                );
                setCurrent(next);
                setProfile((p) => ({
                  ...p,
                  image_id: next.profile?.image_id,
                }));
                setFile(undefined);
                if (fileInput.current) fileInput.current.value = "";
                setImageKey(crypto.randomUUID());
                setNotice("تصویر فروشگاه ذخیره شد.");
                saved();
              } catch (e) {
                setError(message(e));
              } finally {
                setBusy(false);
              }
            }}
          >
            ذخیره تصویر فروشگاه
          </Button>
          <Button
            disabled={
              busy || !directory.can_media || !current.profile?.image_id
            }
            onClick={async () => {
              setBusy(true);
              setError("");
              try {
                const next = await request<ManagedStore>(
                  token,
                  `/${current.id}/image`,
                  { version: current.version },
                  imageKey,
                  "DELETE",
                );
                setCurrent(next);
                setProfile((p) => ({ ...p, image_id: undefined }));
                setImageKey(crypto.randomUUID());
                setNotice("تصویر حذف شد؛ نشان پیش‌فرض نمایش داده می‌شود.");
                saved();
              } catch (e) {
                setError(message(e));
              } finally {
                setBusy(false);
              }
            }}
          >
            حذف تصویر فروشگاه
          </Button>
        </div>
      </section>
    </>
  );
  const eligibilityContent = current && (
    <>
      <StoreEligibilityEditor
        store={current}
        locked={busy}
        onBusyChange={setBusy}
        methods={directory.sales_methods ?? []}
        allowed={directory.can_eligibility}
        save={(input, key) =>
          request<ManagedStore>(token, `/${current.id}/eligibility`, input, key)
        }
        saved={(value) => {
          setCurrent(value);
      if (!current) setTab("details");
          saved();
        }}
      />
    </>
  );
  const policyContent = current && (
    <>
      <section className="store-detail-box">
        <h3>سیاست انتشار محتوا</h3>
        <div className="toolbar">
          <OptionSelect
            label={"انتخاب سیاست"}
            multiple={false}
            options={(
              [
                ["review", "نیازمند تأیید"],
                ["direct", "انتشار مستقیم"],
              ] as const
            ).map(([value, label]) => ({
              id: String(value),
              name: String("" + label + ""),
              selected: policy === value,
              disabled: busy || !policyAllowed,
              onSelect: () => setPolicy(value),
            }))}
          />
          <Button
            disabled={
              busy || !policyAllowed || policy === current.content_policy
            }
            onClick={async () => {
              setBusy(true);
              setError("");
              try {
                await execute({
                  action: "store.content-policy.set",
                  target: current.id,
                  version: current.content_policy_version ?? 0,
                  value: policy,
                  idempotency_key: crypto.randomUUID(),
                });
                setCurrent({
                  ...current,
                  content_policy: policy,
                  content_policy_version:
                    (current.content_policy_version ?? 0) + 1,
                });
                saved();
                setNotice("سیاست محتوا ثبت شد.");
              } catch (e) {
                setError(message(e));
              } finally {
                setBusy(false);
              }
            }}
          >
            ثبت سیاست محتوا
          </Button>
        </div>
      </section>
    </>
  );
  const membersContent = current && (
    <>
      <section className="store-detail-box">
        <h3>کاربران متصل به فروشگاه</h3>
        {directory.can_users && directory.can_members && <Button component={Link} to={"/users?new-for-store=" + encodeURIComponent(catalogReference("s", current.id))}>ایجاد نماینده برای این فروشگاه</Button>}
        {directory.can_members ? (
          <>
            {current.members?.length ? (
              current.members.map((m) => (
                <div key={m.user_id} className="user-access-row">
                  <div>
                    {directory.can_users ? (
                      <Link to={`/users?user=${encodeURIComponent(m.user_id)}`}>
                        {m.name}
                      </Link>
                    ) : (
                      <b>{m.name}</b>
                    )}
                    <small>
                      {m.active ? "کاربر فعال" : "کاربر غیرفعال"} ·{" "}
                      {m.roles.length
                        ? m.roles.join("، ")
                        : "عضو فروشگاه؛ بدون نقش فروشگاهی"}
                    </small>
                  </div>
                </div>
              ))
            ) : (
              <p>هنوز کاربری به این فروشگاه متصل نیست.</p>
            )}
            <p>مدیریت عضویت و نقش از فرم کاربران انجام می‌شود.</p>
          </>
        ) : (
          <p>مجوز مشاهده اعضای این فروشگاه را ندارید.</p>
        )}
      </section>
    </>
  );
  return (
    <Dialog
      open
      fullWidth
      maxWidth="lg"
      onClose={() => {
        if (!busy) close();
      }}
    >
      <DialogTitle className="form-guide-title">
        <span>{current ? `ویرایش فروشگاه · ${current.name}` : "فروشگاه جدید"}</span>
        <SectionHelp section={tab === "shipping" ? "store-shipping" : tab === "order-alerts" ? "store-order-alerts" : tab === "payments" ? "admin-store-payments" : "stores"} label="راهنمای تنظیم فروشگاه" />
      </DialogTitle>
      <DialogContent className="store-editor">
        {error && <Alert severity="error">{error}</Alert>}
        {notice && <Alert severity="success">{notice}</Alert>}
        {!directory.can_write && (tab === "details" || tab === "contact") && (
          <Alert severity="info">
            مجوز ویرایش ندارید؛ اطلاعات فقط خواندنی است.
          </Alert>
        )}
        <div className={current ? "work-stack" : "work-editor-layout"}><div className={current ? undefined : "work-editor-main"}>
        {!current && <TaskSteps labels={["اطلاعات اصلی", "نشانی و تماس", "بازبینی"]} current={["details", "contact", "review"].indexOf(tab)}
          onStep={(step) => setTab(["details", "contact", "review"][step])} busy={busy} />}
        <EditorTabs
          contained={!!current}
          hideNavigation={!current}
          label="بخش‌های فروشگاه"
          value={tab}
          onChange={setTab}
          disabled={busy}
          panels={[
            { id: "details", label: "اطلاعات اصلی", content: detailsContent },
            { id: "contact", label: "نشانی و تماس", content: contactContent },
            ...(current
              ? [
                  { id: "image", label: "تصویر", content: imageContent },
                  ...(shippingAllowed
                    ? [
                        {
                          id: "shipping",
                          label: "روش‌های حمل",
                          content: (
                            <StoreShippingPanel
                              key={current.id}
                              storeID={current.id}
                              enabled={tab === "shipping"}
                              onBusyChange={setShippingBusy}
                            />
                          ),
                        },
                      ]
                    : []),
                  {
                    id: "payments",
                    label: "روش‌های پرداخت",
                    content: <StorePaymentsPanel key={current.id} token={token} storeID={current.id}
                      enabled={tab === "payments"} onBusyChange={setPaymentsBusy} />,
                  },
                  {
                    id: "eligibility",
                    label: "مجوزهای فروش",
                    content: eligibilityContent,
                  },
                  {
                    id: "content",
                    label: "انتشار محتوا",
                    content: policyContent,
                  },
                  { id: "members", label: "اعضا", content: membersContent },
                  ...(directory.can_members ? [{
                    id: "order-alerts",
                    label: "اعلان سفارش",
                    content: <StoreOrderAlerts token={token} storeID={current.id}
                      enabled={tab === "order-alerts"} onBusyChange={setAlertsBusy} />,
                  }] : []),
                ]
              : [{ id: "review", label: "بازبینی", content: <section className="panel wizard-review">
                <h2>{name}</h2>
                <dl>
                  <div><dt>وضعیت</dt><dd>{active ? "فعال" : "غیرفعال"}</dd></div>
                  <div><dt>شهر</dt><dd>{city || "ثبت نشده"}</dd></div>
                  <div><dt>نشانی</dt><dd>{profile.address || "ثبت نشده"}</dd></div>
                  <div><dt>شماره تماس</dt><dd>{profile.mobile || profile.phone || "ثبت نشده"}</dd></div>
                </dl>
                <p>پس از ایجاد فروشگاه، اعضا، مجوز فروش و روش‌های حمل در پروندهٔ همین فروشگاه مدیریت می‌شوند.</p>
              </section> }]),
          ]}
        />
        </div>

        {!current && <aside className="work-editor-preview" aria-label="خلاصهٔ فروشگاه">
          <h2>خلاصهٔ فروشگاه</h2>
          <dl>
            <div><dt>نام</dt><dd>{name || "وارد نشده"}</dd></div>
            <div><dt>شهر</dt><dd>{city || "انتخاب نشده"}</dd></div>
            <div><dt>وضعیت</dt><dd>{active ? "فعال" : "غیرفعال"}</dd></div>
          </dl>
          <p>پس از ذخیره، روش‌های ارسال، مجوز فروش و عضوهای فروشگاه در پروندهٔ همین فروشگاه مدیریت می‌شوند.</p>
        </aside>}
        </div>
      </DialogContent>
      <DialogActions>
        <Button disabled={busy} onClick={close}>
          بستن
        </Button>
        {!current && tab !== "details" && <Button disabled={busy} onClick={() => setTab(tab === "review" ? "contact" : "details")}>مرحلهٔ قبل</Button>}
        {!current && tab !== "review" && <Button variant="contained" disabled={busy || !directory.can_write || !name.trim()}
          onClick={() => setTab(tab === "details" ? "contact" : "review")}>مرحلهٔ بعد</Button>}
        <Button
          type="submit"
          form="store-profile-form"
          variant="contained"
          disabled={busy || !directory.can_write}
          sx={{
            display:
              (current ? tab !== "details" && tab !== "contact" : tab !== "review") ? "none" : undefined,
          }}
        >
          ذخیره فروشگاه
        </Button>
      </DialogActions>
    </Dialog>
  );
}
