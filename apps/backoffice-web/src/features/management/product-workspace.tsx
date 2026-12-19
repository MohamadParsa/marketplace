import { catalogID, catalogReference, productLink } from "../../shared/catalog-links";
import { GuidedFormTitle } from "../../shared/section-help";
import { SectionHelp } from "../../shared/section-help";
import { Inventory2Outlined, PriceChangeOutlined } from "@mui/icons-material";
import { ProductIdentityEditor, productIdentityForm } from "./product-identity-editor";
import { WorkQueue, WorkQueueRow } from "../../shared/workspace-layout";
import { TaskSteps } from "../../shared/task-steps";
import { VariantRequestPanel } from "./variant-request-panel";
import { MissingWarrantyRequest, ProductWarrantyRequests, WarrantyCaption, warrantyTitle } from "./warranty-settings";
import { persianText } from "../../../../../packages/commerce-client/presentation";
import { CancellationPolicyDialog, type PolicyTarget } from "./cancellation-policy";
import { SellerOfferReviewPanel } from "./seller-offer-review-panel";
import { CreateButton } from "../../shared/create-button";
import { OptionSelect } from "../../shared/option-select";
import { OfferEditor } from "./offer-editor";
import { ProductContentReview } from "./product-content-review";
import { ProductMediaDialog } from "./product-media-dialog";
import { GoldOfferFields, isGoldProduct, useGoldOffer } from "../commerce/gold-pricing";
import type { GoldOfferSpec } from "../../shared/types";
import { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, Navigate, useLocation, useParams, useSearchParams } from "react-router-dom";
import {
  Alert,
  Button,
  Chip,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  MenuItem,
  Tab,
  Tabs,
  TextField,
} from "@mui/material";
import { DataTable, PageHeader } from "../../shared/components";
import { dateTime, money, recordNumber, variantCode } from "../../shared/format";
import { ApiError } from "../../shared/api";
import { useWorkspace } from "../../shared/workspace";
import type {
  Command,
  OfferView,
  ProductWorkspace,
  Variant,
} from "../../shared/types";

const errorMessage = (e: unknown) =>
  e instanceof Error
    ? e.message
    : "ارتباط با سرور برقرار نشد؛ دوباره تلاش کنید.";
const variantName = (v?: Variant) =>
  (v?.values ?? []).map((x) => /گارانتی|ضمانت|ماه/.test(x.value) ? persianText(x.value) : x.value).join(" / ") || "بدون محور";
const tomanToRial = (input: string) => {
  if (!/^\d+(\.\d)?$/.test(input)) return undefined;
  const [whole, fraction = "0"] = input.split(".");
  const rial = Number(whole) * 10 + Number(fraction);
  return Number.isSafeInteger(rial) && rial > 0 && rial <= 9000000000000000
    ? rial
    : undefined;
};

export function ProductQuickDialog({
  id,
  initialTab,
  close,
}: {
  id: string;
  initialTab: number;
  close: () => void;
}) {
  return (
    <Dialog open fullWidth maxWidth="xl" onClose={close}>
      <GuidedFormTitle>مدیریت تنوع و عرضه</GuidedFormTitle>
      <DialogContent>
        <ProductPanel id={id} initialTab={initialTab} />
      </DialogContent>
      <DialogActions>
        <Button onClick={close}>بستن</Button>
      </DialogActions>
    </Dialog>
  );
}

const productTabs = [
  { value: 5, slug: "base", label: "اطلاعات پایه", admin: true },
  { value: 4, slug: "media", label: "تصاویر و محتوا", admin: true },
  { value: 0, slug: "variants", label: "تنوع‌ها" },
  { value: 1, slug: "offers", label: "عرضهٔ فروشگاه‌ها" },
  { value: 6, slug: "seo", label: "سئو و انتشار", admin: true },
  { value: 7, slug: "history", label: "تاریخچه", admin: true },
  { value: 3, slug: "requests", label: "درخواست‌ها و بررسی‌ها" },
  { value: 2, slug: "preview", label: "پیش‌نمایش انتخاب" },
];

export function ProductDetailsPage() {
  const { id } = useParams();
  return <ProductPanel key={id} id={id ?? ""} standalone initialTab={0}/>;
}

