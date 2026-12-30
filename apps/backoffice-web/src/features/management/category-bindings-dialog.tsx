import { GuidedFormTitle } from "../../shared/section-help";
import { useState } from "react";
import DragIndicatorRounded from "@mui/icons-material/DragIndicatorRounded";
import { previewSortRows, useSmoothSort } from "../../shared/smooth-sort";
import {
  Alert,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  TextField,
} from "@mui/material";
import { useWorkspace } from "../../shared/workspace";
import { PaginationControls, usePagedRows } from "../../shared/pagination";
import type { AttributeBinding, Category } from "../../shared/types";
import { AxisConversionDialog } from "./axis-conversion-dialog";

type Role = "axis" | "card" | "filter";
const roles: { id: Role; title: string; note: string }[] = [
  {
    id: "axis",
    title: "محور تنوع",
    note: "انتخاب مشتری و ترکیب‌های قابل خرید",
  },
  { id: "card", title: "نمایش کارت", note: "ویژگی‌های روی کارت محصول" },
  { id: "filter", title: "فیلتر PLP", note: "فیلترهای فهرست محصولات" },
];
const order = (b: AttributeBinding, role: Role) =>
  b[`${role}_position`] ?? b.position;
const sameAxes = (a: AttributeBinding[], b: AttributeBinding[]) =>
  JSON.stringify(
    a
      .filter((x) => x.axis)
      .map((x) => x.attribute_id)
      .sort(),
  ) ===
  JSON.stringify(
    b
      .filter((x) => x.axis)
      .map((x) => x.attribute_id)
      .sort(),
  );

