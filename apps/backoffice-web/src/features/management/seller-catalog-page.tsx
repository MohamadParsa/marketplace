import { CreateButton } from "../../shared/create-button";
import { SectionHelp } from "../../shared/section-help";
import { useState } from "react";
import {
  Alert,
  Button,
  Dialog,
  DialogTitle,
  DialogContent,
  DialogActions,
  TextField,
  MenuItem,
  Tabs,
  Tab,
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
  const [filters, setFilters] = useState(emptyProductFilters),
    [target, setTarget] = useState<{ id: string; tab: number }>(),
    [editor, setEditor] = useState<Product | "new">(),
    [error, setError] = useState("");
  const mine = new Set(state.offers?.map((o) => o.product_id));
  const rows = filterProductRows(state, filters).filter(
    (p) => p.status === "published" && (tab === "catalog" || mine.has(p.id)) &&
      (!emptyStock || tab !== "offers" || state.offers?.some(o=>o.product_id===p.id && o.stock - o.reserved <= 0)),
  );
  const requests = state.products?.filter((p) => p.request_store_id) ?? [];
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
  return (
    <>
      <PageHeader
        title="محصولات و عرضه‌های فروشگاه"
        description="محتوای مشترک با بررسی ادمین؛ قیمت و موجودی مستقل برای فروشگاه شما"
        action={
          <div className="vitrine-actions"><SectionHelp section={tab === "requests" ? "product-request" : tab === "catalog" ? "scope" : "offer"} label="راهنمای کاتالوگ و عرضه" /></div>
        }
      />
      {error && <Alert severity="error">{error}</Alert>}
      <Tabs
        value={tab}
        onChange={(_, value: string) => setParams(value==="offers" ? {} : {tab:value})}
        aria-label="کاتالوگ فروشنده"
        variant="scrollable" scrollButtons="auto"
      >
        <Tab value="offers" label={`عرضه‌های من (${number(mine.size)})`} />
        <Tab value="catalog" label="کاتالوگ مجاز" />
        <Tab value="requests" label={`درخواست‌ها (${number(requests.length)})`} />
      </Tabs>
      {tab !== "requests" && <>
      <p>{tab==="offers" ? "عرضه یعنی قیمت و موجودی یک تنوع برای فروشگاه شما." : "کاتالوگ مجاز شامل محصولاتی است که می‌توانید برایشان قیمت و موجودی ثبت کنید."}</p>
      {emptyStock&&tab==="offers"&&<Alert action={<Button onClick={()=>setParams({})}>حذف فیلتر</Button>}>عرضه‌های بدون موجودی آزاد</Alert>}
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
        filters={
          <ProductCatalogFilters
            state={state}
            value={filters}
            onChange={setFilters}
          />
        }
        rows={rows}
        searchable={false}
        empty={tab==="offers"?"عرضه‌ای برای این فیلترها پیدا نشد. برای افزودن عرضه، کاتالوگ مجاز را باز کنید.":"محصولی با این فیلترها در کاتالوگ مجاز پیدا نشد."}
        mobileRow={p=><><h3>{p.name}</h3><small>{p.public_code}</small><Button variant="outlined" onClick={()=>setTarget({id:p.id,tab:1})}>{tab==="catalog"?"تعریف قیمت و موجودی":"ویرایش قیمت و موجودی"}</Button><Button component={Link} to={`/products/${p.id}`}>جزئیات محصول</Button></>}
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
          {
            title: "عرضه‌های من",
            render: (p) =>
              String(
                state.offers?.filter((o) => o.product_id === p.id).length ?? 0,
              ).replace(/\d/g, (d) => "۰۱۲۳۴۵۶۷۸۹"[+d]),
          },
          {
            title: "قیمت و موجودی فروشگاه من",
            render: (p) => state.offers?.filter(o => o.product_id === p.id).map(o => <small key={o.id}>{state.stores?.find(s => s.id === o.store_id)?.name} · {o.price > 0 ? money(o.price) : "قیمت قابل خرید ندارد"} · موجودی {number(o.stock)} / آزاد {number(o.stock - o.reserved)}</small>),
          },
          {
            title: "عملیات",
            render: (p) => (
              <>
                <Button variant="outlined" onClick={() => setTarget({ id: p.id, tab: 1 })}>
                  {tab==="catalog"?"تعریف قیمت و موجودی":"ویرایش قیمت و موجودی"}
                </Button>
                <Button component={Link} to={`/products/${p.id}`}>
                  جزئیات محصول
                </Button>
                <Button onClick={() => setTarget({ id: p.id, tab: 0 })}>
                  تنوع‌ها
                </Button>
              </>
            ),
          },
        ]}
      />
      </>}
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
                      to={`/products/${p.linked_product_id}`}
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
                  <Button component={Link} to={`/products/${p.id}`}>
                    جزئیات و تنوع‌ها
                  </Button>
                  {p.status !== "published" && !p.linked_product_id && (
                    <>
                      <Button
                        disabled={
                          busy || p.content_revision?.state === "pending"
                        }
                        onClick={() => setEditor(p)}
                      >
                        تکمیل و ارسال درخواست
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
      <DialogTitle>
        {p ? "تکمیل درخواست محصول" : "پیش‌نویس محصول جدید"}
      </DialogTitle>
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