function ProductPanel({ id, initialTab, standalone = false }: { id: string; initialTab: number; standalone?: boolean }) {
  const { loadProduct, surface, can, role, state } = useWorkspace();
  const [params, setParams] = useSearchParams();
  const location = useLocation();
  const [mediaOpen, setMediaOpen] = useState(false);
  const [policy,setPolicy]=useState<PolicyTarget>();
  const [localTab, setLocalTab] = useState(initialTab);
  const [savingIdentity, setSavingIdentity] = useState(false);
  const [identitySaved, setIdentitySaved] = useState(false);
  const admin = surface === "backoffice";
  const tabs = productTabs.filter(tab => admin || !tab.admin);
  const initialOffer = standalone ? catalogID("o", params.get("offer") ?? "") : "";
  const tab = standalone ? initialOffer ? 1 : (tabs.find(item => item.slug === params.get("tab"))?.value ?? (admin ? 5 : 0)) : localTab;
  function setTab(value: number) {
    if (!standalone) { setLocalTab(value); return; }
    const next = new URLSearchParams(params);
    const target = tabs.find(item => item.value === value);
    if (!target) return;
    next.set("tab", target.slug);
    next.delete("offer");
    setParams(next);
  }
  const [editor, setEditor] = useState<
    "variant" | "offer" | { offer: OfferView }
  >();
  const query = useQuery({
    queryKey: ["product", surface, id],
    queryFn: () => loadProduct(id),
  });
  useEffect(()=>{
    const w=query.data;
    const offer=w?.offers.find(row=>row.id===initialOffer);
    if(offer?.store_active && (w?.permissions.price_stores.includes(offer.store_id)||w?.permissions.stock_stores.includes(offer.store_id))){
      setEditor({offer});
    }
  },[query.isSuccess,initialOffer,id]);
  if (query.isPending)
    return (
      <div className="loading">
        <CircularProgress />
        <p>در حال دریافت محصول…</p>
      </div>
    );
  if (query.isError)
    return (
      <Alert
        severity="error"
        action={<Button onClick={() => void query.refetch()}>تلاش مجدد</Button>}
      >
        {errorMessage(query.error)}
      </Alert>
    );
  const w = query.data;
  const destination = productLink(w.product);
  if (standalone && location.pathname !== destination) {
    return <Navigate replace to={{ pathname: destination, search: location.search, hash: location.hash }} />;
  }
  const classification = w.product.model === "shared" ? "کالای مشترک" : "کالای مستقل";
  const publication = w.product.status === "published" ? "منتشرشده" : w.product.status === "pending" ? "در انتظار بررسی" : w.product.status === "rejected" ? "ردشده" : "پیش‌نویس";
  const openTab = (name: string) => "?tab=" + name;
  const editorLink = "/products?product=" + encodeURIComponent(catalogReference("p", w.product.id));
  return (
    <>
    {standalone && <PageHeader title={w.product.name} areaNavigation={false}
      description={[classification, w.product.public_code].filter(Boolean).join(" · ")}
      action={<div className="work-row-actions">
        <Button component={Link} to={admin ? "/products" : "/products?tab=catalog"} variant="outlined">بازگشت به کالاها</Button>
        {admin && tab === 5 && can("catalog.product.update", "management") && <Button variant="contained"
          type="submit" form={productIdentityForm} disabled={savingIdentity}>ذخیرهٔ این بخش</Button>}
      </div>}/>
    }
    <div className={"product-workspace" + (standalone ? " work-queue product-record" : "")} data-testid={`product-workspace-${id}`}>
      {policy&&<CancellationPolicyDialog target={policy} close={()=>setPolicy(undefined)} onSaved={()=>query.refetch()}/>}
      {mediaOpen && (
        <ProductMediaDialog id={w.product.id} close={() => setMediaOpen(false)} />
      )}
      {!standalone && <div className="product-workspace-heading">
        <div>
          <h2>{w.product.name}</h2>
          <small dir="ltr">{w.product.public_code || "کد در حال تخصیص"}</small>
          <small>
            {w.product.active === false
              ? "غیرفعال؛ خرید تازه مجاز نیست"
              : "فعال"}
          </small>
        </div>
        <Chip
          label={w.product.model === "shared" ? "محصول مشترک" : "محصول مستقل"}
        />
      </div>}
      <Tabs
        value={tab}
        onChange={(_, value: number) => setTab(value)}
        variant="scrollable"
        scrollButtons="auto"
        aria-label="بخش‌های محصول"
      >
        {tabs.map(item => <Tab key={item.slug} value={item.value} label={item.label}
          id={standalone ? "product-tab-" + item.value : undefined}
          aria-controls={standalone ? "product-view-" + item.value : undefined}/>) }
      </Tabs>
      <div id={standalone ? "product-view-" + tab : undefined} role={standalone ? "tabpanel" : undefined}
        aria-labelledby={standalone ? "product-tab-" + tab : undefined}>
      {tab === 5 && admin && <section className="product-workspace-section">
        {identitySaved && <Alert severity="success">اطلاعات پایهٔ کالا ذخیره شد.</Alert>}
        {standalone
          ? <ProductIdentityEditor key={w.product.version} product={w.product} saving={savingIdentity} setSaving={setSavingIdentity}
              onEdit={() => setIdentitySaved(false)} onSaved={async () => { await query.refetch(); setIdentitySaved(true); }}/>
          : <Button component={Link} variant="outlined" to={destination}>باز کردن اطلاعات پایه</Button>}
      </section>}
      {tab === 7 && admin && <section className="product-workspace-section">
        <div className="product-workspace-toolbar"><h2>تاریخچهٔ همین کالا</h2></div>
        <DataTable searchable={false} showExport={false}
          rows={(state.audit ?? []).filter(entry => entry.target === w.product.id).slice().reverse()}
          empty="در گزارش فعالیت‌های در دسترس، تغییری برای این کالا ثبت نشده است."
          columns={[
            { title: "زمان", render: row => dateTime(row.at) },
            { title: "عملیات", render: row => <bdi>{row.action}</bdi> },
            { title: "ثبت‌کننده", render: row => state.users?.find(user => user.id === row.actor)?.name || "—" },
            { title: "توضیح", render: row => row.reason || "—" },
          ]}/>
      </section>}
      {tab === 6 && surface === "backoffice" && <section className="product-workspace-section">
        <div className="product-workspace-toolbar">
          <h2>نمایش کالا در سایت</h2>
          <Button variant="outlined" disabled={!can("catalog.product.update", "management")} component={Link}
            to={editorLink + "&edit=content"}>ویرایش محتوا و سئو</Button>
        </div>
        <dl className="work-record-facts">
          <div><dt>وضعیت انتشار</dt><dd>{w.product.status === "published" ? "منتشرشده" : w.product.status === "pending" ? "در انتظار بررسی" : w.product.status === "rejected" ? "ردشده" : "پیش‌نویس"}</dd></div>
          <div><dt>وضعیت عرضه به مشتری</dt><dd>{w.product.active === false ? "غیرفعال" : "فعال"}</dd></div>
          <div><dt>کد عمومی</dt><dd dir="ltr">{w.product.public_code || "—"}</dd></div>
        </dl>
      </section>}
      {tab === 0 && (
        <section className="product-workspace-section">
          <DataTable
            intro={<div className="dashboard-queue-heading"><div><h2>تنوع‌های کالا</h2><p>{w.axes.map(a => a.name).join("، ") || "بدون محور تنوع"}</p></div></div>}
            actions={<CreateButton
              variant="contained"
              disabled={
                !w.permissions.create_variant &&
                !w.permissions.request_stores?.length
              }
              onClick={() => setEditor("variant")}
            >
              افزودن تنوع
            </CreateButton>}
            rows={w.variants}
            empty="هنوز تنوعی برای این کالا ثبت نشده است."
            columns={[
              {
                title: "ترکیب ویژگی‌ها",
                render: (v) => <><b>{variantName(v)}</b><WarrantyCaption axes={w.axes} values={v.values} /></>,
              },
              {
                title: "SKU",
                render: (v) => <span dir="ltr">{variantCode(w, v.id)}</span>,
              },
              {title:"انصراف اختیاری",render:(v:Variant)=><div><span>{w.cancellation[v.id]?.blocked?"محدود طبق سیاست":"مجاز طبق روال"}</span>{surface==="backoffice"&&can("catalog.cancellation.set","management")&&<Button onClick={()=>setPolicy({...v,name:variantName(v),level:"variant",effective:w.cancellation[v.id]})}>تنظیم سیاست تنوع</Button>}</div>},
              {
                title: "عرضه‌های قابل مشاهده",
                render: (v) =>
                  w.offers.filter((o) => o.variant_id === v.id).length,
              },
            ]}
          />
          <p className="muted">
            ویرایش مخرب محور یا ترکیب استفاده‌شده در این مرحله فعال نیست.
          </p>
        </section>
      )}
      {tab === 1 && (
        <section className="product-workspace-section">
          <DataTable
            intro={<div className="dashboard-queue-heading"><div><h2>عرضهٔ فروشگاه‌ها</h2><p>قیمت و موجودی هر فروشگاه را برای همان تنوع مدیریت کنید.</p></div></div>}
            actions={<CreateButton
              variant="contained"
              disabled={
                !w.permissions.create_offer_stores.length || !w.variants.length
              }
              onClick={() => setEditor("offer")}
            >
              افزودن عرضه
            </CreateButton>}
            rows={w.offers}
            empty="عرضه‌ای برای این کالا در محدودهٔ دسترسی شما ثبت نشده است."
            columns={[
              {
                title: "فروشنده / تنوع",
                render: (o) => (
                  <>
                    <b>{w.stores.find((s) => s.id === o.store_id)?.name}</b>
                    <small>
                      {w.variants.find((v) => v.id === o.variant_id)
                        ? variantName(
                            w.variants.find((v) => v.id === o.variant_id)!,
                          )
                        : "تنوع در دسترس نیست"}
                    </small>
                    <WarrantyCaption axes={w.axes} values={w.variants.find((v) => v.id === o.variant_id)?.values} />
                    <small>عرضهٔ {recordNumber(w, "offer", o.id)}</small>
                  </>
                ),
              },
              { title: "قیمت نهایی نقدی", render: (o) => o.gold_unavailable ? "نرخ یا پروفایل نامعتبر" : money(o.gold_pricing?.total_rial ?? o.price) },
              {
                title: "موجودی کل / رزرو / آزاد",
                render: (o) => (
                  <span>
                    {o.stock} / {o.reserved} / <b>{o.available}</b>
                    {o.sale_restricted && (
                      <small>برای خرید نقدی مجاز نیست</small>
                    )}
                  </span>
                ),
              },
              {
                title: "وقفه تأمین",
                render: (o) =>
                  `${o.lead_days} روز ${o.lead_day_basis === "calendar" ? "تقویمی" : "کاری"} · از فروشنده`,
              },
              {
                title: "عملیات",
                render: (o) => (
                  <>
                    <Button
                      disabled={
                        !o.store_active ||
                        (!w.permissions.price_stores.includes(o.store_id) &&
                          !w.permissions.stock_stores.includes(o.store_id))
                      }
                      onClick={() => setEditor({ offer: o })}
                    >
                      قیمت و موجودی
                    </Button>
                  </>
                ),
              },
            ]}
          />
        </section>
      )}
      {tab === 2 && <VariantSelection key={id} workspace={w} />}
      {tab === 3 && (
        <section className="product-workspace-section">
          <div className="product-workspace-toolbar">
            <h2>درخواست‌ها و بررسی‌های کالا</h2>
            <SectionHelp section={surface === "seller" ? "product-request" : "products"} label="راهنمای بررسی درخواست کالا" />
          </div>
          {surface === "seller" && <ProductContentReview workspace={w} />}
          {surface === "backoffice" && can("catalog.cancellation.set", "management") && (
            <Button onClick={() => setPolicy({ ...w.product, level: "product", effective: w.cancellation[w.product.id] })}>
              سیاست انصراف محصول
            </Button>
          )}
          <ProductWarrantyRequests rows={w.warranty_requests} />
          <VariantRequestPanel workspace={w} />
          <SellerOfferReviewPanel workspace={w} />
        </section>
      )}
      {tab === 4 && surface === "backoffice" && (
        <section className="product-workspace-section">
          <div className="product-workspace-toolbar">
            <h2>محتوا و تصاویر کالا</h2>
            <SectionHelp section="products" label="راهنمای محتوای کالا" />
          </div>
          <div className="product-workspace-toolbar">
            <Button disabled={!can("catalog.product.update", "management")}
              component={Link} to={editorLink + "&edit=content"}>
              ویرایش محتوای محصول
            </Button>
            <Button disabled={!can("product.media.update", "management")} onClick={() => setMediaOpen(true)}>
              گالری و تصویر تنوع
            </Button>
          </div>
          <ProductContentReview workspace={w} />
        </section>
      )}
      </div>
      {editor === "variant" && (
        <VariantEditor workspace={w} close={() => setEditor(undefined)} />
      )}
      {editor === "offer" && (
        <OfferCreator workspace={w} close={() => setEditor(undefined)} />
      )}
      {typeof editor === "object" && (
        <OfferEditor
          workspace={w}
          offer={editor.offer}
          close={() => setEditor(undefined)}
        />
      )}
    </div>
    {standalone && admin && tab === 5 && <div className="dashboard-work-queues product-record-overview">
      <WorkQueue title="دسترسی در پروندهٔ کالا" navigation={<div className="dashboard-queue-heading"><h2>دسترسی در پروندهٔ کالا</h2></div>}>
        <WorkQueueRow icon={<Inventory2Outlined/>} title="تنوع و گارانتی" description="رنگ، گارانتی واقعی و عنوان نمایشی"
          action={<Button component={Link} to={openTab("variants")} variant="outlined">مشاهدهٔ تنوع‌ها</Button>}/>
        <WorkQueueRow icon={<PriceChangeOutlined/>} title="عرضهٔ فروشگاه‌ها" description="قیمت، موجودی و سابقهٔ تغییر پیشنهادهای فروشنده"
          action={<Button component={Link} to={openTab("offers")} variant="outlined">مشاهدهٔ عرضه‌ها</Button>}/>
      </WorkQueue>
      <WorkQueue title="وضعیت پرونده" navigation={<div className="dashboard-queue-heading"><h2>وضعیت پرونده</h2></div>}>
        <div className="product-publication-summary">
          <Chip label={publication} size="small"/>
          <span>{w.product.active === false ? "خرید تازه غیرفعال است" : "خرید تازه فعال است"}</span>
          <Button component={Link} to={editorLink} variant="outlined">ویرایش ویژگی‌ها و تنظیمات</Button>
        </div>
      </WorkQueue>
    </div>}
    </>
  );
}

