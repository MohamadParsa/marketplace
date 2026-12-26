import { useState } from "react";
import { EditorTabs } from "../../shared/editor-tabs";
import { Button, Checkbox, FormControlLabel, Stack } from "@mui/material";
import type { CatalogInput, Category, CategorySEO } from "../../shared/types";
import { CategoryTree, categoryPath } from "./category-tree";
import { CategoryProductSEO } from "./category-product-seo";

type CategoryEditFieldsProps = {
  input: CatalogInput;
  categories: Category[];
  category?: Category;
  isEditing: boolean;
  canPublish: boolean;
  suggestedSlug: string;
  onChange: (patch: Partial<CatalogInput>) => void;
  onOpenSales?: () => void;
};

export function CategoryEditFields({
  input,
  categories,
  category,
  isEditing,
  canPublish,
  suggestedSlug,
  onChange,
  onOpenSales,
}: CategoryEditFieldsProps) {
  const [tab,setTab] = useState("identity");
  const slug = input.slug ?? suggestedSlug;
  const parentName = input.parent_id
    ? categoryPath(categories, input.parent_id) || "والد در فهرست کنونی در دسترس نیست"
    : "دسته اصلی (بدون والد)";

  function changeSEO(key: keyof CategorySEO, value: string) {
    onChange({
      seo: {
        meta_title: "",
        meta_keywords: "",
        meta_description: "",
        ...input.seo,
        [key]: value,
      },
    });
  }

  return (
    <EditorTabs contained label="بخش‌های دسته‌بندی" value={tab} onChange={setTab} panels={[
      {id:"identity",label:"اطلاعات پایه",content:
      <section className="category-editor-section" aria-labelledby="category-info">
        <h3 id="category-info">اطلاعات دسته</h3>
        <div className="category-editor-grid">
          <label>
            نام فارسی *
            <input required maxLength={160} value={input.name}
              onChange={(event) => onChange({ name: event.target.value })} />
          </label>
          <label>
            نام انگلیسی *
            <input required dir="ltr" maxLength={160} value={input.english_name}
              onChange={(event) => onChange({ english_name: event.target.value })} />
          </label>
          <label>
            آدرس انگلیسی دسته *
            <input required dir="ltr" maxLength={100} pattern="[a-z0-9]+(-[a-z0-9]+)*"
              value={slug} onChange={(event) => onChange({ slug: event.target.value })} />
            <small id="category-url-preview" dir="ltr">/category/{slug || "…"}</small>
            <small>بعد از تغییر آدرس، آدرس‌های قبلی همچنان معتبرند.</small>
          </label>
          <label>
            اولویت نمایش
            <input type="number" min={0} max={1000000} step={1} placeholder="بدون اولویت"
              value={input.display_priority ?? ""}
              onChange={(event) => {
                const value = event.target.value;
                onChange({
                  display_priority: value === "" ? undefined : Number(value),
                  clear_display_priority: value === "",
                });
              }} />
            <small>عدد کوچک‌تر در همین سطح زودتر نمایش داده می‌شود.</small>
          </label>
          <label className="category-editor-full">
            توضیحات
            <textarea maxLength={4000} rows={2} value={input.description}
              onChange={(event) => onChange({ description: event.target.value })} />
          </label>
        </div>
      </section>},
      {id:"structure",label:"ساختار و انتشار",content:<section className="category-editor-section" aria-labelledby="category-structure">
        <h3 id="category-structure">ساختار و انتشار</h3>
        <div className="category-editor-grid category-editor-structure">
          {isEditing ? (
            <div className="category-editor-parent">
              <small>دسته والد</small>
              <span>{parentName}</span>
            </div>
          ) : (
            <CategoryTree categories={categories} value={input.parent_id}
              onChange={(parent_id) => onChange({ parent_id })} />
          )}
          <FormControlLabel className="category-editor-publication"
            label="منتشر شود"
            control={<Checkbox size="small" disabled={!canPublish} checked={input.published}
              onChange={(event) => onChange({ published: event.target.checked })} />} />
        </div>
      </section>},

      ...(isEditing ? [{id:"properties",label:"خصوصیات",content:
        <section className="category-editor-section">
          <h3>خصوصیات و محورهای تنوع</h3>
          <p>خصوصیت مرتبط را به مشخصات کالا، فیلتر، کارت محصول یا محور تنوع وصل کنید.</p>
          <p>برای تغییر انتساب، در فهرست دسته‌ها منوی سه‌نقطهٔ همین دسته و «تنظیم خصوصیات» را باز کنید.</p>
        </section>
      }] : []),
      ...(onOpenSales ? [{id:"sales",label:"فروش و مارکاپ",content:
        <div className="category-editor-section category-editor-sales">
          <h3>روش‌های فروش و مارکاپ دسته</h3>
          <Button type="button" size="small" variant="outlined" onClick={onOpenSales}>
            تنظیم روش‌های فروش
          </Button>
        </div>
      }] : []),
      {id:"seo",label:"سئو",content:<Stack spacing={1.5}>
      <section className="category-editor-section">
        <h3>سئوی فهرست این دسته</h3>
        <div className="category-editor-grid editor-section-body">
          <label>
            عنوان متا
            <input maxLength={160} value={input.seo?.meta_title ?? ""}
              onChange={(event) => changeSEO("meta_title", event.target.value)} />
          </label>
          <label>
            کلمات کلیدی متا
            <input maxLength={500} value={input.seo?.meta_keywords ?? ""}
              onChange={(event) => changeSEO("meta_keywords", event.target.value)} />
          </label>
          <label className="category-editor-full">
            توضیحات متا
            <textarea rows={2} maxLength={400} value={input.seo?.meta_description ?? ""}
              onChange={(event) => changeSEO("meta_description", event.target.value)} />
          </label>
        </div>
      </section>
      <CategoryProductSEO
        category={category}
        template={input.product_seo_template}
        onChange={(product_seo_template) => onChange({ product_seo_template })}
      />
      </Stack>},
    ]}/>
  );
}
