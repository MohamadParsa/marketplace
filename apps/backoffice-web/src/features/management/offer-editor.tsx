import { SectionHelp } from "../../shared/section-help";
import { useState } from "react";
import { GoldOfferFields, isGoldProduct, useGoldOffer } from "../commerce/gold-pricing";
import { useQueryClient } from "@tanstack/react-query";
import {
  Alert,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  TextField,
} from "@mui/material";
import { useWorkspace } from "../../shared/workspace";
import { ApiError } from "../../shared/api";
import { dateTime, money, recordNumber } from "../../shared/format";
import type { GoldOfferSpec, OfferView, ProductWorkspace } from "../../shared/types";
const rial = (text: string) => {
  if (!/^\d+(\.\d)?$/.test(text)) return undefined;
  const [whole, fraction = "0"] = text.split(".");
  const value = Number(whole) * 10 + Number(fraction);
  return Number.isSafeInteger(value) && value > 0 && value <= 9000000000000000
    ? value
    : undefined;
};

export function OfferEditor({
  workspace: w,
  offer,
  close,
}: {
  workspace: ProductWorkspace;
  offer: OfferView;
  close: () => void;
}) {
  const { state, execute, loadProduct, surface } = useWorkspace(),
    cache = useQueryClient();
  const priceAllowed = w.permissions.price_stores.includes(offer.store_id);
  const stockAllowed = w.permissions.stock_stores.includes(offer.store_id);
  const [current, setCurrent] = useState(offer),
    [price, setPrice] = useState(String(offer.price / 10)),
    [regular, setRegular] = useState(
      offer.regular_price ? String(offer.regular_price / 10) : "",
    ),
    [cost, setCost] = useState(offer.purchase_cost_rial ? String(offer.purchase_cost_rial / 10) : ""),
    [stock, setStock] = useState(String(offer.stock));
  const [gold, setGold] = useState<GoldOfferSpec | undefined>(offer.gold);
  const goldProduct = isGoldProduct(state.categories ?? [], w.product.category_id);
  const directory = useGoldOffer(w.product.id, offer.store_id, goldProduct && priceAllowed);
  const forced = directory.data?.offer_policy?.mode === "formula";
  const fixedOnly = directory.data?.offer_policy?.mode === "fixed";
  const formula = !fixedOnly && (forced || gold?.profile_id !== undefined);
  const [busy, setBusy] = useState(false),
    [error, setError] = useState(""),
    [conflict, setConflict] = useState(false),
    [key, setKey] = useState(crypto.randomUUID());
  const changed = () => {
    setKey(crypto.randomUUID());
    setError("");
  };
  return (
    <Dialog open fullWidth maxWidth="lg" onClose={() => !busy && close()}>
      <DialogTitle className="form-guide-title">
        <span>قیمت و موجودی · {w.stores.find((s) => s.id === offer.store_id)?.name}</span>
        <SectionHelp section="offer" label="راهنمای تغییر قیمت و موجودی" />
      </DialogTitle>
      <form
        onSubmit={async (e) => {
          e.preventDefault();
          if (busy || conflict) return;
          const amount = rial(price),
            before = regular.trim() ? rial(regular) : 0,
            purchaseCost = rial(cost),
            quantity = Number(stock);
          const goldChanged = JSON.stringify(gold) !== JSON.stringify(current.gold);
          const priceChanged = !formula && !forced && (amount !== current.price || before !== (current.regular_price ?? 0));
          const pricing = priceAllowed && (goldChanged || priceChanged || !!cost.trim() && purchaseCost !== current.purchase_cost_rial);
          if (pricing && formula && !gold?.profile_id) { setError("پروفایل نرخ روز را انتخاب کنید."); return; }
          const inventory = stockAllowed && quantity !== current.stock;
          if (!pricing && !inventory) { setError("قیمت، قیمت خرید یا موجودی تغییری نکرده است."); return; }
          if (pricing && cost.trim() && purchaseCost === undefined) { setError("قیمت خرید باید مبلغ مثبت و معتبر به تومان باشد."); return; }
          if (
            pricing && !formula &&
            (amount === undefined ||
              before === undefined ||
              (before > 0 && before <= amount))
          ) {
            setError(
              "قیمت نهایی مثبت باشد و قیمت قبل از تخفیف، خالی یا بیشتر از قیمت نهایی باشد.",
            );
            return;
          }
          if (
            stockAllowed &&
            (!Number.isInteger(quantity) ||
              quantity < current.reserved ||
              quantity > 1000000000)
          ) {
            setError(
              `موجودی کل باید عدد صحیح و حداقل برابر رزرو (${current.reserved}) باشد.`,
            );
            return;
          }
          setBusy(true);
          setError("");
          try {
            await execute({
              action: "offer.update",
              target: offer.id,
              version: current.version,
              idempotency_key: key,
              offer: {
                ...(pricing ? { price: formula ? undefined : amount, regular_price: formula ? undefined : before,
                  gold: formula ? gold : current.gold ? {} : undefined, purchase_cost_rial: purchaseCost } : {}),
                ...(inventory ? { stock: quantity } : {}),
              },
            });
            close();
          } catch (cause) {
            setError(
              cause instanceof Error ? cause.message : "ذخیره انجام نشد.",
            );
            if (cause instanceof ApiError && cause.status === 409)
              setConflict(true);
          } finally {
            setBusy(false);
          }
        }}
      >
        <DialogContent><div className="work-editor-layout"><section className="work-editor-main compact-editor-stack">
          {surface === "seller" && (
            <Alert severity="info">
              تغییر خارج از محدودهٔ مجاز برای بررسی می‌رود. نتیجه را از «درخواست‌های من» ببینید.
            </Alert>
          )}
          <p>
            {w.product.name} ·{" "}
            {w.variants
              .find((v) => v.id === offer.variant_id)
              ?.values.map((v) => v.value)
              .join(" / ") || "بدون محور"}{" "}
            · عرضهٔ {recordNumber(w, "offer", offer.id)}
          </p>
          {error && (
            <Alert severity={conflict ? "warning" : "error"}>{error}</Alert>
          )}
          {!priceAllowed && (
            <Alert severity="info">
              قیمت فقط خواندنی است؛ مجوز شما برای موجودی اعمال می‌شود.
            </Alert>
          )}
          {!stockAllowed && (
            <Alert severity="info">
              موجودی فقط خواندنی است؛ مجوز شما برای قیمت اعمال می‌شود.
            </Alert>
          )}
          {directory.error && <Alert severity="error">{directory.error.message}</Alert>}
          {directory.data && <GoldOfferFields directory={directory.data} spec={gold} product={w.product.id}
            offer={offer.id} store={offer.store_id} disabled={busy || !priceAllowed}
            onChange={(value) => { setGold(value); changed(); }} />}
          {fixedOnly && gold?.profile_id && priceAllowed && <Button type="button" onClick={() => { setGold({}); changed(); }}>استفاده از قیمت ثابت</Button>}
          {current.gold_unavailable && <Alert severity="warning">این عرضه فعلاً قیمت قابل خرید ندارد. نرخ پایه، سیاست و مشخصات تنوع را بررسی کنید.</Alert>}
          {current.gold_pricing && <Alert severity="info">قیمت فعلی نرخ روز: {money(current.gold_pricing.total_rial)}</Alert>}
          <div className="commerce-grid">
            {!formula && <><TextField
              label="قیمت نهایی نقدی (تومان)"
              type="number"
              value={price}
              disabled={busy || !priceAllowed}
              inputProps={{ min: 0.1, step: 0.1 }}
              onChange={(e) => {
                setPrice(e.target.value);
                changed();
              }}
              helperText={`جاری: ${money(current.price)}`}
            />
            <TextField
              label="قیمت قبل از تخفیف (تومان)"
              type="number"
              value={regular}
              disabled={busy || !priceAllowed}
              inputProps={{ min: 0.1, step: 0.1 }}
              onChange={(e) => {
                setRegular(e.target.value);
                changed();
              }}
              helperText="برای حذف تخفیف خالی بگذارید."
            /></>}
            {priceAllowed && <TextField
              label="قیمت خرید هر واحد (تومان، اختیاری)"
              type="number" value={cost} disabled={busy}
              inputProps={{ min: 0.1, step: 0.1 }}
              onChange={(e) => { setCost(e.target.value); changed(); }}
              helperText={current.purchase_cost_rial ? "جاری: " + money(current.purchase_cost_rial) : "برای ثبت سابقهٔ تأمین می‌توانید این مبلغ را وارد کنید."}
            />}
            <TextField
              label="موجودی کل"
              type="number"
              value={stock}
              disabled={busy || !stockAllowed}
              required
              inputProps={{ min: current.reserved, max: 1000000000, step: 1 }}
              onChange={(e) => {
                setStock(e.target.value);
                changed();
              }}
              helperText={`رزرو: ${current.reserved.toLocaleString("fa-IR")} · آزاد فعلی: ${current.available.toLocaleString("fa-IR")}`}
            />
          </div>
          {priceAllowed && !!current.purchase_cost_history?.length && <details>
            <summary>تاریخچهٔ قیمت خرید</summary>
            <ul>{[...current.purchase_cost_history].reverse().map((entry,i)=><li key={entry.at+"-"+i}>
              {entry.previous ? money(entry.previous) : "ثبت نشده"} ← {money(entry.current)} · {dateTime(entry.at)} · ثبت‌کننده {entry.actor}
              {entry.approver && " · تأییدکننده " + entry.approver}
            </li>)}</ul>
          </details>}
          {conflict && (
            <Button
              disabled={busy}
              onClick={async () => {
                setBusy(true);
                try {
                  const latest = await loadProduct(w.product.id),
                    next = latest.offers.find((o) => o.id === offer.id);
                  if (!next) throw Error("عرضه دیگر در دسترس نیست.");
                  setCurrent(next);
                  cache.setQueryData(
                    ["product", surface, w.product.id],
                    latest,
                  );
                  setKey(crypto.randomUUID());
                  setConflict(false);
                  setError(
                    "نسخهٔ تازه دریافت شد؛ ورودی شما حفظ شده است. مقادیر جاری را بررسی و دوباره ذخیره کنید.",
                  );
                } catch (cause) {
                  setError(
                    cause instanceof Error
                      ? cause.message
                      : "بازخوانی انجام نشد.",
                  );
                } finally {
                  setBusy(false);
                }
              }}
            >
              بازخوانی و بازبینی
            </Button>
          )}

          </section>
          <aside className="work-editor-preview" aria-label="خلاصهٔ قیمت و تعداد">
            <h2>خلاصهٔ عرضه</h2>
            <dl>
              <div><dt>قیمت جاری</dt><dd>{current.gold_pricing ? money(current.gold_pricing.total_rial) : money(current.price)}</dd></div>
              <div><dt>تعداد رزرو</dt><dd>{current.reserved.toLocaleString("fa-IR")}</dd></div>
              <div><dt>آزاد پس از ذخیره</dt><dd>{stock.trim() && Number.isInteger(Number(stock)) && Number(stock) >= current.reserved ? (Number(stock)-current.reserved).toLocaleString("fa-IR") : "—"}</dd></div>
            </dl>
            <p>موجودی آزاد از کم‌کردن تعداد رزرو از موجودی کل به دست می‌آید.</p>
          </aside></div>
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={close}>
            انصراف
          </Button>
          <Button
            type="submit"
            variant="contained"
            disabled={busy || conflict || (!priceAllowed && !stockAllowed)}
          >
            {busy ? "در حال ذخیره…" : "ذخیرهٔ قیمت و موجودی"}
          </Button>
        </DialogActions>
      </form>
    </Dialog>
  );
}