function VariantEditor({
  workspace: w,
  close,
}: {
  workspace: ProductWorkspace;
  close: () => void;
}) {
  const { execute, loadProduct, surface } = useWorkspace();
  const cache = useQueryClient();
  const [selected, setSelected] = useState<Record<string, string>>({});
  const [requestStore, setRequestStore] = useState(
    w.permissions.request_stores?.[0] ?? "",
  );
  const [version, setVersion] = useState(w.product.variant_version);
  const [key, setKey] = useState(crypto.randomUUID());
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  return (
    <Dialog
      open
      fullWidth
      maxWidth="md"
      onClose={() => {
        if (!pending) close();
      }}
    >
      <GuidedFormTitle section="product-variant">افزودن تنوع محصول</GuidedFormTitle>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          if (pending) return;
          setError("");
          setPending(true);
          try {
            await execute({
              action:
                surface === "seller"
                  ? "variant.request.create"
                  : "variant.create",
              store_id: surface === "seller" ? requestStore : undefined,
              value:
                surface === "seller"
                  ? (
                      (e.nativeEvent as SubmitEvent)
                        .submitter as HTMLButtonElement
                    )?.value || "submit"
                  : undefined,
              target: w.product.id,
              version,
              idempotency_key: key,
              variant: {
                product_id: w.product.id,
                sku: "",
                values: w.axes.map((a) => ({
                  attribute_id: a.id,
                  value: selected[a.id] ?? "",
                })),
              },
            });
            close();
          } catch (e) {
            setError(errorMessage(e));
          } finally {
            setPending(false);
          }
        }}
      >
        <DialogContent>
          <div className="work-editor-layout">
          <section className="work-editor-main product-form">
          <h3>ویژگی‌های تنوع</h3>
          <p>برای هر محور یک مقدار انتخاب کنید. ترکیب کامل فقط یک بار برای این کالا ثبت می‌شود.</p>
          {error && (
            <Alert severity="error">
              {error}
              <Button
                disabled={pending}
                onClick={async () => {
                  setPending(true);
                  try {
                    const latest = await loadProduct(w.product.id);
                    cache.setQueryData(
                      ["product", surface, w.product.id],
                      latest,
                    );
                    setVersion(latest.product.variant_version);
                    setKey(crypto.randomUUID());
                    setError(
                      "نسخه تازه دریافت شد؛ انتخاب‌های شما حفظ شده‌اند، بررسی و دوباره ثبت کنید.",
                    );
                  } catch (e) {
                    setError(errorMessage(e));
                  } finally {
                    setPending(false);
                  }
                }}
              >
                بازبینی نسخه فعلی
              </Button>
            </Alert>
          )}
          {surface === "seller" && (
            <TextField
              select
              label="فروشگاه درخواست تنوع"
              value={requestStore}
              required
              onChange={(e) => {
                setRequestStore(e.target.value);
                setKey(crypto.randomUUID());
              }}
            >
              {w.permissions.request_stores?.map((id) => (
                <MenuItem key={id} value={id}>
                  {w.stores.find((s) => s.id === id)?.name}
                </MenuItem>
              ))}
            </TextField>
          )}
          {w.axes.map((a) => (
            <div className="product-form" key={a.id}>
            <TextField
              select
              key={a.id}
              label={a.is_warranty ? "گارانتی واقعی" : a.name}
              helperText={a.is_warranty && selected[a.id] ? "نمایش در سایت · " + warrantyTitle(a, selected[a.id]) : undefined}
              required
              value={selected[a.id] ?? ""}
              disabled={pending}
              onChange={(e) => {
                setSelected({ ...selected, [a.id]: e.target.value });
                setKey(crypto.randomUUID());
              }}
            >
              <MenuItem value="">انتخاب کنید</MenuItem>
              {a.options.map((o) => (
                <MenuItem key={o} value={o}>
                  {o}
                </MenuItem>
              ))}
            </TextField>
            {a.is_warranty && <MissingWarrantyRequest axis={a} workspace={w} store={surface === "seller" ? requestStore : undefined} disabled={pending || (surface === "seller" && !requestStore)} />}
            </div>
          ))}
          </section>
          <aside className="work-editor-preview" aria-label="خلاصهٔ تنوع">
            <h3>خلاصهٔ تنوع</h3>
            <b>{w.product.name}</b>
            <dl>{w.axes.map(axis => <div key={axis.id}><dt>{axis.name}</dt>
              <dd>{selected[axis.id] ? axis.is_warranty ? warrantyTitle(axis, selected[axis.id]) : selected[axis.id] : "انتخاب نشده"}</dd>
            </div>)}</dl>
            <p>کد تنوع بعد از ثبت تعیین می‌شود. قیمت و موجودی در بخش عرضه ثبت می‌شوند.</p>
          </aside>
          </div>
        </DialogContent>
        <DialogActions>
          <Button disabled={pending} onClick={close}>
            انصراف
          </Button>
          {surface === "seller" && (
            <Button type="submit" value="draft" disabled={pending}>
              ذخیره پیش‌نویس تنوع
            </Button>
          )}
          <Button
            type="submit"
            value="submit"
            variant="contained"
            disabled={pending}
          >
            {surface === "seller" ? "ارسال تنوع برای بررسی" : "ثبت تنوع"}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}

