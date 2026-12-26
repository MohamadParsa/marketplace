import { catalogID, catalogReference } from "../../shared/catalog-links";
import { CategoryOutlined, FactCheckOutlined, SellOutlined } from "@mui/icons-material";
import { WorkQueue, WorkQueueRow } from "../../shared/workspace-layout";
import { GuidedFormTitle } from "../../shared/section-help";
import { SellerCatalogPage } from "./seller-catalog-page";
import { SellerOfferReviewPanel } from "./seller-offer-review-panel";
import { CatalogChoice } from "./catalog-choice";
import { BrandCatalogGrid } from "./brand-catalog-grid";
import { CategorySalesDialog } from "../commerce/sales-methods-page";
import { CategoryCatalogGrid } from "./category-catalog-grid";
import { ManagementPage } from "./management-page";
import { TaskSteps } from "../../shared/task-steps";
import { EditorTabs } from "../../shared/editor-tabs";
import { useEffect, useRef, useState, type FormEvent } from "react";
import {
  Alert,
  Button,
  Dialog,
  DialogContent,
  DialogActions,
} from "@mui/material";
import { Link, useSearchParams } from "react-router-dom";
import { useWorkspace } from "../../shared/workspace";
import { PageHeader } from "../../shared/components";
import type {
  CatalogInput,
  Product,
  CategorySEO,
  ProductSEOTemplate,
} from "../../shared/types";
import { CategoryTree } from "./category-tree";
import { CategoryEditFields } from "./category-edit-fields";
import {
  ProductContentFields,
  emptyProductContent,
} from "./product-content-fields";
const empty: CatalogInput = {
  name: "",
  english_name: "",
  description: "",
  category_id: "",
  brand_id: "",
  parent_id: "",
  published: false,
  seo: { meta_title: "", meta_keywords: "", meta_description: "" },
  attributes: [],
};
const slugify = (s: string) =>
  s
    .trim()
    .replace(/([a-z0-9])([A-Z])/g, "$1-$2")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
