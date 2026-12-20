import { catalogReference, productLink } from "../../shared/catalog-links";
import { WorkNavigation } from "../../shared/workspace-layout";
import { WarrantyCaption } from "./warranty-settings";
import { GuidedFormTitle } from "../../shared/section-help";
import { CreateButton } from "../../shared/create-button";
import { SectionHelp } from "../../shared/section-help";
import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Dialog,
  DialogContent,
  DialogActions,
  TextField,
  MenuItem,
} from "@mui/material";
import { Link, useSearchParams } from "react-router-dom";
import { useWorkspace } from "../../shared/workspace";
import { DataTable, PageHeader, Status } from "../../shared/components";
import type { CatalogInput, Product } from "../../shared/types";
import {
  ProductCatalogFilters,
  emptyProductFilters,
  filterProductRows,
} from "./product-catalog-filters";
import { ProductQuickDialog } from "./product-workspace";
import { money, number } from "../../shared/format";
import {
  ProductContentFields,
  emptyProductContent,
} from "./product-content-fields";

export function SellerCatalogPage() {
  const { state, execute, uploadIcon, busy } = useWorkspace();
  const [params, setParams] = useSearchParams();
  const tab = params.get("tab") === "catalog" ? "catalog" : params.get("tab") === "requests" ? "requests" : "offers";
  const emptyStock = params.get("stock")==="empty";
  const query = params.get("q") ?? "";
  const [filters, setFilters] = useState({...emptyProductFilters,query}),
    [target, setTarget] = useState<{ id: string; tab: number }>(),
    [editor, setEditor] = useState<Product | "new">(),
    [cancelRequest, setCancelRequest] = useState<Product>(),
    [error, setError] = useState("");
  useEffect(()=>setFilters(current=>({...current,query})),[query]);
  const mine = new Set(state.offers?.map((o) => o.product_id));
  const rows = filterProductRows(state, tab === "offers" ? { ...filters, stock: "all" } : filters).filter(
    (p) => p.status === "published" && (tab === "catalog" || mine.has(p.id)) &&
      (!emptyStock || tab !== "offers" || state.offers?.some(o=>o.product_id===p.id && o.stock - o.reserved <= 0)),
  );
  const requests = state.products?.filter((p) => p.request_store_id) ?? [];
  const priceRequests = state.offer_revisions ?? [];
  const offersByProduct = new Map<string, NonNullable<typeof state.offers>>();
  for (const offer of state.offers ?? []) {
    const offers = offersByProduct.get(offer.product_id) ?? [];
    offers.push(offer);
    offersByProduct.set(offer.product_id, offers);
  }
  const upload = async (
    p: Product,
    file: File | undefined,
    kind: "product" | "product-gallery",
  ) => {
    if (!file) return;
    setError("");
    try {
      await uploadIcon({
        target: p.id,
        kind,
        version: p.version,
        key: crypto.randomUUID(),
        file,
      });
    } catch (e) {
      setError((e as Error).message);
    }
  };

  const navigation = <WorkNavigation label="کاتالوگ فروشنده" items={[
    { to: "/products", label: "کالاهای در فروش", current: tab === "offers" },
    { to: "/products?tab=catalog", label: "کاتالوگ مجاز", current: tab === "catalog" },
    { to: "/products?tab=requests", label: "درخواست‌های من", current: tab === "requests" },
  ]}/>;
  const variants = new Map((state.variants ?? []).map(variant => [variant.id, variant]));
  const pendingOffers = new Set(priceRequests.filter(row => row.state === "pending").map(row => row.offer_id));
  const offerRows = (tab === "offers" ? rows : []).flatMap(product =>
    (offersByProduct.get(product.id) ?? []).filter(offer =>
      (!emptyStock || offer.stock <= offer.reserved) &&
      (filters.stock === "all" || (filters.stock === "yes") === (offer.stock > offer.reserved)),
    ).map(offer => ({ id: offer.id, offer, product, variant: variants.get(offer.variant_id) })),
  );
  return (
    <>
      <PageHeader
        title="قیمت و موجودی فروشگاه"
        description="قیمت فروش و تعداد قابل فروش را کنار هم ببینید." areaNavigation={false}
        action={
          <><SectionHelp section={tab === "requests" ? "product-request" : tab === "catalog" ? "scope" : "offer"} label="راهنمای قیمت و موجودی"/>{tab !== "catalog" && <CreateButton onClick={() => setParams({tab: "catalog"})}>ثبت قیمت کالا</CreateButton>}</>
        }
      />
      {error && <Alert severity="error">{error}</Alert>}
      {tab !== "requests" && <>
      {emptyStock&&tab==="offers"&&<Alert action={<Button onClick={()=>setParams({})}>حذف فیلتر</Button>}>عرضه‌های بدون موجودی آزاد</Alert>}

      {tab === "offers" && <DataTable intro={navigation} compactToolbar countLabel="تنوع"
        rows={offerRows} searchable={false} refresh={true}
        empty="عرضه‌ای پیدا نشد. برای ثبت قیمت یک کالا از کاتالوگ مجاز شروع کنید."
        filters={<ProductCatalogFilters state={state} value={filters} seller onChange={setFilters}/>}
        columns={[
          { title: "کالا و تنوع", render: ({product,variant,offer}) => <><b>{product.name}</b>
            <small>{variant?.values.map(value => value.value).join("، ") || product.public_code}</small>
            <WarrantyCaption axes={state.attributes ?? []} values={variant?.values}/>
            {state.stores && state.stores.length > 1 && <small>{state.stores.find(store => store.id === offer.store_id)?.name}</small>}
          </> },
          { title: "قیمت فروش", render: ({offer}) => offer.gold?.profile_id ? "بر اساس نرخ روز" : offer.price > 0 ? money(offer.price) : "تعریف نشده" },
          { title: "موجودی آزاد", render: ({offer}) => <>{number(offer.stock - offer.reserved)} عدد{offer.reserved > 0 && <small>{number(offer.reserved)} عدد رزرو</small>}</> },
          { title: "وضعیت", render: ({offer}) => pendingOffers.has(offer.id) ? <Status value="pending" text="تغییر در انتظار بررسی"/> :
            offer.stock <= offer.reserved ? <Status value="on-hold" text="بدون موجودی آزاد"/> : <Status value="success" text="دارای موجودی"/> },
          { title: "عملیات", render: ({product,offer}) => <Button component={Link} variant="outlined" size="small"
              to={productLink(product) + "?offer=" + encodeURIComponent(catalogReference("o", offer.id))}>قیمت و تعداد</Button> },
        ]}/>}
      {tab === "catalog" && <DataTable intro={navigation}
        actions={
          <CreateButton
            variant="contained"
            disabled={
              busy ||
              !Object.keys(state.catalog_request_categories ?? {}).length
            }
            onClick={() => setEditor("new")}
          >
            درخواست محصول جدید
          </CreateButton>
        }
        refresh={true}
        filters={
          <ProductCatalogFilters
            state={state}
            value={filters}
            seller
            onChange={setFilters}
          />
        }
        rows={rows}
        searchable={false}
        empty="محصولی با این فیلترها در کاتالوگ مجاز پیدا نشد."
        mobileRow={p=><><h3>{p.name}</h3><small>{p.public_code}</small><Button variant="outlined" onClick={()=>setTarget({id:p.id,tab:1})}>تعریف قیمت و موجودی</Button><Button component={Link} to={productLink(p)}>جزئیات محصول</Button></>}
        columns={[
          {
            title: "محصول",
            render: (p) => (
              <>
                <b>{p.name}</b>
                <small>{p.public_code}</small>
              </>
            ),
          },
          {
            title: "دسته",
            render: (p) =>
              state.categories?.find((c) => c.id === p.category_id)?.name,
          },
          { title: "عرضه‌های شما", render: row => number(offersByProduct.get(row.id)?.length ?? 0) },
          {
            title: "عملیات",
            render: (p) => {
              const direct = offersByProduct.get(p.id)?.length === 1 ? offersByProduct.get(p.id)?.[0] : undefined;
              return <>
                {direct ? <Button component={Link} to={productLink(p) + "?offer=" + encodeURIComponent(catalogReference("o", direct.id))} variant="outlined">تغییر قیمت و موجودی</Button> : <Button variant="outlined" onClick={() => setTarget({ id: p.id, tab: 1 })}>
                  {tab==="catalog"?"تعریف قیمت و موجودی":"ویرایش قیمت و موجودی"}
                </Button>}
                <Button component={Link} to={productLink(p)}>
                  جزئیات محصول
                </Button>
                <Button onClick={() => setTarget({ id: p.id, tab: 0 })}>
                  تنوع‌ها
                </Button>
              </>;
            },
          },
        ]}
      />}
      </>}
      {tab === "requests" && <div className="work-queue">{navigation}</div>}
      {tab === "requests" && priceRequests.length > 0 && <section className="panel">
        <h2>درخواست‌های قیمت و تخفیف</h2>
        <DataTable showExport={false} rows={priceRequests} columns={[
          {title:"کالا",render:row => state.products?.find(product => product.id === row.product_id)?.name ?? "عرضهٔ فروشگاه"},
          {title:"قیمت پیشنهادی",render:row => money(row.price)},
          {title:"وضعیت",render:row => <Status value={row.state} text={({pending:"در انتظار بررسی",applied:"اعمال شد",approved:"تأیید شد",rejected:"رد شد",superseded:"جایگزین شده"} as Record<string,string>)[row.state]}/>},
          {title:"نتیجه یا دلیل",render:row => row.reason || "—"},
          {title:"عملیات",render:row => <Button component={Link} to={productLink({ id: row.product_id }) + "?tab=requests"} variant="outlined">پروندهٔ کالا</Button>},
        ]}/>
      </section>}
      {tab==="requests" && <section className="panel">
        <h2>درخواست‌های محصول من</h2>
        <p>
          پیش‌نویس را تکمیل کنید، تصویر اصلی را بارگذاری و سپس از ویرایش برای
          بررسی ارسال کنید. قبل از تأیید، محصول قابل خرید نیست.
        </p>
        <DataTable
          actions={
            <CreateButton
              variant="contained"
              disabled={
                busy ||
                !Object.keys(state.catalog_request_categories ?? {}).length
              }
              onClick={() => setEditor("new")}
            >
              درخواست محصول جدید
            </CreateButton>
          }
          refresh={true}
          rows={requests}
          empty="هنوز درخواستی ندارید. برای کالایی که در کاتالوگ مجاز نیست، درخواست محصول جدید ثبت کنید."
          columns={[
            {
              title: "محصول",
              render: (p) => (
                <>
                  <b>{p.name}</b>
                  <small>{p.public_code}</small>
                </>
              ),
            },
            {
              title: "وضعیت",
              render: (p) => (
                <>
                  <Status value={p.status} />
                  {p.content_revision?.reason && (
                    <p>{p.content_revision.reason}</p>
                  )}
                  {p.linked_product_id && (
                    <Button
                      component={Link}
                      to={productLink({ id: p.linked_product_id })}
                    >
                      محصول مرجع موجود
                    </Button>
                  )}
                </>
              ),
            },
            {
              title: "عملیات",
              render: (p) => (
                <>
                  <Button component={Link} to={productLink(p)}>
                    جزئیات و تنوع‌ها
                  </Button>
                  {p.status !== "published" && p.status !== "withdrawn" && !p.linked_product_id && (
                    <>
                      <Button
                        disabled={
                          busy || p.content_revision?.state === "pending"
                        }
                        onClick={() => setEditor(p)}
                      >
                        تکمیل و ارسال درخواست
                      </Button>
                      <Button color="error" disabled={busy} onClick={() => { setError(""); setCancelRequest(p); }}>
                        {p.status === "pending" ? "پس‌گرفتن درخواست" : "لغو پیش‌نویس"}
                      </Button>
                      <Button
                        component="label"
                        disabled={
                          busy || p.content_revision?.state === "pending"
                        }
                      >
                        تصویر اصلی
                        <input
                          hidden
                          type="file"
                          accept="image/png,image/jpeg,image/webp"
                          aria-label={`تصویر اصلی ${p.name}`}
                          onChange={(e) =>
                            void upload(p, e.target.files?.[0], "product")
                          }
                        />
                      </Button>
                      <Button
                        component="label"
                        disabled={
                          busy || p.content_revision?.state === "pending"
                        }
                      >
                        تصویر گالری
                        <input
                          hidden
                          type="file"
                          accept="image/png,image/jpeg,image/webp"
                          aria-label={`تصویر گالری ${p.name}`}
                          onChange={(e) =>
                            void upload(
                              p,
                              e.target.files?.[0],
                              "product-gallery",
                            )
                          }
                        />
                      </Button>
                    </>
                  )}
                </>
              ),
            },
          ]}
        />
      </section>}
      {cancelRequest && <Dialog open fullWidth maxWidth="xs" onClose={() => !busy && setCancelRequest(undefined)}>
        <GuidedFormTitle>{cancelRequest.status === "pending" ? "پس‌گرفتن درخواست" : "لغو پیش‌نویس"}</GuidedFormTitle>
        <DialogContent dividers>
          <p>{cancelRequest.status === "pending" ? "درخواست به پیش‌نویس برمی‌گردد و می‌توانید دوباره آن را تکمیل و ارسال کنید." : "درخواست از صف کار خارج می‌شود و سابقهٔ آن باقی می‌ماند."}</p>
          {error && <Alert severity="error">{error}</Alert>}
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={() => setCancelRequest(undefined)}>انصراف</Button>
          <Button variant="contained" color="error" disabled={busy} onClick={() => void execute({
            action: "product.request.cancel", target: cancelRequest.id, version: cancelRequest.version,
          }).then(() => setCancelRequest(undefined), reason => setError(reason instanceof Error ? reason.message : "تغییر وضعیت درخواست انجام نشد."))}>تأیید</Button>
        </DialogActions>
      </Dialog>}
      {target && (
        <ProductQuickDialog
          id={target.id}
          initialTab={target.tab}
          close={() => setTarget(undefined)}
        />
      )}
      {editor && (
        <SellerProductEditor
          product={editor === "new" ? undefined : state.products?.find(p=>p.id===editor.id) ?? editor}
          close={() => setEditor(undefined)}
          execute={execute}
        />
      )}
    </>
  );
}