function OfferCreator({
  workspace: w,
  close,
}: {
  workspace: ProductWorkspace;
  close: () => void;
}) {
  const { state, execute } = useWorkspace();
  const [variant, setVariant] = useState(w.variants[0]?.id ?? ""),
    [store, setStore] = useState(w.permissions.create_offer_stores[0] ?? "");
  const [price, setPrice] = useState(""),
    [cost, setCost] = useState(""),
    [stock, setStock] = useState("0"),
    [pending, setPending] = useState(false),
    [error, setError] = useState("");
  const [key, setKey] = useState(crypto.randomUUID());
  const [step, setStep] = useState(0);
  const [gold, setGold] = useState<GoldOfferSpec>();
  const goldProduct = isGoldProduct(state.categories ?? [], w.product.category_id);
  const directory = useGoldOffer(w.product.id, store, goldProduct);
  const formula = directory.data?.offer_policy?.mode !== "fixed" &&
    (directory.data?.offer_policy?.mode === "formula" || gold?.profile_id !== undefined);
  const change = (setter: (v: string) => void, value: string) => {
    setter(value);
    setKey(crypto.randomUUID());
  };
  return (
    <Dialog
      open
      fullWidth
      maxWidth="lg"
      onClose={() => {
        if (!pending) close();
      }}
    >
      <DialogTitle className="form-guide-title">ثبت قیمت و موجودی <SectionHelp section="first-offer" label="راهنمای ثبت قیمت و موجودی" /></DialogTitle>
      <form noValidate
        onSubmit={async (e) => {
          e.preventDefault();
          if (pending || step !== 2) return;
          if (!variant || !w.permissions.create_offer_stores.includes(store)) {
            setStep(0);
            setError("تنوع کالا و فروشگاه را انتخاب کنید.");
            return;
          }
          if (!stock.trim() || !Number.isInteger(Number(stock)) || Number(stock) < 0 || Number(stock) > 1000000000) {
            setStep(1);
            setError("موجودی کل باید عدد صحیح از صفر تا یک میلیارد باشد.");
            return;
          }
          const rial = tomanToRial(price), purchaseCost = tomanToRial(cost);
          if (cost.trim() && purchaseCost === undefined) { setStep(1); setError("قیمت خرید باید مبلغ مثبت و معتبر به تومان باشد."); return; }
          if (formula && !gold?.profile_id) { setStep(1); setError("پروفایل نرخ روز را انتخاب کنید."); return; }
          if (!formula && rial === undefined) {
            setStep(1);
            setError("قیمت مثبت با حداکثر یک رقم اعشار تومان وارد کنید.");
            return;
          }
          setPending(true);
          setError("");
          try {
            await execute({
              action: "offer.create",
              target: w.product.id,
              version: w.product.variant_version,
              idempotency_key: key,
              offer: {
                product_id: w.product.id,
                variant_id: variant,
                store_id: store,
                price: formula ? undefined : rial,
                gold: formula ? gold : undefined,
                purchase_cost_rial: purchaseCost,
                stock: Number(stock),
              },
            });
            close();
          } catch (e) {
            setError(errorMessage(e));
          } finally {
            setPending(false);
          }
        }}
      >
        <DialogContent>
          <div className="work-editor-layout"><section className="work-editor-main">
          <TaskSteps labels={["کالا و تنوع", "قیمت و تعداد", "بازبینی و ثبت"]} current={step} onStep={setStep} busy={pending} />
          {error && <Alert severity="error">{error}</Alert>}
          <h2 className="work-step-heading">{["کالا و تنوع را انتخاب کنید","قیمت فروش و تعداد","پیش از ثبت مرور کنید"][step]}</h2>
          <div className="wizard-fields" hidden={step !== 0}>
            <p>{w.product.name}</p>
          <TextField
            select
            label="رنگ، گارانتی یا تنوع کالا"
            value={variant}
            required
            disabled={pending}
            onChange={(e) => change(setVariant, e.target.value)}
          >
            {w.variants.map((v) => (
              <MenuItem key={v.id} value={v.id}>
                <span>{variantName(v)} · {variantCode(w, v.id)}<WarrantyCaption axes={w.axes} values={v.values} /></span>
              </MenuItem>
            ))}
          </TextField>
          <TextField
            select
            label="فروشگاه"
            value={store}
            required
            disabled={pending}
            onChange={(e) => { setGold(undefined); change(setStore, e.target.value); }}
          >
            {w.stores
              .filter((s) => w.permissions.create_offer_stores.includes(s.id))
              .map((s) => (
                <MenuItem key={s.id} value={s.id}>
                  {s.name}
                </MenuItem>
              ))}
          </TextField>
          </div>
          <div className="wizard-fields" hidden={step !== 1}>
          {directory.error && <Alert severity="error">{directory.error.message}</Alert>}
          {directory.data && <GoldOfferFields key={store} directory={directory.data} spec={gold} product={w.product.id}
            store={store} disabled={pending} onChange={(value) => { setGold(value); setKey(crypto.randomUUID()); }} />}
          {!formula && <TextField
            label="قیمت پایه نقدی (تومان)"
            value={price}
            type="number"
            required
            inputProps={{ min: 0.1, max: 900000000000000, step: 0.1 }}
            disabled={pending}
            onChange={(e) => change(setPrice, e.target.value)}
          />}
          <TextField label="قیمت خرید هر واحد (تومان، اختیاری)" value={cost} type="number"
            inputProps={{ min: 0.1, max: 900000000000000, step: 0.1 }} disabled={pending}
            onChange={(e)=>change(setCost,e.target.value)} />
          <TextField
            label="موجودی کل"
            value={stock}
            type="number"
            required
            inputProps={{ min: 0, max: 1000000000, step: 1 }}
            disabled={pending}
            onChange={(e) => change(setStock, e.target.value)}
          />
          <p>
            وقفه تأمین: {w.stores.find((s) => s.id === store)?.lead_days} روز
            کاری؛ از تنظیم فروشنده، فقط خواندنی.
          </p>
          </div>
          {step === 2 && <section className="panel wizard-review" aria-label="بازبینی قیمت و موجودی">
            <h2>{w.product.name}</h2>
            <dl>
              <div><dt>تنوع کالا</dt><dd>{w.variants.find(item => item.id === variant)?.values.map(value => value.value).join("، ") || "بدون تنوع نمایشی"}</dd></div>
              <div><dt>فروشگاه</dt><dd>{w.stores.find(item => item.id === store)?.name}</dd></div>
              <div><dt>قیمت هر واحد</dt><dd>{formula ? "بر اساس پروفایل نرخ روز" : price + " تومان"}</dd></div>
              <div><dt>موجودی کل</dt><dd>{stock} عدد</dd></div>
            </dl>
            <p>اگر پیشنهاد قیمت نیاز به بررسی داشته باشد، نتیجه در درخواست‌های فروشگاه نمایش داده می‌شود.</p>
          </section>}

          </section>
          <aside className="work-editor-preview" aria-label="راهنمای همین مرحله">
            <h2>راهنمای همین مرحله</h2>
            <p>{[
              "تنوع یعنی ترکیب مشخص رنگ، گارانتی یا ویژگی‌های دیگر کالا.",
              "موجودی آزاد بعد از کسر رزرو از موجودی کل به دست می‌آید.",
              "تنوع، فروشگاه و مبلغ را دوباره بررسی کنید. نتیجهٔ تغییر قیمت از «درخواست‌های من» قابل پیگیری است.",
            ][step]}</p>
            <dl>
              <div><dt>کالا</dt><dd>{w.product.name}</dd></div>
              <div><dt>تنوع</dt><dd>{w.variants.find(item => item.id === variant)?.values.map(value => value.value).join("، ") || "—"}</dd></div>
            </dl>
            <SectionHelp section="first-offer" label="راهنمای تصویری قیمت و موجودی"/>
          </aside></div>
        </DialogContent>
        <DialogActions>
          <Button disabled={pending} onClick={close}>
            انصراف
          </Button>
          {step > 0 && <Button type="button" disabled={pending} onClick={() => setStep(step - 1)}>مرحلهٔ قبل</Button>}
          {step < 2 ? <Button type="button" variant="contained" disabled={pending || !variant || !store}
            onClick={() => { setError(""); setStep(step + 1); }}>مرحلهٔ بعد</Button>
            : <Button type="submit" variant="contained" disabled={pending}>ثبت قیمت و موجودی</Button>}
        </DialogActions>
      </form>
    </Dialog>
  );
}