export function CatalogPage({
  section,
}: {
  section: "products" | "categories" | "brands";
}) {
  const { state, execute, busy, can, surface } = useWorkspace();
  const [params, setParams] = useSearchParams();
  const view = params.get("view");
  const opened = useRef("");
  const [editorTab, setEditorTab] = useState("general");
  const [salesCategory, setSalesCategory] = useState<string>();
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [editing, setEditing] = useState<{
    kind: "product" | "category" | "brand";
    id?: string;
    version?: number;
    key: string;
    input: CatalogInput;
  }>();
  async function run(fn: () => Promise<void>, message = "تغییرات ذخیره شد.") {
    setError("");
    setNotice("");
    try {
      await fn();
      setNotice(message);
    } catch (e) {
      setError(e instanceof Error ? e.message : "ذخیره انجام نشد.");
      throw e;
    }
  }
  function open(
    kind: "product" | "category" | "brand",
    row?: {
      id: string;
      name: string;
      version: number;
      display_priority?: number;
      english_name?: string;
      slug?: string;
      public_code?: string;
      description?: string;
      category_id?: string;
      brand_id?: string;
      parent_id?: string;
      published?: boolean;
      active?: boolean;
      status?: string;
      seo?: CategorySEO;
      product_seo_template?: ProductSEOTemplate;
      content?: Product["content"];
      attributes?: { attribute_id: string; value: string }[];
    },
  ) {
    setError("");
    setEditing({
      key: crypto.randomUUID(),
      kind,
      id: row?.id,
      version: row?.version,
      input: row
        ? {
            active: kind === "product" ? row.active !== false : undefined,
            name: row.name,
            display_priority:
              kind === "category" ? row.display_priority : undefined,
            english_name: row.english_name ?? "",
            slug: kind !== "product" ? row.slug : undefined,
            description: row.description ?? "",
            seo: row.seo ?? {
              meta_title: "",
              meta_keywords: "",
              meta_description: "",
            },
            product_seo_template: row.product_seo_template,
            content: row.content ?? {
              ...emptyProductContent(),
              full_description: row.description
                ? "<p>" +
                  row.description
                    .replace(/&/g, "&amp;")
                    .replace(/</g, "&lt;")
                    .replace(/>/g, "&gt;")
                    .replace(/\n/g, "<br>") +
                  "</p>"
                : "",
            },
            attributes: row.attributes ?? [],
            category_id: row.category_id ?? "",
            brand_id: row.brand_id ?? "",
            parent_id: row.parent_id ?? "",
            published:
              row.published ?? row.active ?? row.status === "published",
          }
        : {
            ...empty,
            active: kind === "product" ? true : undefined,
            content: emptyProductContent(),
          },
    });
  }
  useEffect(() => setEditorTab(editing?.kind === "product" && params.get("edit") === "content" ? "content" : "general"), [editing?.kind, editing?.id, params]);
  const closeEditing = () => {
    setEditing(undefined);
    const next = new URLSearchParams(params);
    for (const key of ["create", "category", "brand", "product", "edit"])
      next.delete(key);
    setParams(next, { replace: true });
  };
  useEffect(() => {
    if (surface !== "backoffice") return;
    const kind =
      section === "categories"
        ? "category"
        : section === "brands"
          ? "brand"
          : "product";
    const create = params.get("create") === kind;
    const id = catalogID(kind === "category" ? "c" : kind === "brand" ? "b" : "p", params.get(kind) ?? "");
    const marker = create ? `new-${kind}` : id;
    if (!marker) {
      opened.current = "";
      return;
    }
    if (opened.current === marker) return;
    if (create) {
      opened.current = marker;
      open(kind);
      return;
    }
    const row = (
      kind === "category"
        ? state.categories
        : kind === "brand"
          ? state.brands
          : state.products
    )?.find((r) => r.id === id);
    if (row) {
      opened.current = marker;
      open(kind, row);
    }
  }, [
    params,
    section,
    surface,
    state.categories,
    state.products,
    state.brands,
  ]);
  const productSteps = ["general","content","attrs","review"];
  const creatingProduct = editing?.kind === "product" && !editing.id;
  async function save(e: FormEvent) {
    e.preventDefault();
    if (
      surface !== "backoffice" ||
      !editing ||
      !can(
        `catalog.${editing.kind}.${editing.id ? "update" : "create"}`,
        "management",
      )
    )
      return;
    if (
      editing.kind === "product" &&
      (!editing.input.category_id ||
        (editing.input.model === "independent" &&
          !editing.input.owner_store_id))
    ) {
      setError("دسته و در محصول مستقل، فروشگاه مالک را انتخاب کنید.");
      return;
    }
    if (creatingProduct && editorTab !== "review") {
      setError("");
      setEditorTab(productSteps[productSteps.indexOf(editorTab)+1]);
      return;
    }
    const original = state.categories?.find((c) => c.id === editing.id);
    if (
      editing.kind === "category" &&
      original?.published &&
      editing.input.slug !== original.slug &&
      !window.confirm(
        "تغییر آدرس دسته منتشرشده؟ آدرس قبلی به آدرس جدید هدایت می‌شود.",
      )
    )
      return;
    try {
      await run(() =>
        execute({
          action: `catalog.${editing.kind}.${editing.id ? "update" : "create"}`,
          target: editing.id,
          version: editing.version,
          idempotency_key: editing.key,
          catalog: {
            ...editing.input,
            confirm_slug_change:
              editing.kind === "category" &&
              !!original?.published &&
              editing.input.slug !== original.slug,
            content:
              editing.kind === "product" && editing.input.content
                ? {
                    ...editing.input.content,
                    advantages: editing.input.content.advantages
                      .map((s) => s.trim())
                      .filter(Boolean),
                    disadvantages: editing.input.content.disadvantages
                      .map((s) => s.trim())
                      .filter(Boolean),
                  }
                : undefined,
          },
        }),
      );
      closeEditing();
    } catch {
      /* form stays open */
    }
  }
  const generalFields = editing && <>
                  <label>
                    نام فارسی *
                    <input
                      required
                      maxLength={160}
                      value={editing.input.name}
                      onChange={(e) =>
                        setEditing({
                          ...editing,
                          input: { ...editing.input, name: e.target.value },
                        })
                      }
                    />
                  </label>
                  <>
                    <label>
                      نام انگلیسی
                      <input
                        dir="ltr"
                        maxLength={160}
                        value={editing.input.english_name}
                        onChange={(e) =>
                          setEditing({
                            ...editing,
                            input: {
                              ...editing.input,
                              english_name: e.target.value,
                            },
                          })
                        }
                      />
                    </label>
                    {editing.kind !== "product" && (
                      <label>
                        توضیحات
                        <textarea
                          aria-label="توضیحات"
                          maxLength={4000}
                          rows={editing.kind === "brand" ? 2 : 3}
                          value={editing.input.description}
                          onChange={(e) =>
                            setEditing({
                              ...editing,
                              input: {
                                ...editing.input,
                                description: e.target.value,
                              },
                            })
                          }
                        />
                      </label>
                    )}
                  </>
                  {editing.kind === "brand" && (
                    <>
                      <label>
                        آدرس عمومی برند
                        <input dir="ltr" maxLength={80} pattern="[a-z0-9]+(?:-[a-z0-9]+)*" placeholder="apple" value={editing.input.slug??""}
                          onChange={event=>setEditing({...editing,input:{...editing.input,slug:event.target.value}})}/>
                        <small dir="ltr">/brand/{editing.input.slug||slugify(editing.input.english_name)||"…"}</small>
                        <small>از حروف کوچک انگلیسی، عدد و خط تیره استفاده کنید. اگر خالی باشد آدرس به‌صورت خودکار تعیین می‌شود. آدرس قبلی پس از تغییر معتبر می‌ماند.</small>
                      </label>
                      <Alert
                        severity={editing.input.published ? "info" : "warning"}
                      >
                        {editing.input.published
                          ? "برند فعال در نمایش عمومی استفاده می‌شود."
                          : "محصولات این برند تا فعال‌شدن آن از نمایش عمومی خارج می‌شوند؛ اتصال محصولات و سفارش‌های گذشته محفوظ می‌مانند."}
                        {editing.id &&
                          ` تعداد محصولات متصل: ${(state.products ?? []).filter((p) => p.brand_id === editing.id).length.toLocaleString("fa-IR")}`}
                      </Alert>
                      <small>
                        تصویر از دکمه «تصویر برند» روی ردیف مدیریت می‌شود؛ ابتدا
                        اطلاعات برند را ذخیره کنید.
                      </small>
                    </>
                  )}
                  {editing.kind === "product" && editing.id && (
                    <label>
                      کد عمومی محصول (فقط‌خواندنی)
                      <input
                        aria-label="کد عمومی محصول (فقط‌خواندنی)"
                        readOnly
                        dir="ltr"
                        value={
                          state.products?.find((p) => p.id === editing.id)
                            ?.public_code ?? "پس از ذخیره تخصیص می‌یابد"
                        }
                      />
                      <small dir="ltr">
                        /product/
                        {
                          state.products?.find((p) => p.id === editing.id)
                            ?.public_code
                        }
                      </small>
                    </label>
                  )}
                  {editing.kind === "product" && (
                    <>
                      <div>
                        <CategoryTree
                          label="دسته"
                          required
                          categories={state.categories ?? []}
                          value={editing.input.category_id}
                          disabled={!!editing.id}
                          allowRoot={false}
                          onChange={(id) =>
                            setEditing({
                              ...editing,
                              input: { ...editing.input, category_id: id },
                            })
                          }
                        />
                      </div>
                      {!editing.id && (
                        <>
                          <CatalogChoice
                            label="نوع محصول"
                            value={editing.input.model ?? "shared"}
                            options={[
                              { id: "shared", name: "مشترک" },
                              { id: "independent", name: "مستقل فروشگاه" },
                            ]}
                            onChange={(v) =>
                              setEditing({
                                ...editing,
                                input: {
                                  ...editing.input,
                                  model: v as "shared" | "independent",
                                  owner_store_id: "",
                                },
                              })
                            }
                          />
                          {editing.input.model === "independent" && (
                            <CatalogChoice
                              label="فروشگاه مالک"
                              value={editing.input.owner_store_id ?? ""}
                              options={(state.stores ?? [])
                                .filter((st) => st.active)
                                .map((st) => ({ id: st.id, name: st.name }))}
                              onChange={(v) =>
                                setEditing({
                                  ...editing,
                                  input: {
                                    ...editing.input,
                                    owner_store_id: v,
                                  },
                                })
                              }
                            />
                          )}
                        </>
                      )}
                      <CatalogChoice
                        label="برند"
                        value={editing.input.brand_id}
                        options={(state.brands ?? [])
                          .filter(
                            (b) => b.active || b.id === editing.input.brand_id,
                          )
                          .map((b) => ({
                            id: b.id,
                            name: b.name + (b.active ? "" : " (غیرفعال)"),
                          }))}
                        clearLabel="بدون برند"
                        onChange={(v) =>
                          setEditing({
                            ...editing,
                            input: { ...editing.input, brand_id: v },
                          })
                        }
                      />
                      <label className="home-admin-check">
                        <input
                          type="checkbox"
                          checked={editing.input.active !== false}
                          onChange={(e) =>
                            setEditing({
                              ...editing,
                              input: {
                                ...editing.input,
                                active: e.target.checked,
                              },
                            })
                          }
                        />
                        محصول فعال و مجاز به خرید باشد
                      </label>
                      {editing.input.active === false && (
                        <Alert severity="warning">
                          محصول از خانه حذف می‌شود؛ در PLP و PDP با برچسب
                          «غیرقابل خرید» و بدون قیمت و خرید باقی می‌ماند. انتشار
                          محتوا و سفارش گذشته محفوظ‌اند.
                        </Alert>
                      )}
                      {!editing.id && (
                        <div className="catalog-code-guide">
                          <b>کد عمومی خودکار</b>
                          <code dir="ltr">chr-[id]</code>
                          <small>
                            پس از ذخیره تخصیص می‌یابد؛ شناسه مبدأ یا کد دلخواه
                            وارد نکنید. تصویر، تنوع و قیمت از اکشن‌های ردیف
                            تکمیل می‌شوند.
                          </small>
                        </div>
                      )}
                    </>
                  )}
                  {(editing.kind !== "product" || editing.id) && (
                    <label className="home-admin-check">
                      <input
                        type="checkbox"
                        disabled={editing.kind === "product" && !can("product.publish", "management")}
                        checked={editing.input.published}
                        onChange={(e) =>
                          setEditing({
                            ...editing,
                            input: {
                              ...editing.input,
                              published: e.target.checked,
                            },
                          })
                        }
                      />
                      {editing.kind === "brand"
                        ? "برند فعال باشد"
                        : "منتشر شود"}
                    </label>
                  )}
                  {editing.kind === "product" && (
                    <small>
                      انتشار به نام، دسته منتشرشده، تصویر معتبر و عرضه موجود
                      نیاز دارد. تغییر دسته دارای تنوع در این مرحله فعال نیست.
                    </small>
                  )}

  </>;
  if(section==="products"&&surface==="seller") return <SellerCatalogPage/>;
  return (
    <>
      {section !== "products" && (
        <PageHeader
          title={section === "categories" ? "دسته‌بندی‌ها" : "برندها"}
          description={section === "categories"
            ? "ساختار درختی، انتشار و خصوصیات مستقل هر دسته"
            : "ایجاد، ویرایش و آیکن برندهای کاتالوگ"}
        />
      )}
      {error && (
        <Alert severity="error" onClose={() => setError("")}>
          {error}
        </Alert>
      )}
      {notice && (
        <Alert severity="success" onClose={() => setNotice("")}>
          {notice}
        </Alert>
      )}
      <section
        className="catalog-page-content"
      >
        {section === "products" && view === "review" && <>
          <PageHeader title="صف بررسی عرضه‌ها" description="درخواست‌های فروشندگان برای قیمت فروش و تخفیف" areaNavigation={false}/>
          <CatalogWorkspaceNav view="review"/>
          <SellerOfferReviewPanel/>
        </>}
        {section === "products" && (view === "taxonomy" || view === "attributes") && <CatalogStructure view={view}/>}
        {section === "products" && view !== "review" && view !== "taxonomy" && view !== "attributes" && (
          <ManagementPage
            section="products"
            navigation={<CatalogWorkspaceNav/>}
            onCatalogEdit={(row) => open("product", row)}
          />
        )}
        {section === "categories" && (
          <CategoryCatalogGrid onEdit={(row) => open("category", row)} />
        )}
        {section === "brands" && (
          <BrandCatalogGrid onEdit={(row) => open("brand", row)} />
        )}
      </section>
      <Dialog
        open={!!editing}
        onClose={() => !busy && closeEditing()}
        fullWidth
        className={editing?.kind === "category" ? "category-edit-modal" : undefined}
        maxWidth={editing?.kind === "brand" ? "sm" : "md"}
        dir="rtl"
      >
        <form onSubmit={save}>
          <GuidedFormTitle section={creatingProduct?"create-product":editing?.kind==="category"?"category-editor":undefined}>
            {editing?.id ? "ویرایش" : "ایجاد"}{" "}
            {editing?.kind === "product"
              ? "محصول"
              : editing?.kind === "category"
                ? "دسته"
                : "برند"}
          </GuidedFormTitle>
          <DialogContent className="catalog-edit-dialog">
            {error && <Alert severity="error">{error}</Alert>}
            <fieldset
              className="catalog-edit-fields"
              disabled={
                busy ||
                !editing ||
                !can(
                  `catalog.${editing.kind}.${editing.id ? "update" : "create"}`,
                  "management",
                )
              }
            >
{creatingProduct && <TaskSteps labels={["اطلاعات پایه","محتوا و سئو","ویژگی‌های کالا","بازبینی"]} current={productSteps.indexOf(editorTab)} onStep={step=>setEditorTab(productSteps[step])} busy={busy}/>}
{editing && (editing.kind === "product" ? <EditorTabs hideNavigation={creatingProduct} label="ویرایش محصول" value={editorTab} onChange={setEditorTab} disabled={busy} panels={[{id:"general",label:"اطلاعات پایه",content:<div className="compact-editor-grid">{generalFields}</div>},
{id:"content",label:"محتوا و سئو",content:<div className="compact-editor-grid">                  {editing.kind === "product" && (
                    <ProductContentFields
                      value={editing.input.content ?? emptyProductContent()}
                      onChange={(content) =>
                        setEditing({
                          ...editing,
                          input: { ...editing.input, content },
                        })
                      }
                    />
                  )}
</div>},
{id:"attrs",label:"ویژگی‌ها",content:<div className="compact-editor-grid">                  {editing.kind === "product" && (
                    <fieldset className="home-admin-form">
                      <legend>مقادیر خصوصیات همین دسته</legend>
                      <p>
                        این فهرست فقط از خصوصیات غیرمحورِ منتسب به دسته
                        انتخاب‌شده می‌آید. نمایش روی کارت و فیلتر در تنظیم دسته
                        تعیین می‌شود؛ رنگ/گارانتی و سایر محورهای تنوع در فرم
                        تنوع ثبت می‌شوند.
                      </p>
                      {editing.input.category_id && (
                        <Link
                          to={
                            "/categories?category=" +
                            encodeURIComponent(catalogReference("c", editing.input.category_id))
                          }
                        >
                          مشاهده تنظیم دسته و خصوصیات
                        </Link>
                      )}
                      {(
                        state.categories?.find(
                          (c) => c.id === editing.input.category_id,
                        )?.bindings ?? []
                      )
                        .filter((b) => !b.axis)
                        .map((b) => {
                          const a = state.attributes?.find(
                            (x) => x.id === b.attribute_id,
                          );
                          if (!a) return null;
                          const value =
                            editing.input.attributes?.find(
                              (x) => x.attribute_id === a.id,
                            )?.value ?? "";
                          const setValue = (v: string) =>
                            setEditing({
                              ...editing,
                              input: {
                                ...editing.input,
                                attributes: [
                                  ...(editing.input.attributes ?? []).filter(
                                    (x) => x.attribute_id !== a.id,
                                  ),
                                  ...(v
                                    ? [{ attribute_id: a.id, value: v }]
                                    : []),
                                ],
                              },
                            });
                          return (
                            <div className="home-admin-form" key={a.id}>
                              <b>
                                {a.name}
                                {a.unit ? " (" + a.unit + ")" : ""}
                              </b>
                              {a.kind === "enum" ? (
                                <CatalogChoice
                                  label={a.name}
                                  value={value}
                                  options={a.options.map((o) => ({
                                    id: o,
                                    name: o,
                                  }))}
                                  clearLabel="ثبت نشده"
                                  onChange={setValue}
                                />
                              ) : (
                                <input
                                  aria-label={a.name}
                                  type={a.kind === "number" ? "number" : "text"}
                                  step="any"
                                  maxLength={160}
                                  value={value}
                                  onChange={(e) => setValue(e.target.value)}
                                />
                              )}
                            </div>
                          );
                        })}
                      <small>
                        ویژگی‌ها فقط از انتساب صریح همین دسته می‌آیند. محورهای
                        تنوع از فرم تنوع مدیریت می‌شوند.
                      </small>
                    </fieldset>
                  )}
</div>}, ...(creatingProduct ? [{id:"review",label:"بازبینی",content:<div className="work-record-overview">
  <h3>اطلاعات پیش از ثبت محصول</h3>
  <dl className="work-record-facts">
    <div><dt>نام کالا</dt><dd>{editing.input.name}</dd></div>
    <div><dt>دسته</dt><dd>{state.categories?.find(row=>row.id===editing.input.category_id)?.name ?? "—"}</dd></div>
    <div><dt>برند</dt><dd>{state.brands?.find(row=>row.id===editing.input.brand_id)?.name ?? "بدون برند"}</dd></div>
    <div><dt>نوع کالا</dt><dd>{editing.input.model==="independent"?"مستقل":"مشترک"}</dd></div>
  </dl>
  <p>پس از ذخیره، تصاویر و تنوع‌ها را از پروندهٔ کالا اضافه کنید.</p>
</div>}] : [])]} /> : editing.kind === "category" ? (
                <CategoryEditFields
                  input={editing.input}
                  categories={state.categories ?? []}
                  category={state.categories?.find((row) => row.id === editing.id)}
                  isEditing={!!editing.id}
                  canPublish={can("category.publish", "management")}
                  suggestedSlug={slugify(editing.input.english_name)}
                  onChange={(patch) => setEditing({ ...editing, input: { ...editing.input, ...patch } })}
                  onOpenSales={editing.id ? () => setSalesCategory(editing.id) : undefined}
                />
              ) : <div className="compact-editor-grid">{generalFields}</div>)}
            </fieldset>
          </DialogContent>
          <DialogActions>
            {creatingProduct&&editorTab!=="general"&&<Button disabled={busy} onClick={()=>setEditorTab(productSteps[productSteps.indexOf(editorTab)-1])}>مرحلهٔ قبل</Button>}
            <Button disabled={busy} onClick={closeEditing}>
              انصراف
            </Button>
            <Button
              variant="contained"
              type="submit"
              disabled={
                busy ||
                !editing ||
                !can(
                  `catalog.${editing.kind}.${editing.id ? "update" : "create"}`,
                  "management",
                )
              }
            >
              {creatingProduct ? editorTab==="review" ? "ثبت پیش‌نویس کالا" : "مرحلهٔ بعد" : "ذخیره"}
            </Button>
          </DialogActions>
        </form>
      </Dialog>
      {salesCategory && (
        <CategorySalesDialog
          id={salesCategory}
          close={() => setSalesCategory(undefined)}
        />
      )}
    </>
  );
}

