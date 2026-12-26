import { useState } from "react";
import { Alert, Button, Checkbox, FormControlLabel, Stack } from "@mui/material";
import { apiRequest } from "../../shared/api";
import type { Category, ProductSEOTemplate } from "../../shared/types";
import { useWorkspace } from "../../shared/workspace";

type Preview = {
  digest: string;
  matched: number;
  changed: number;
  pending: number;
  examples: { name: string; category: string; title: string; description: string }[];
};

const emptyTemplate: ProductSEOTemplate = { title: "", description: "", include_subcategories: false };
const count = new Intl.NumberFormat("fa-IR");

export function CategoryProductSEO({
  category,
  template = emptyTemplate,
  onChange,
}: {
  category?: Category;
  template?: ProductSEOTemplate;
  onChange: (template: ProductSEOTemplate) => void;
}) {
  const { authToken, execute, can, busy } = useWorkspace();
  const [overwrite, setOverwrite] = useState(false);
  const [preview, setPreview] = useState<Preview & { key: string }>();
  const [working, setWorking] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const saved = category?.product_seo_template ?? emptyTemplate;
  const dirty = saved.title !== template.title || saved.description !== template.description ||
    saved.include_subcategories !== template.include_subcategories;

  function change(patch: Partial<ProductSEOTemplate>) {
    setPreview(undefined);
    setNotice("");
    setError("");
    onChange({ ...template, ...patch });
  }

  async function loadPreview() {
    if (!category || dirty) return;
    setWorking(true);
    setPreview(undefined);
    setNotice("");
    setError("");
    try {
      const params = new URLSearchParams({
        category: category.id, version: String(category.version), overwrite: String(overwrite),
      });
      const result = await apiRequest<Preview>("/backoffice/catalog/product-seo/preview?" + params, authToken);
      setPreview({ ...result, key: crypto.randomUUID() });
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "پیش‌نمایش انجام نشد.");
    } finally {
      setWorking(false);
    }
  }

  async function apply() {
    if (!category || dirty || !preview?.changed || working || busy) return;
    setWorking(true);
    setError("");
    try {
      await execute({
        action: "catalog.category.product-seo.apply",
        target: category.id,
        version: category.version,
        idempotency_key: preview.key,
        product_seo: { overwrite, digest: preview.digest },
      });
      setNotice(`متادیتای ${count.format(preview.changed)} محصول به‌روز شد.`);
      setPreview(undefined);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "به‌روزرسانی انجام نشد.");
    } finally {
      setWorking(false);
    }
  }

  return (
    <section className="category-editor-section" aria-label="الگوی سئوی محصولات">
      <h3>الگوی سئوی محصولات</h3>
      <p>از <code dir="ltr">{"{product_name}"}</code> برای نام محصول، <code dir="ltr">{"{category_name}"}</code> برای دستهٔ اصلی و <code dir="ltr">{"{brand}"}</code> برای برند استفاده کنید.</p>
      <div className="category-editor-grid editor-section-body">
        <label className="category-editor-full">
          الگوی عنوان متای محصول
          <input value={template.title} maxLength={400} disabled={working} onChange={(e) => change({ title: e.target.value })} />
        </label>
        <label className="category-editor-full">
          الگوی توضیحات متای محصول
          <textarea value={template.description} maxLength={400} rows={3} disabled={working} onChange={(e) => change({ description: e.target.value })} />
        </label>
      </div>
      <FormControlLabel label="الگو شامل زیرشاخه‌های بدون الگوی اختصاصی هم بشود"
        control={<Checkbox size="small" checked={template.include_subcategories} disabled={working} onChange={(e) => change({ include_subcategories: e.target.checked })} />} />
      {can("catalog.product.update", "management") && (
        <Stack spacing={1}>
          {(!category || dirty) && <small>برای پیش‌نمایش و اعمال گروهی، دسته و الگو را ذخیره کنید و این تب را دوباره باز کنید.</small>}
          <FormControlLabel label="بازنویسی عنوان و توضیحات متای موجود"
            control={<Checkbox size="small" checked={overwrite} disabled={working} onChange={(e) => {
              setOverwrite(e.target.checked);
              setPreview(undefined);
              setNotice("");
              setError("");
            }} />} />
          {!overwrite && <small>در حالت پیش‌فرض فقط فیلدهای خالی پر می‌شوند.</small>}
          <Stack direction="row" gap={1} flexWrap="wrap">
            <Button type="button" variant="outlined" disabled={!category || dirty || working || busy} onClick={() => void loadPreview()}>پیش‌نمایش اعمال گروهی</Button>
            {preview && <Button type="button" variant="contained" disabled={!preview.changed || dirty || working || busy} onClick={() => void apply()}>
              اعمال روی {count.format(preview.changed)} محصول
            </Button>}
          </Stack>
          {working && <small role="status">در حال پردازش…</small>}
          {error && <Alert severity="error">{error}</Alert>}
          {notice && <Alert severity="success">{notice}</Alert>}
          {preview && (
            <div aria-live="polite">
              <p>{count.format(preview.matched)} محصول در دامنه · {count.format(preview.changed)} قابل به‌روزرسانی{preview.pending > 0 && ` · ${count.format(preview.pending)} در انتظار تأیید محتوا`}</p>
              {preview.examples.map((example, i) => <section key={i}>
                <h4>{example.name} · {example.category}</h4>
                {example.title && <p><strong>عنوان متا </strong>{example.title}</p>}
                {example.description && <p><strong>توضیحات متا </strong>{example.description}</p>}
              </section>)}
            </div>
          )}
        </Stack>
      )}
    </section>
  );
}
