import { catalogID, catalogReference, productLink } from "../../shared/catalog-links";
import { Inventory2Outlined, PercentOutlined, PriceChangeOutlined, SellOutlined } from "@mui/icons-material";
import { WorkQueue, WorkQueueRow, WorkTopics } from "../../shared/workspace-layout";
import { CreateButton } from "../../shared/create-button";
import { TextField } from "@mui/material";
import { WorkMenu } from "../../shared/workspace-layout";
import { FilterPanel } from "../../shared/filter-panel";
import {
  ProductCatalogFilters,
  filterProductRows,
  emptyProductFilters,
} from "./product-catalog-filters";
import { WalletCreditDialog } from "./wallet-credit-dialog";
import type { User } from "../../shared/types";
import type { WalletCreditResult } from "../../../../../packages/commerce-client/types";
import { CategorySalesDialog } from "../commerce/sales-methods-page";
import { useEffect, useState } from "react";
import { Alert, Button, Switch } from "@mui/material";
import { Add, CategoryOutlined, RateReviewOutlined } from "@mui/icons-material";

import { useWorkspace, can } from "../../shared/workspace";
import {
  ActionDialog,
  DataTable,
  PageHeader,
  Status,
  type Field,
} from "../../shared/components";
import { labels, money, number, recordNumber } from "../../shared/format";
import type { Command, Category, Product } from "../../shared/types";
import { CategoryBindingsDialog } from "./shared-attributes";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { categoryPath } from "./category-tree";
import { ProductThumbnail } from "./product-thumbnail";
import {
  CatalogIcon,
  CatalogIconDialog,
  type IconTarget,
} from "./catalog-icon";
const roleOptions = [
  "super-admin",
  "operations",
  "support",
  "finance",
  "viewer",
].map((value) => ({ value, label: value }));
export function ManagementPage({
  section,
  onCatalogEdit,
  navigation,
}: {
  navigation?: import("react").ReactNode;
  onCatalogEdit?: (row?: Product) => void;
  section:
    | "users"
    | "stores"
    | "categories"
    | "brands"
    | "products"
    | "pricing"
    | "shipping";
}) {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const { state, role, execute, busy, surface, can: allowed } = useWorkspace();
  const [creditTarget, setCreditTarget] = useState<User>();
  const [walletUpdates, setWalletUpdates] = useState<
    Record<string, WalletCreditResult>
  >({});
  const categoryParam = catalogID("c", params.get("category") ?? "");
  const productQuery = params.get("q") ?? "";
  useEffect(
    () =>
      setProductFilters((previous) => ({
        ...previous,
        category: categoryParam, query: productQuery,
      })),
    [categoryParam,productQuery],
  );
  const [policyError, setError] = useState("");
  const [salesCategory, setSalesCategory] = useState<string>();
  const [search, setSearch] = useState("");
  const [productFilters, setProductFilters] = useState({
    ...emptyProductFilters,
    category: categoryParam, query: productQuery,
  });
  const [iconTarget, setIconTarget] = useState<IconTarget>();
  const [bindingTarget, setBindingTarget] = useState<Category>();
  const [dialog, setDialog] = useState<{
    title: string;
    fields: Field[];
    command: Command;
  } | null>(null);
  const editable = can(role, "management");
  const open = (title: string, command: Command, fields: Field[] = []) =>
    setDialog({ title, fields, command });
  const titles = {
    users: "کاربران و نقش‌ها",
    stores: "فروشگاه‌ها",
    categories: "دسته‌ها و خصوصیات",
    brands: "برندها",
    products: "کاتالوگ کالا",
    pricing: "تخفیف و قیمت‌گذاری",
    shipping: "ارسال و تقویم کاری",
  };
  const create = () =>
    section === "categories"
      ? navigate("/categories?create=category")
      : section === "users"
        ? open("کاربر جدید", { action: "user.create" }, [
            { name: "name", label: "نام کاربر" },
            { name: "phone", label: "شماره موبایل (۱۱ رقم)" },
            { name: "value", label: "نقش", options: roleOptions },
          ])
        : section === "stores"
          ? open("فروشگاه جدید", { action: "store.create" }, [
              { name: "name", label: "نام فروشگاه" },
              { name: "value", label: "شهر" },
            ])
          : open("دسته جدید", { action: "category.create" }, [
              { name: "name", label: "عنوان دسته" },
            ]);
  const filtered = <T,>(rows: T[]) =>
    rows.filter((row) =>
      JSON.stringify(row)
        .toLocaleLowerCase()
        .includes(search.toLocaleLowerCase()),
    );
  const [searchDraft, setSearchDraft] = useState(search);
  const creationAction = ["users", "stores", "categories", "products"].includes(section) &&
          (section === "products"
            ? surface === "backoffice" &&
              allowed("catalog.product.create", "management")
            : role === "super-admin" || (section !== "users" && editable)) ? (
            <CreateButton
              variant="contained"
              startIcon={<Add />}
              onClick={() =>
                section === "products" ? onCatalogEdit?.() : create()
              }
            >
              افزودن{" "}
              {section === "users"
                ? "کاربر"
                : section === "stores"
                  ? "فروشگاه"
                  : section === "products"
                    ? "محصول"
                    : "دسته"}
            </CreateButton>
          ) : undefined;
  const categoryNames = new Map(state.categories?.map(category=>[category.id,category.name]));
  const brandNames = new Map(state.brands?.map(brand=>[brand.id,brand.name]));
  const variantCounts = new Map<string,number>();
  for(const variant of state.variants ?? []) variantCounts.set(variant.product_id,(variantCounts.get(variant.product_id) ?? 0)+1);
  return (
    <>
      <PageHeader
        title={titles[section]}
        action={section !== "products" ? creationAction : undefined}
        areaNavigation={section !== "products"}
        description={section === "products" ? "کالاهای مشترک، ساختار دسته‌ها و موارد در انتظار تأیید" : section === "pricing" ? "مسیر تنظیم قیمت فروش، مارکاپ و وضعیت تعریف قواعد کمیسیون" : "مشاهده، بررسی و مدیریت اطلاعات با ثبت تاریخچه تغییرات"}
      />
      {policyError && <Alert severity="error">{policyError}</Alert>}
      <section className="panel">
        {section !== "products" && section !== "pricing" && (
          <FilterPanel onSearch={() => setSearch(searchDraft)}>
            <TextField
              label="جست‌وجو"

              placeholder="جست‌وجو در این بخش…"
              value={searchDraft}
              onChange={(e) => setSearchDraft(e.target.value)}
            />
          </FilterPanel>
        )}
        {section === "users" && (
          <DataTable
            searchable={false}
            rows={filtered(state.users ?? [])}
            columns={[
              {
                title: "نام و شناسه",
                render: (u) => (
                  <>
                    <b>{u.name}</b>
                    <small>{recordNumber(state, "user", u.id)}</small>
                  </>
                ),
              },
              {
                title: "نقش",
                render: (u) => <span className="code">{u.role}</span>,
              },
              {
                title: "وضعیت",
                render: (u) => (u.active ? "فعال" : "غیرفعال"),
              },
              {
                title: "عملیات",
                render: (u) => (
                  <>
                    <Button
                      disabled={
                        !u.active ||
                        !allowed("commerce.wallet.credit", "finance")
                      }
                      onClick={() => setCreditTarget(u)}
                    >
                      شارژ کیف پول
                    </Button>
                    {walletUpdates[u.id] && (
                      <small>
                        موجودی پس از شارژ: {walletUpdates[u.id].balance_toman}{" "}
                        تومان
                      </small>
                    )}
                    <Button
                      disabled={role !== "super-admin"}
                      onClick={() =>
                        open(
                          "تغییر نقش",
                          { action: "user.role", target: u.id },
                          [
                            {
                              name: "value",
                              label: "نقش جدید",
                              options: roleOptions,
                              default: u.role,
                            },
                          ],
                        )
                      }
                    >
                      تغییر نقش
                    </Button>
                    <Button
                      color="warning"
                      disabled={role !== "super-admin"}
                      onClick={() =>
                        open(
                          "تغییر وضعیت کاربر",
                          { action: "user.toggle", target: u.id },
                          [{ name: "reason", label: "دلیل تغییر" }],
                        )
                      }
                    >
                      {u.active ? "غیرفعال‌سازی" : "فعال‌سازی"}
                    </Button>
                  </>
                ),
              },
            ]}
          />
        )}
        {section === "stores" && (
          <DataTable
            searchable={false}
            rows={filtered(state.stores ?? [])}
            columns={[
              {
                title: "فروشگاه",
                render: (s) => (
                  <>
                    <b>{s.name}</b>
                    <small>{recordNumber(state, "store", s.id)}</small>
                  </>
                ),
              },
              { title: "مالک", render: (s) => s.owner },
              { title: "شهر", render: (s) => s.city },
              { title: "مدل کاتالوگ", render: (s) => labels[s.model] },
              {
                title: "بررسی محتوای فروشنده",
                render: (s) => (
                  <select
                    className="content-policy-select"
                    aria-label={"سیاست محتوا " + s.name}
                    disabled={
                      busy || !allowed("store.content-policy.set", "management")
                    }
                    value={s.content_policy || "review"}
                    onChange={(e) => {
                      setError("");
                      void execute({
                        action: "store.content-policy.set",
                        target: s.id,
                        version: s.content_policy_version ?? 0,
                        value: e.target.value,
                        idempotency_key: crypto.randomUUID(),
                      }).catch((e) => setError(e.message));
                    }}
                  >
                    <option value="review">نیازمند تأیید</option>
                    <option value="direct">انتشار مستقیم</option>
                  </select>
                ),
              },
              {
                title: "وضعیت",
                render: (s) => (
                  <span className={s.active ? "active-dot" : "muted"}>
                    {s.active ? "فعال" : "غیرفعال"}
                  </span>
                ),
              },
              {
                title: "عملیات",
                render: (s) => (
                  <Button
                    disabled={!editable}
                    onClick={() =>
                      open(
                        "تغییر وضعیت فروشگاه",
                        { action: "store.toggle", target: s.id },
                        [{ name: "reason", label: "دلیل تغییر" }],
                      )
                    }
                  >
                    {s.active ? "توقف فعالیت" : "فعال‌سازی"}
                  </Button>
                ),
              },
            ]}
          />
        )}
        {section === "categories" && (
          <DataTable
            searchable={false}
            rows={filtered(state.categories ?? [])}
            columns={[
              {
                title: "دسته",
                render: (c) => (
                  <div className="catalog-name">
                    <CatalogIcon
                      kind="category"
                      name={c.name}
                      iconId={c.icon_id}
                    />
                    <div>
                      <b>{c.name}</b>
                      <small>
                        {categoryPath(state.categories ?? [], c.id)}
                      </small>
                      <small>
                        {c.display_priority == null
                          ? "بدون اولویت"
                          : `اولویت نمایش: ${c.display_priority.toLocaleString("fa-IR")}`}
                      </small>
                    </div>
                  </div>
                ),
              },
              {
                title: "خصوصیات",
                render: (c) =>
                  (c.bindings ?? [])
                    .map(
                      (b) =>
                        state.attributes?.find((a) => a.id === b.attribute_id)
                          ?.name,
                    )
                    .filter(Boolean)
                    .join("، ") || "بدون انتساب صریح",
              },
              {
                title: "وضعیت",
                render: (c) => (c.archived ? "آرشیوشده" : "فعال"),
              },
              {
                title: "عملیات",
                render: (c) => (
                  <>
                    <Button
                      component={Link}
                      to={`/categories?category=${encodeURIComponent(catalogReference("c", c.id))}`}
                      disabled={c.archived || !editable}
                    >
                      ویرایش
                    </Button>
                    <Button
                      disabled={c.archived}
                      onClick={() => setBindingTarget(c)}
                    >
                      تنظیم خصوصیات
                    </Button>
                    <Button onClick={() => setSalesCategory(c.id)}>
                      مارکاپ روش فروش
                    </Button>
                    <Button
                      disabled={!editable || c.archived}
                      onClick={() => setIconTarget({ ...c, kind: "category" })}
                    >
                      آیکن
                    </Button>
                    <Button
                      disabled={!editable || c.archived}
                      onClick={() =>
                        open(
                          "آرشیو دسته",
                          { action: "category.archive", target: c.id },
                          [{ name: "reason", label: "دلیل آرشیو" }],
                        )
                      }
                    >
                      آرشیو
                    </Button>
                  </>
                ),
              },
            ]}
          />
        )}
        {section === "brands" && (
          <DataTable
            searchable={false}
            rows={filtered(state.brands ?? [])}
            columns={[
              {
                title: "برند",
                render: (b) => (
                  <div className="catalog-name">
                    <CatalogIcon
                      kind="brand"
                      name={b.name}
                      iconId={b.icon_id}
                    />
                    <b>{b.name}</b>
                  </div>
                ),
              },
              {
                title: "وضعیت",
                render: (b) => (b.active ? "فعال" : "غیرفعال"),
              },
              {
                title: "عملیات",
                render: (b) => (
                  <Button
                    disabled={!editable || !b.active}
                    onClick={() => setIconTarget({ ...b, kind: "brand" })}
                  >
                    آیکن
                  </Button>
                ),
              },
            ]}
          />
        )}
        {section === "products" && <>
          <DataTable intro={navigation} actions={creationAction} refresh={true}
            filters={<ProductCatalogFilters state={state} value={productFilters} onChange={setProductFilters}/>}
            searchable={false} filterKey={JSON.stringify(productFilters)} rows={filtered(filterProductRows(state,productFilters))}
            empty="کالایی با این فیلترها پیدا نشد."
            mobileRow={product => <>
              <div className="work-product-title"><ProductThumbnail imageID={product.image_id || product.gallery_ids?.[0]} name={product.name}/>
                <span><b>{product.name}</b><small>{product.public_code}</small></span></div>
              <div className="mobile-row-statuses"><Status value={product.status}/>{product.active===false && <Status value="inactive" text="غیرفعال"/>}</div>
              <Button component={Link} to={productLink(product)} variant="outlined">پروندهٔ کالا</Button>
            </>}
            columns={[
              {title:"کالا",render:product => <div className="work-product-title">
                <ProductThumbnail imageID={product.image_id || product.gallery_ids?.[0]} name={product.name}/>
                <span><Link to={productLink(product)}><b>{product.name}</b></Link>
                  <small dir="auto">{product.public_code || "کد در حال تخصیص"}</small></span></div>},
              {title:"دسته / برند",render:product => <>{categoryNames.get(product.category_id) ?? "—"}
                <small>{brandNames.get(product.brand_id ?? "") ?? "بدون برند"}</small></>},
              {title:"تنوع",render:product => <>{number(variantCounts.get(product.id) ?? 0)} تنوع</>},
              {title:"وضعیت",render:product => <><Status value={product.status}/>
                {product.active===false && <small>فروش غیرفعال</small>}
                {product.content_revision?.state==="pending" && <small>ویرایش در انتظار بررسی</small>}</>},
              {title:"عملیات",render:product => {
                const destination = productLink(product);
                const review = product.content_revision?.state==="pending";
                const needsReview = review || product.status === "pending";
                return <>
                  <Button component={Link} to={destination + (needsReview ? "?tab=requests" : "")} size="small" variant="outlined">{needsReview ? "بررسی درخواست" : "پروندهٔ کالا"}</Button>
                  <WorkMenu items={[
                    {label:"ویرایش اطلاعات",disabled:!allowed("catalog.product.update","management"),run:()=>onCatalogEdit?.(product)},
                    {label:"تنوع‌ها",to:destination+"?tab=variants"},
                    {label:"عرضه، قیمت و موجودی",to:destination+"?tab=offers"},
                    {label:"انتشار",disabled:!allowed("product.publish","management") || ["published", "withdrawn"].includes(product.status) || review,run:()=>open(
                      "تأیید و انتشار محتوا",{action:"product.publish",target:product.id,version:product.version},[{name:"reason",label:"یادداشت بررسی"}])},
                    {label:"رد محتوا",disabled:!allowed("product.reject","management") || ["rejected", "withdrawn"].includes(product.status) || review,run:()=>open(
                      "رد محتوای محصول",{action:"product.reject",target:product.id,version:product.version},[{name:"reason",label:"دلیل رد"}])},
                  ]}/>
                </>;
              }},
              {title:"نام انگلیسی",exportOnly:true,render:product => product.english_name || "—"},
              {title:"نوع محصول",exportOnly:true,render:product => labels[product.model]},
              {title:"فعال‌بودن",exportOnly:true,render:product => product.active===false?"غیرفعال":"فعال"},
            ]}
          />
          <div className="dashboard-work-queues work-follow-up">
            <WorkQueue title="کارهای کاتالوگ" navigation={<div className="dashboard-queue-heading"><h2>کارهای کاتالوگ</h2></div>}>
              <WorkQueueRow icon={<RateReviewOutlined/>} title="بررسی درخواست‌های فروشندگان" description="قیمت و تخفیف پیشنهادی فروشندگان"
                action={<Button component={Link} to="/products?view=review" size="small" variant="outlined">صف بررسی عرضه‌ها</Button>}/>
              <WorkQueueRow icon={<CategoryOutlined/>} title="ویرایش ساختار دسته‌بندی" description="اطلاعات پایه، خصوصیات، فروش و سئوی دسته"
                action={<Button component={Link} to="/products?view=taxonomy" size="small" variant="outlined">ساختار کاتالوگ</Button>}/>
            </WorkQueue>
            <WorkQueue title="قیمت و تعداد کالا" navigation={<div className="dashboard-queue-heading"><h2>قیمت و تعداد کالا</h2></div>}>
              <p className="work-content-body">پروندهٔ کالا را باز کنید و در «عرضهٔ فروشگاه‌ها»، قیمت و موجودی هر فروشنده را ببینید.</p>
            </WorkQueue>
          </div>
        </>}

        {section === "pricing" && <section className="work-stack" aria-label="کارهای قیمت‌گذاری">
          <WorkTopics label="مسیرهای قیمت‌گذاری" items={[
            { to:"/sales-methods", label:"روش‌های فروش", description:"ارتباط پرداخت با روش نقدی، اعتباری و اقساطی", icon:<PriceChangeOutlined/> },
            { to:"/gold-pricing", label:"قیمت‌گذاری طلا", description:"نرخ پایه، پروفایل و سیاست فروشگاه", icon:<SellOutlined/> },
            { to:"/coupons", label:"کد تخفیف", description:"نوع، اعتبار و دامنهٔ کاربرد کد", icon:<PercentOutlined/> },
          ]}/>
          <WorkQueue title="ابزار بررسی" navigation={<div className="dashboard-queue-heading"><h2>ابزار بررسی</h2></div>}>
            <WorkQueueRow icon={<Inventory2Outlined/>} title="قیمت و موجودی کالا" description="قیمت پایه و موجودی عرضهٔ هر فروشگاه"
              action={<Button component={Link} to="/products" size="small" variant="outlined">باز کردن کالاها</Button>}/>
            <WorkQueueRow icon={<PercentOutlined/>} title="مارکاپ دسته‌ها" description="درصد افزایش قیمت متناسب با دسته و روش فروش"
              action={<Button component={Link} to="/categories" size="small" variant="outlined">مدیریت دسته‌ها</Button>}/>
            <WorkQueueRow icon={<PriceChangeOutlined/>} title="وضعیت کمیسیون" description="مدیریت این قوانین به تکمیل قابلیت قرارداد و تسویه وابسته است."
              action={<Button component={Link} to="/finance" size="small" variant="outlined">مرکز عملیات مالی</Button>}/>
          </WorkQueue>
        </section>}
        {section === "shipping" && (
          <>
            <div className="calendar-note">
              <b>تقویم کاری: شنبه تا پنج‌شنبه</b>
              <span>
                منطقه زمانی تهران · شروع مهلت از روز کاری بعد · تعطیلات ثبت‌شده
                حذف می‌شوند
              </span>
            </div>
            <DataTable
              searchable={false}
              rows={filtered(state.shipping ?? [])}
              columns={[
                { title: "روش ارسال", render: (s) => <b>{s.method}</b> },
                { title: "شهر مقصد", render: (s) => s.city },
                { title: "تعرفه", render: (s) => money(s.tariff) },
                { title: "مدت", render: (s) => `${s.days} روز کاری` },
                {
                  title: "عملیات",
                  render: (s) => (
                    <Button
                      disabled={!editable}
                      onClick={() =>
                        open(
                          "ویرایش تعرفه",
                          { action: "shipping.update", target: s.id },
                          [
                            {
                              name: "amount",
                              label: "تعرفه (ریال)",
                              type: "number",
                              default: String(s.tariff),
                            },
                            { name: "reason", label: "دلیل تغییر" },
                          ],
                        )
                      }
                    >
                      ویرایش تعرفه
                    </Button>
                  ),
                },
              ]}
            />
          </>
        )}
      </section>

      {creditTarget && (
        <WalletCreditDialog
          key={creditTarget.id}
          user={creditTarget}
          close={() => setCreditTarget(undefined)}
          onCredited={(result) =>
            setWalletUpdates((old) => ({ ...old, [result.user_id]: result }))
          }
        />
      )}
      {iconTarget && (
        <CatalogIconDialog
          target={iconTarget}
          close={() => setIconTarget(undefined)}
        />
      )}
      {bindingTarget && (
        <CategoryBindingsDialog
          key={bindingTarget.id}
          category={bindingTarget}
          close={() => setBindingTarget(undefined)}
        />
      )}
      {salesCategory && (
        <CategorySalesDialog
          id={salesCategory}
          close={() => setSalesCategory(undefined)}
        />
      )}
      {dialog && (
        <ActionDialog
          key={dialog.command.action + dialog.command.target}
          title={dialog.title}
          open
          fields={dialog.fields}
          onClose={() => setDialog(null)}
          onSubmit={(values) =>
            execute({
              ...dialog.command,
              ...values,
              amount: values.amount ? Number(values.amount) : undefined,
            })
          }
        />
      )}
    </>
  );
}