function CatalogWorkspaceNav({ view = "products" }: { view?: string }) {
  const { can } = useWorkspace();
  return <nav className="work-sibling-nav" aria-label="بخش‌های کاتالوگ">
    <Link to="/products" aria-current={view === "products" ? "page" : undefined}>کالاها</Link>
    {can("catalog.category.read", "management") && <Link to="/products?view=taxonomy" aria-current={view === "taxonomy" ? "page" : undefined}>دسته و برند</Link>}
    {can("attribute.groups.set", "management") && <Link to="/products?view=attributes" aria-current={view === "attributes" ? "page" : undefined}>ویژگی و گارانتی</Link>}
    <Link to="/products?view=review" aria-current={view === "review" ? "page" : undefined}>درخواست‌های فروشندگان</Link>
  </nav>;
}

function CatalogStructure({ view }: { view: "taxonomy" | "attributes" }) {
  const { can } = useWorkspace();
  const taxonomy = can("catalog.category.read", "management");
  const attributes = can("attribute.groups.set", "management");
  return <>
    <PageHeader title="دسته، برند، ویژگی و گارانتی" description="بخش مربوط را انتخاب کنید و اطلاعات هر مورد را در فهرست خودش تغییر دهید." areaNavigation={false}
      action={<Button component={Link} to="/products" variant="outlined">بازگشت به کالاها</Button>}/>
    <WorkQueue title="مدیریت ساختار کاتالوگ" navigation={<>
      <CatalogWorkspaceNav view={view}/>
      <div className="dashboard-queue-heading"><h2>مدیریت ساختار کاتالوگ</h2></div>
    </>} empty={!taxonomy && !attributes ? "این بخش در محدودهٔ دسترسی شما نیست." : undefined}>
      {taxonomy && <WorkQueueRow icon={<CategoryOutlined/>} title="دسته‌بندی" description="درخت، اولویت، خصوصیات، فروش و سئو"
        action={<Button component={Link} to="/categories" size="small" variant="outlined">مدیریت دسته‌ها</Button>}/>}
      {(taxonomy || attributes) && <WorkQueueRow icon={<SellOutlined/>} title="برند و ویژگی" description="اسلاگ، لوگو و گروه مقدارها"
        action={<div className="work-row-actions">
          {taxonomy && <Button component={Link} to="/brands" size="small" variant="outlined">مدیریت برندها</Button>}
          {attributes && <Button component={Link} to="/attributes" size="small" variant="outlined">مدیریت ویژگی‌ها</Button>}
        </div>}/>}
      {attributes && <WorkQueueRow icon={<FactCheckOutlined/>} title="گارانتی نمایشی" description="یک عنوان نمایشی برای چند گارانتی واقعی"
        action={<Button component={Link} to="/warranties" size="small" variant="outlined">ویرایش نگاشت</Button>}/>}
    </WorkQueue>
  </>;
}