function VariantSelection({ workspace: w }: { workspace: ProductWorkspace }) {
  const { resolveVariant, surface } = useWorkspace();
  const [manual, setManual] = useState<Record<string, string>>();
  const best = [...w.offers]
    .filter(
      (o) =>
        o.store_active &&
        !o.sale_restricted &&
        o.available > 0 &&
        !o.gold_unavailable && (o.gold_pricing?.total_rial ?? o.price) > 0 &&
        w.variants.some((v) => v.id === o.variant_id),
    )
    .sort(
      (a, b) =>
        (a.gold_pricing?.total_rial ?? a.price) - (b.gold_pricing?.total_rial ?? b.price) ||
        a.lead_days - b.lead_days ||
        a.id.localeCompare(b.id),
    )[0];
  const automatic =
    w.variants.find((v) => v.id === best?.variant_id) ?? w.variants[0];
  const selection =
    manual ??
    Object.fromEntries(
      automatic?.values.map((v) => [v.attribute_id, v.value]) ?? [],
    );
  const setSelection = setManual;
  const complete = w.axes.every((a) => !!selection[a.id]);
  const values = w.axes.map((a) => ({
    attribute_id: a.id,
    value: selection[a.id] ?? "",
  }));
  const query = useQuery({
    queryKey: ["variant-resolution", surface, w.product.id, values],
    queryFn: () => resolveVariant(w.product.id, values),
    enabled: complete,
  });
  return (
    <section className="product-workspace-section">
      <Alert severity="info">
        پیش‌نمایش انتخاب تنوع با داده جاری عرضه‌ها؛ این بخش ثبت سفارش یا محاسبه
        قیمت نهایی خرید نیست. در حالت خودکار، ارزان‌ترین عرضهٔ موجود و سپس تأمین
        زودتر انتخاب می‌شود.
      </Alert>
      <Button onClick={() => setManual(undefined)}>
        انتخاب خودکار بر اساس قیمت و تأمین
      </Button>
      {w.axes.map((a) => (
        <div className="variant-chip-group" key={a.id}>
          <div>
            <OptionSelect
              label={a.name}
              multiple={false}
              options={a.options.map((option) => ({
                id: String(option),
                name: String(option),
                selected: selection[a.id] === option,
                disabled: false,
                onSelect: () => setSelection({ ...selection, [a.id]: option }),
              }))}
            />
          </div>
        </div>
      ))}
      {!complete && <p>مقادیر همه محورهای تنوع را انتخاب کنید.</p>}
      {query.isFetching && <p role="status">در حال دریافت انتخاب…</p>}
      {query.isError && (
        <Alert
          severity={
            query.error instanceof ApiError && query.error.status === 404
              ? "info"
              : "error"
          }
        >
          {query.error instanceof ApiError && query.error.status === 404
            ? "برای این ترکیب هنوز تنوعی تعریف نشده است."
            : errorMessage(query.error)}
        </Alert>
      )}
      {query.data && (
        <div data-testid="resolved-variant">
          <p>
            تنوع انتخاب‌شده: <b>{variantName(query.data.variant)}</b><WarrantyCaption axes={w.axes} values={query.data.variant?.values} />
            <small dir="ltr">{variantCode(w, query.data.variant.id)}</small>
          </p>
          <DataTable
            rows={query.data.offers}
            empty="این تنوع عرضه قابل تخصیص در محدوده دسترسی شما ندارد."
            columns={[
              {
                title: "فروشنده",
                render: (o) => w.stores.find((s) => s.id === o.store_id)?.name,
              },
              { title: "قیمت نهایی نقدی", render: (o) => o.gold_unavailable ? "نرخ یا پروفایل نامعتبر" : money(o.gold_pricing?.total_rial ?? o.price) },
              { title: "قابل تخصیص", render: (o) => o.available },
              {
                title: "وقفه تأمین",
                render: (o) =>
                  `${o.lead_days} روز ${o.lead_day_basis === "calendar" ? "تقویمی" : "کاری"}`,
              },
            ]}
          />
        </div>
      )}
    </section>
  );
}
