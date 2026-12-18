import { WorkMenu } from "../../shared/workspace-layout";
import { CreateButton } from "../../shared/create-button";
import { CancellationPolicyDialog, categoryCancellation } from "./cancellation-policy";
import { FilterPanel } from "../../shared/filter-panel";
import { OptionSelect } from "../../shared/option-select";
import { useMemo, useState } from "react";
import { Alert, Button, TextField } from "@mui/material";
import { useWorkspace } from "../../shared/workspace";
import { ActionDialog, DataTable, Status } from "../../shared/components";
import type { Category } from "../../shared/types";
import { CategoryTree, categoryPath } from "./category-tree";
import { CategoryBindingsDialog } from "./shared-attributes";
import {
  CatalogIcon,
  CatalogIconDialog,
  type IconTarget,
} from "./catalog-icon";
import { CategorySalesDialog } from "../commerce/sales-methods-page";

const norm = (s: string) =>
  s.trim().replace(/ي/g, "ی").replace(/ك/g, "ک").toLocaleLowerCase();
export function CategoryCatalogGrid({
  onEdit,
}: {
  onEdit: (category?: Category) => void;
}) {
  const { state, can, busy, execute } = useWorkspace();
  const [policy,setPolicy]=useState<Category>();
  const [name, setName] = useState(""),
    [english, setEnglish] = useState(""),
    [published, setPublished] = useState("all"),
    [archived, setArchived] = useState("active"),
    [attribute, setAttribute] = useState("all"),
    [parent, setParent] = useState(""),
    [branch, setBranch] = useState("direct");
  const [bindings, setBindings] = useState<Category>(),
    [icon, setIcon] = useState<IconTarget>(),
    [sales, setSales] = useState<string>(),
    [archive, setArchive] = useState<Category>();
  const [archiveKey, setArchiveKey] = useState(crypto.randomUUID());
  const applyFilter = () => setApplied({ name, english, published, archived, attribute, parent, branch });
  const categories = state.categories ?? [];
  const [applied, setApplied] = useState({
    name: "",
    english: "",
    published: "all",
    archived: "active",
    attribute: "all",
    parent: "",
    branch: "direct",
  });
  const rows = useMemo(
    () =>
      categories.filter((c) => {
        if (
          !norm(c.name).includes(norm(applied.name)) ||
          !norm(c.english_name ?? "").includes(norm(applied.english))
        )
          return false;
        if (
          applied.published !== "all" &&
          c.published !== (applied.published === "yes")
        )
          return false;
        if (
          applied.archived !== "all" &&
          c.archived !== (applied.archived === "applied.archived")
        )
          return false;
        if (
          (applied.attribute === "bound" && !c.bindings?.length) ||
          (applied.attribute === "none" && !!c.bindings?.length) ||
          (applied.attribute === "axis" && !c.bindings?.some((b) => b.axis))
        )
          return false;
        if (applied.branch === "root") return !c.parent_id;
        if (!applied.parent) return true;
        if (applied.branch === "direct") return c.parent_id === applied.parent;
        let current: Category | undefined = c;
        const seen = new Set<string>();
        while (current && !seen.has(current.id)) {
          if (current.id === applied.parent) return true;
          seen.add(current.id);
          current = categories.find((x) => x.id === current?.parent_id);
        }
        return false;
      }),
    [
      categories,
      applied.name,
      applied.english,
      applied.published,
      applied.archived,
      applied.attribute,
      applied.parent,
      applied.branch,
    ],
  );
  const chips = (
    label: string,
    value: string,
    change: (v: string) => void,
    options: string[][],
  ) => (
    <div className="catalog-filter-choice" role="group" aria-label={label}>
      <div>
        <OptionSelect
          label={label}
          multiple={false}
          options={options.map(([key, text]) => ({
            id: String(key),
            name: String("" + text + ""),
            selected: key === value,
            disabled: false,
            onSelect: () => change(key),
          }))}
        />
      </div>
    </div>
  );
  const renderName = (c: Category) => (
    <div className="catalog-name">
      <CatalogIcon
        kind="category"
        name={c.name}
        iconId={c.icon_id}
      />
      <div>
        <b>{c.name}</b>
        <small>{[c.parent_id && categoryPath(categories, c.parent_id), c.english_name, c.display_priority != null && "اولویت " + c.display_priority.toLocaleString("fa-IR")].filter(Boolean).join(" · ") || "دستهٔ اصلی"}</small>
      </div>
    </div>
  );

  const renderActions = (category: Category) => (
    <div className="work-row-actions">
      <Button size="small" variant="outlined" disabled={busy || category.archived || !can("catalog.category.update", "management")}
        onClick={() => onEdit(category)}>ویرایش</Button>
      <WorkMenu label={"سایر عملیات " + category.name} items={[
        { label: "تنظیم خصوصیات", run: () => setBindings(category) },
        { label: "آیکن", disabled: busy || category.archived || !can("category.icon.set", "management"), run: () => setIcon({ ...category, kind: "category" }) },
        { label: "مارکاپ روش فروش", run: () => setSales(category.id) },
        ...(can("catalog.cancellation.set", "management") ? [{ label: "سیاست انصراف", run: () => setPolicy(category) }] : []),
        { label: "بایگانی", disabled: busy || category.archived || !can("category.archive", "management"), run: () => {
          setArchiveKey(crypto.randomUUID());
          setArchive(category);
        } },
      ]}/>
    </div>
  );
  return (
    <>
      <section
        className="grid-page-panel category-catalog-grid"
        aria-label="فهرست دسته‌بندی‌ها"
      >
        <DataTable
          mobileRow={(row) => (
            <>
              {renderName(row)}
              <div className="mobile-row-statuses"><span>{row.published ? "منتشرشده" : "پیش‌نویس"} · {row.archived ? "بایگانی‌شده" : "غیربایگانی"}</span></div>
              {renderActions(row)}
            </>
          )}
          actions={
            <CreateButton
              variant="contained"
              disabled={busy || !can("catalog.category.create", "management")}
              onClick={() => onEdit()}
            >
              دسته جدید
            </CreateButton>
          }
          refresh={true}

          filters={<>
            <form className="work-filter-bar" onSubmit={event => {event.preventDefault();applyFilter();}}>
              <TextField size="small" placeholder="نام دسته‌بندی" inputProps={{"aria-label":"جست‌وجوی دسته‌بندی"}} value={name} onChange={event => setName(event.target.value)}/>
              <Button size="small" type="submit" variant="outlined">جست‌وجو</Button>
            </form>
            <FilterPanel title="فیلترهای بیشتر" onSearch={applyFilter}>
              <section
                className="panel catalog-filters"
                aria-label="فیلترهای دسته‌بندی"
              >
                <h2 className="filter-panel-title">فیلترهای دسته‌بندی</h2>
                <div className="catalog-filter-text">
                  <TextField
                    size="small"
                    label="فیلتر نام انگلیسی"
                    value={english}
                    onChange={(e) => setEnglish(e.target.value)}
                  />
                </div>
                {chips("انتشار", published, setPublished, [
                  ["all", "همه انتشارها"],
                  ["yes", "منتشرشده"],
                  ["no", "پیش‌نویس"],
                ])}
                {chips("بایگانی", archived, setArchived, [
                  ["active", "غیربایگانی"],
                  ["archived", "بایگانی‌شده"],
                  ["all", "همه وضعیت‌ها"],
                ])}
                {chips("خصوصیت", attribute, setAttribute, [
                  ["all", "همه دسته‌ها"],
                  ["bound", "دارای خصوصیت"],
                  ["none", "بدون خصوصیت"],
                  ["axis", "دارای محور تنوع"],
                ])}
                <details className="catalog-branch-filter">
                  <summary>
                    والد و شاخه:{" "}
                    {branch === "root"
                      ? "دسته‌های اصلی"
                      : parent
                        ? categoryPath(categories, parent)
                        : "همه دسته‌ها"}
                  </summary>
                  {chips("محدوده شاخه", branch, setBranch, [
                    ["direct", "فرزندان مستقیم"],
                    ["branch", "والد و همه زیرشاخه‌ها"],
                    ["root", "فقط دسته‌های اصلی"],
                  ])}
                  {branch !== "root" && (
                    <CategoryTree
                      categories={categories}
                      value={parent}
                      includeArchived
                      allowRoot={false}
                      onChange={setParent}
                    />
                  )}
                  <Button
                    onClick={() => {
                      setParent("");
                      setBranch("direct");
                    }}
                  >
                    حذف فیلتر شاخه
                  </Button>
                </details>
                <div className="toolbar">
                  <span aria-live="polite">
                    {rows.length.toLocaleString("fa-IR")} دسته از{" "}
                    {categories.length.toLocaleString("fa-IR")}
                  </span>
                  <Button
                    onClick={() => {
                      setApplied({
                        name: "",
                        english: "",
                        published: "all",
                        archived: "active",
                        attribute: "all",
                        parent: "",
                        branch: "direct",
                      });
                      setName("");
                      setEnglish("");
                      setPublished("all");
                      setArchived("active");
                      setAttribute("all");
                      setParent("");
                      setBranch("direct");
                    }}
                  >
                    پاک‌کردن فیلترهای دسته
                  </Button>
                </div>
              </section>
            </FilterPanel>
          </>}
          searchable={false}
          filterKey={JSON.stringify(applied)}
          rows={rows}
          columns={[
            {
              title: "دسته",
              render: renderName,
            },
            {
              title: "انتشار و بایگانی",
              render: (c) => (
                <>
                  <Status value={c.archived ? "archived" : c.published ? "published" : "draft"} text={c.archived ? "بایگانی‌شده" : c.published ? "منتشرشده" : "پیش‌نویس"}/>
                </>
              ),
            },
            {
              title: "عملیات",
              render: renderActions,
            },
          ]}
        />
      </section>
      {bindings && (
        <CategoryBindingsDialog
          category={bindings}
          close={() => setBindings(undefined)}
        />
      )}
      {icon && (
        <CatalogIconDialog target={icon} close={() => setIcon(undefined)} />
      )}
      {policy&&<CancellationPolicyDialog target={{...policy,level:"category",effective:categoryCancellation(categories,policy.id)}} close={()=>setPolicy(undefined)}/>}
      {sales && (
        <CategorySalesDialog id={sales} close={() => setSales(undefined)} />
      )}
      {archive && (
        <ActionDialog
          title="بایگانی دسته"
          fields={[{ name: "reason", label: "دلیل بایگانی" }]}
          open
          onClose={() => setArchive(undefined)}
          onSubmit={async (values) => {
            await execute({
              action: "category.archive",
              target: archive.id,
              version: archive.version,
              reason: values.reason,
              idempotency_key: archiveKey,
            });
            setArchive(undefined);
          }}
        />
      )}
      {categories.length === 0 && (
        <Alert severity="info">
          دسته‌ای ثبت نشده است؛ از «دسته جدید» شروع کنید.
        </Alert>
      )}
    </>
  );
}