function SellerProductEditor({
  product: p,
  close,
  execute,
}: {
  product?: Product;
  close: () => void;
  execute: ReturnType<typeof useWorkspace>["execute"];
}) {
  const { state, busy } = useWorkspace();
  const revision = p?.content_revision;
  const [store, setStore] = useState(
    p?.request_store_id ??
      Object.keys(state.catalog_request_categories ?? {})[0] ??
      "",
  );
  const [input, setInput] = useState<CatalogInput>({
    name: revision?.name ?? p?.name ?? "",
    english_name: revision?.english_name ?? p?.english_name ?? "",
    description: revision?.description ?? p?.description ?? "",
    category_id: p?.category_id ?? "",
    brand_id: revision?.brand_id ?? p?.brand_id ?? "",
    parent_id: "",
    published: false,
    model: "shared",
    content: revision?.content ?? p?.content ?? emptyProductContent(),
    attributes: revision?.attributes ?? p?.attributes ?? [],
  });
  const [key, setKey] = useState(crypto.randomUUID()),
    [error, setError] = useState("");
  const change = (value: Partial<CatalogInput>) => {
    setInput({ ...input, ...value });
    setKey(crypto.randomUUID());
  };
  const category = state.categories?.find((c) => c.id === input.category_id);
  const save = async (submit: boolean) => {
    setError("");
    try {
      await execute({
        action: p
          ? submit
            ? "product.content.submit"
            : "product.request.save"
          : "product.request.create",
        target: p?.id,
        version: p?.version,
        store_id: store,
        catalog: {
          ...input,
          content: input.content
            ? {
                ...input.content,
                advantages: input.content.advantages.filter((x) => x.trim()),
                disadvantages: input.content.disadvantages.filter((x) =>
                  x.trim(),
                ),
              }
            : undefined,
        },
        idempotency_key: key,
      });
      close();
    } catch (e) {
      setError((e as Error).message);
      setKey(crypto.randomUUID());
    }
  };
  return (
    <Dialog open fullWidth maxWidth="lg" onClose={() => !busy && close()}>
      <GuidedFormTitle section="product-request">
        {p ? "تکمیل درخواست محصول" : "پیش‌نویس محصول جدید"}
      </GuidedFormTitle>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void save(false);
        }}
      >
        <DialogContent className="product-form">
          {error && <Alert severity="error">{error}</Alert>}
          {!p && (
            <Alert severity="info">
              ابتدا پیش‌نویس را ذخیره کنید؛ سپس تصویر و تنوع‌ها را تکمیل و محصول
              را برای تأیید ادمین ارسال کنید.
            </Alert>
          )}
          <TextField
            select
            label="فروشگاه درخواست‌کننده"
            value={store}
            disabled={busy || !!p}
            required
            onChange={(e) => {
              setStore(e.target.value);
              change({ category_id: "", attributes: [] });
            }}
          >
            {Object.keys(state.catalog_request_categories ?? {}).map((id) => (
              <MenuItem key={id} value={id}>
                {state.stores?.find((s) => s.id === id)?.name}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            label="نام فارسی محصول"
            required
            value={input.name}
            inputProps={{ maxLength: 160 }}
            onChange={(e) => change({ name: e.target.value })}
          />
          <TextField
            label="نام انگلیسی محصول"
            value={input.english_name}
            onChange={(e) => change({ english_name: e.target.value })}
          />
          <TextField
            select
            label="دسته محصول"
            required
            disabled={!!p}
            value={input.category_id}
            onChange={(e) =>
              change({ category_id: e.target.value, attributes: [] })
            }
          >
            {(state.catalog_request_categories?.[store] ?? []).map((id) => (
              <MenuItem key={id} value={id}>
                {state.categories?.find((c) => c.id === id)?.name}
              </MenuItem>
            ))}
          </TextField>
          <TextField
            select
            label="برند محصول"
            value={input.brand_id}
            onChange={(e) => change({ brand_id: e.target.value })}
          >
            <MenuItem value="">بدون برند</MenuItem>
            {state.brands
              ?.filter((b) => b.active)
              .map((b) => (
                <MenuItem key={b.id} value={b.id}>
                  {b.name}
                </MenuItem>
              ))}
          </TextField>
          {(category?.bindings ?? [])
            .filter((b) => !b.axis)
            .map((b) => {
              const a = state.attributes?.find((x) => x.id === b.attribute_id);
              if (!a) return null;
              return (
                <TextField
                  key={a.id}
                  select={a.kind === "enum"}
                  label={a.name}
                  value={
                    input.attributes?.find((x) => x.attribute_id === a.id)
                      ?.value ?? ""
                  }
                  onChange={(e) =>
                    change({
                      attributes: [
                        ...(input.attributes ?? []).filter(
                          (x) => x.attribute_id !== a.id,
                        ),
                        ...(e.target.value
                          ? [{ attribute_id: a.id, value: e.target.value }]
                          : []),
                      ],
                    })
                  }
                >
                  {a.kind === "enum"
                    ? [
                        <MenuItem value="" key="empty">
                          تعیین نشده
                        </MenuItem>,
                        ...a.options.map((v) => (
                          <MenuItem key={v} value={v}>
                            {v}
                          </MenuItem>
                        )),
                      ]
                    : undefined}
                </TextField>
              );
            })}
          <ProductContentFields
            value={input.content ?? emptyProductContent()}
            onChange={(content) => change({ content })}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={close} disabled={busy}>
            انصراف
          </Button>
          <Button type="submit" disabled={busy} variant="outlined">
            ذخیره پیش‌نویس
          </Button>
          {p && (
            <Button
              variant="contained"
              disabled={busy || !input.name.trim() || !p.image_id}
              onClick={() => void save(true)}
            >
              ارسال برای بررسی ادمین
            </Button>
          )}
        </DialogActions>
      </form>
    </Dialog>
  );
}