export function CategoryBindingsDialog({
  category,
  close,
}: {
  category: Category;
  close: () => void;
}) {
  const { state, execute, can } = useWorkspace();
  const [original, setOriginal] = useState(category);
  const [bindings, setBindings] = useState(category.bindings ?? []);
  const [search, setSearch] = useState("");
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  const [conversion, setConversion] = useState(false);
  const [key, setKey] = useState(crypto.randomUUID());
  const editable =
    can("category.bindings.set", "management") && !original.archived;
  const attributes = state.attributes ?? [];
  const attributesByID = new Map(attributes.map(attribute => [attribute.id, attribute]));
  const latest = state.categories?.find((c) => c.id === original.id);
  const stale = !!latest && latest.version !== original.version;
  const products = (state.products ?? []).filter(
    (p) => p.category_id === original.id,
  );
  const available = usePagedRows(
    attributes.filter((a) =>
      (a.name + " " + a.code)
        .toLocaleLowerCase()
        .includes(search.trim().toLocaleLowerCase()),
    ),
  );
  const members = (role: Role) =>
    bindings
      .filter((b) => b[role])
      .sort(
        (a, b) =>
          order(a, role) - order(b, role) ||
          a.attribute_id.localeCompare(b.attribute_id),
      );
  function change(next: AttributeBinding[]) {
    setBindings(next);
    setKey(crypto.randomUUID());
    setError("");
  }
  function insert(id: string, role: Role, before?: string) {
    if (!editable || pending) return;
    const attribute = attributesByID.get(id);
    if (!attribute) return;
    if (role === "axis" && attribute.kind !== "enum") {
      setError("محور تنوع باید از نوع انتخابی باشد.");
      return;
    }
    if (
      !bindings.some((b) => b.attribute_id === id) &&
      bindings.length >= 100
    ) {
      setError("حداکثر ۱۰۰ خصوصیت به هر دسته متصل می‌شود.");
      return;
    }
    const ids = members(role)
      .map((b) => b.attribute_id)
      .filter((value) => value !== id);
    const at = before ? ids.indexOf(before) : -1;
    ids.splice(at < 0 ? ids.length : at, 0, id);
    const next = bindings.some((b) => b.attribute_id === id)
      ? bindings
      : [
          ...bindings,
          {
            attribute_id: id,
            axis: false,
            card: false,
            filter: false,
            position: bindings.length,
          },
        ];
    change(
      next.map((b) =>
        ids.includes(b.attribute_id)
          ? {
              ...b,
              [role]: true,
              [`${role}_position`]: ids.indexOf(b.attribute_id),
            }
          : b,
      ),
    );
  }
  function move(id: string, role: Role, direction: number) {
    const ids = members(role).map((b) => b.attribute_id),
      index = ids.indexOf(id),
      target = index + direction;
    if (target < 0 || target >= ids.length) return;
    [ids[index], ids[target]] = [ids[target], ids[index]];
    change(
      bindings.map((b) =>
        ids.includes(b.attribute_id)
          ? { ...b, [`${role}_position`]: ids.indexOf(b.attribute_id) }
          : b,
      ),
    );
  }
  const sort = useSmoothSort<Role>({
    canDrop: ({ id }, zone): zone is Role => {
      const attribute = attributesByID.get(id);
      return editable && !pending && !!attribute &&
        (zone === "card" || zone === "filter" || (zone === "axis" && attribute.kind === "enum")) &&
        (bindings.length < 100 || bindings.some(binding => binding.attribute_id === id));
    },
    onDrop: ({ id }, target) => insert(id, target.zone, target.before),
  });
  const grip = (id: string, zone: string, title: string) => editable && !pending && (
    <span className="home-layout-grip" title={`کشیدن ${title}`}
      onPointerDown={event => sort.start(event, { id, zone })} aria-hidden="true">
      <DragIndicatorRounded fontSize="small" />
    </span>
  );

  if (conversion)
    return (
      <AxisConversionDialog
        category={original}
        proposedBindings={bindings}
        close={() => setConversion(false)}
        completed={close}
      />
    );
  return (
    <Dialog open fullWidth maxWidth="xl" onClose={() => !pending && close()}>
      <GuidedFormTitle section="category-bindings">خصوصیات دسته · {original.name}</GuidedFormTitle>
      <DialogContent ref={sort.root} {...sort.pointerEvents} className="category-zone-editor">
        <p className="muted">
          دستگیرهٔ خصوصیت را بگیرید. کارت‌ها هنگام حرکت جا باز می‌کنند و می‌توانید
          یک خصوصیت را در چند بخش داشته باشید. دکمه‌های افزودن و بالا/پایین برای
          کار با صفحه‌کلید هم در دسترس‌اند.
        </p>
        {!editable && <Alert severity="info">این دسته فقط خواندنی است.</Alert>}
        {error && <Alert severity="error">{error}</Alert>}
        {stale && (
          <Alert
            severity="warning"
            action={
              <Button
                disabled={pending}
                onClick={() => {
                  setOriginal(latest!);
                  change(latest!.bindings ?? []);
                }}
              >
                دریافت نسخهٔ تازه
              </Button>
            }
          >
            دسته تغییر کرده است؛ نسخهٔ تازه را دریافت کنید. پیش‌نویس فعلی جایگزین
            می‌شود.
          </Alert>
        )}
        <div className="attribute-zones">
          <section
            className="attribute-zone attribute-library-zone"
            aria-label="کتابخانه خصوصیات"
          >
            <h3>کتابخانهٔ خصوصیات</h3>
            <TextField size="small"
              label="جست‌وجوی خصوصیت"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
            <div className="attribute-zone-items">
              {available.rows.map((a) => (
                <article
                  key={a.id}
                  className="attribute-zone-item"
                  data-attribute-id={a.id}
                  data-sort-item={a.id}
                >
                  <div className="attribute-zone-item-heading">
                    {grip(a.id, "library", a.name)}
                    <b>{a.name}</b>
                  </div>
                  <small>
                    {a.kind === "enum"
                      ? "انتخابی"
                      : a.kind === "number"
                        ? "عدد"
                        : "متن"}
                    {a.unit ? " · " + a.unit : ""}
                  </small>
                  <div className="attribute-zone-add-actions">
                    {roles.map((r) => (
                      <Button
                        key={r.id}
                        size="small"
                        disabled={
                          !editable ||
                          pending ||
                          (r.id === "axis" && a.kind !== "enum") ||
                          bindings.some(
                            (b) => b.attribute_id === a.id && b[r.id],
                          )
                        }
                        aria-label={`افزودن ${a.name} به ${r.title}`}
                        onClick={() => insert(a.id, r.id)}
                      >
                        + {r.title}
                      </Button>
                    ))}
                  </div>
                </article>
              ))}
              {!available.controls.total && <p>خصوصیتی پیدا نشد.</p>}
            </div>
            <PaginationControls {...available.controls} />
          </section>
          <div className="attribute-zone-groups">
          {roles.map((role) => {
            const ids = members(role.id).map(binding => binding.attribute_id);
            const staged = previewSortRows(ids, role.id, sort.preview, false);
            return <section
              key={role.id}
              aria-label={role.title}
              data-zone={role.id}
              data-sort-zone={role.id}
              className="attribute-zone"
              data-drop-active={sort.preview?.target?.zone === role.id || undefined}
            >
              <h3>
                {role.title}{" "}
                <small>
                  ({ids.length.toLocaleString("fa-IR")})
                </small>
              </h3>
              <p className="muted">{role.note}</p>
              <div className="attribute-zone-items" data-sort-list>
                {staged.map((id, position) => {
                  if (!id) return <div key="placeholder" aria-hidden="true" data-sort-placeholder
                    style={{ height: Math.min(sort.preview?.height ?? 64, 86) }} />;
                  const attribute = attributesByID.get(id);
                  return (
                    <article key={id} data-attribute-id={id} data-sort-item={id}
                      className="attribute-zone-item">
                      <div className="attribute-zone-item-heading">
                        {grip(id, role.id, attribute?.name ?? "خصوصیت")}
                        <b>{attribute?.name ?? "خصوصیت حذف‌شده"}</b>
                        <small>{(position + 1).toLocaleString("fa-IR")}</small>
                      </div>
                      <div className="attribute-zone-item-actions">
                        <Button
                          size="small"
                          disabled={!editable || pending || position === 0}
                          aria-label={`بالا بردن ${attribute?.name} در ${role.title}`}
                          onClick={() =>
                            move(id, role.id, -1)
                          }
                        >
                          ↑
                        </Button>
                        <Button
                          size="small"
                          disabled={
                            !editable || pending || position === staged.length - 1
                          }
                          aria-label={`پایین بردن ${attribute?.name} در ${role.title}`}
                          onClick={() => move(id, role.id, 1)}
                        >
                          ↓
                        </Button>
                        <Button
                          size="small"
                          color="error"
                          disabled={!editable || pending}
                          aria-label={`حذف ${attribute?.name} از ${role.title}`}
                          onClick={() =>
                            change(
                              bindings.map((b) =>
                                b.attribute_id === id
                                  ? { ...b, [role.id]: false }
                                  : b,
                              ),
                            )
                          }
                        >
                          حذف
                        </Button>
                      </div>
                    </article>
                  );
                })}
                {!staged.length && (
                  <div className="attribute-zone-empty">
                    خصوصیت را اینجا رها کنید
                  </div>
                )}
              </div>
            </section>;
          })}
          </div>
        </div>
      </DialogContent>
      <DialogActions>
        <Button disabled={pending} onClick={close}>
          انصراف
        </Button>
        <Button
          variant="contained"
          disabled={!editable || pending || stale}
          onClick={async () => {
            if (pending) return;
            if (
              !sameAxes(original.bindings ?? [], bindings) &&
              products.length > 0
            ) {
              if (!can("category.axes.convert")) {
                setError(
                  "برای تغییر محور تنوعِ دارای محصول، مجوز تبدیل محور لازم است.",
                );
                return;
              }
              setConversion(true);
              return;
            }
            setPending(true);
            setError("");
            try {
              await execute({
                action: "category.bindings.set",
                target: original.id,
                version: original.version,
                bindings,
                idempotency_key: key,
              });
              close();
            } catch (cause) {
              setError(
                cause instanceof Error ? cause.message : "ذخیره انجام نشد.",
              );
            } finally {
              setPending(false);
            }
          }}
        >
          {pending ? "در حال ذخیره…" : "ذخیرهٔ خصوصیات"}
        </Button>
      </DialogActions>
    </Dialog>
  );
}
