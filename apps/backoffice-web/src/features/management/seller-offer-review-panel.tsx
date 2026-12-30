import { productLink } from "../../shared/catalog-links";
import { useState } from "react";
import { Alert, Button, TextField } from "@mui/material";
import { Link } from "react-router-dom";
import { useWorkspace } from "../../shared/workspace";
import { DataTable } from "../../shared/components";
import { dateTime, money, number } from "../../shared/format";
import type {
  OfferEvaluation,
  OfferRevision,
  ProductWorkspace,
  SellerOfferControls,
} from "../../shared/types";

const emptyControls: SellerOfferControls = {
  version: 0,
  price_tolerance_bps: 0,
  discount_tolerance_bps: 0,
};
const states: Record<string, string> = {
  applied: "اعمال مستقیم طبق تلورانس",
  pending: "در انتظار تأیید",
  approved: "تأیید شده",
  rejected: "رد شده",
  superseded: "جایگزین با درخواست جدید",
};
function Evaluation({ value: e }: { value: OfferEvaluation }) {
  return (
    <small>
      مرجع:{" "}
      {e.reference_count
        ? `${money(Number(e.reference_sum) / e.reference_count)} از ${number(e.reference_count)} عرضهٔ دیگر`
        : "مرجع فروشندهٔ دیگر ندارد"}{" "}
      · تلورانس قیمت {number(e.controls.price_tolerance_bps / 100)}٪ / تخفیف{" "}
      {number(e.controls.discount_tolerance_bps / 100)}٪ ·{" "}
      {e.price_review ? "قیمت نیازمند بررسی" : "قیمت در محدوده"} ·{" "}
      {e.discount_review ? "تخفیف نیازمند بررسی" : "تخفیف در محدوده"}
    </small>
  );
}

export function SellerOfferReviewPanel({
  workspace: product,
}: {
  workspace?: ProductWorkspace;
}) {
  const { state, role, surface, execute, busy } = useWorkspace();
  const admin = surface === "backoffice" && role === "super-admin";
  const controls =
    product?.seller_offer_controls ??
    state.seller_offer_controls ??
    emptyControls;
  const revisions = product
    ? (product.offer_revisions ?? []).filter(row => row.product_id === product.product.id)
    : state.offer_revisions ?? [];
  const [editing, setEditing] = useState<SellerOfferControls>();
  const [reason, setReason] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const run = async (r: OfferRevision, approve: boolean) => {
    setError("");
    setNotice("");
    try {
      await execute({
        action: approve ? "offer.review.approve" : "offer.review.reject",
        target: r.id,
        version: r.version,
        reason,
        value: r.current_evaluation?.fingerprint,
        idempotency_key: crypto.randomUUID(),
      });
      setReason("");
      setNotice("نتیجه بررسی قیمت و تخفیف ثبت شد.");
    } catch (e) {
      setError(
        (e as Error).message +
          " در صورت تغییر اطلاعات، صفحه را بازخوانی و مرجع تازه را بررسی کنید؛ ورودی شما حفظ شده است.",
      );
    }
  };
  if (!admin && !revisions.length) return null;
  const heading = "کنترل قیمت و تخفیف فروشندگان · " + number(revisions.filter(row => row.state === "pending").length) + " درخواست در انتظار";
  const Container = product ? "details" : "section";
  return (
    <Container className="work-queue seller-offer-review">
      {product ? <summary>{heading}</summary> : <div className="dashboard-queue-heading"><h2>{heading}</h2></div>}
      {error && <Alert severity="error">{error}</Alert>}
      {notice && <Alert severity="success">{notice}</Alert>}
      {admin && !product && (
        <>
          <h3>تلورانس عمومی فروشندگان</h3>
          <p>با مقدار صفر، قیمت‌گذاری بدون صف تأیید انجام می‌شود. درخواست‌های موجود از جدول پایین پیگیری می‌شوند.</p>
          {!editing ? (
            <Button onClick={() => setEditing({ ...controls })}>
              ویرایش تلورانس قیمت و تخفیف
            </Button>
          ) : (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                setError("");
                void execute({
                  action: "settings.seller-offers.set",
                  version: editing.version,
                  seller_offer_controls: editing,
                  idempotency_key: crypto.randomUUID(),
                })
                  .then(() => {
                    setEditing(undefined);
                    setNotice("تلورانس عمومی ذخیره شد.");
                  })
                  .catch((e) => setError((e as Error).message));
              }}
            >
              <div className="commerce-grid">
                <TextField
                  type="number"
                  label="تلورانس قیمت پایه نسبت به میانگین دیگران (درصد)"
                  value={editing.price_tolerance_bps / 100}
                  inputProps={{ min: 0, max: 100, step: 0.01 }}
                  onChange={(e) =>
                    setEditing({
                      ...editing,
                      price_tolerance_bps: Math.round(
                        Number(e.target.value) * 100,
                      ),
                    })
                  }
                  required
                />
                <TextField
                  type="number"
                  label="سقف تخفیف بدون تأیید (درصد)"
                  value={editing.discount_tolerance_bps / 100}
                  inputProps={{ min: 0, max: 100, step: 0.01 }}
                  onChange={(e) =>
                    setEditing({
                      ...editing,
                      discount_tolerance_bps: Math.round(
                        Number(e.target.value) * 100,
                      ),
                    })
                  }
                  required
                />
              </div>
              <Button onClick={() => setEditing(undefined)} disabled={busy}>
                انصراف
              </Button>
              <Button type="submit" variant="contained" disabled={busy}>
                ذخیره تلورانس عمومی
              </Button>
            </form>
          )}
          <p>
            جاری: قیمت {number(controls.price_tolerance_bps / 100)}٪ · تخفیف{" "}
            {number(controls.discount_tolerance_bps / 100)}٪
          </p>
        </>
      )}
      {admin && revisions.some((r) => r.state === "pending") && (
        <TextField
          fullWidth
          multiline
          minRows={2}
          label="دلیل بررسی قیمت یا تخفیف"
          value={reason}
          onChange={(e) => setReason(e.target.value)}
        />
      )}
      <DataTable
        compactToolbar
        empty="درخواستی برای بررسی قیمت یا تخفیف ثبت نشده است."
        rows={revisions}
        columns={[
          {
            title: "محصول / فروشگاه",
            render: (r) => (
              <>
                <Link to={productLink({ id: r.product_id })}>
                  {state.products?.find((p) => p.id === r.product_id)?.name ??
                    product?.product.name ??
                    "جزئیات محصول"}
                </Link>
                <small>
                  {state.stores?.find((s) => s.id === r.store_id)?.name}
                </small>
              </>
            ),
          },
          {
            title: "قیمت قبلی و پیشنهادی",
            render: (r) => (
              <>
                <small>
                  قبلی:{" "}
                  {r.previous_price > 0
                    ? money(r.previous_price)
                    : "بدون قیمت تأییدشده"}
                </small>
                <b>پیشنهادی: {money(r.price)}</b>
                {r.purchase_cost_rial!==undefined && <small>قیمت خرید هر واحد: {money(r.purchase_cost_rial)}</small>}
                {r.previous_regular_price > r.previous_price && <small>پایهٔ قبلی: {money(r.previous_regular_price)}</small>}
                <small>
                  پایه قبل از تخفیف: {money(r.regular_price || r.price)}
                </small>
                <small>{dateTime(r.submitted_at)}</small>
                <small>
                  ثبت‌کننده:{" "}
                  {state.users?.find((u) => u.id === r.submitted_by)?.name ??
                    "کاربر فروشگاه"}
                </small>
              </>
            ),
          },
          {
            title: "مرجع و وضعیت",
            render: (r) => (
              <>
                <b>{states[r.state] ?? r.state}</b>
                {r.stale && (
                  <small>
                    نسخه عرضه تغییر کرده؛ قیمت و تخفیف باید دوباره ارسال شوند.
                  </small>
                )}
                <Evaluation value={r.evaluation} />
                {r.approved_evaluation && r.approved_evaluation.fingerprint !== r.evaluation.fingerprint && <><small>مرجع ثبت‌شده هنگام تأیید:</small><Evaluation value={r.approved_evaluation} /></>}
                {r.current_evaluation && (
                  <>
                    <small>ارزیابی فعلی پیش از تأیید:</small>
                    <Evaluation value={r.current_evaluation} />
                    {r.current_evaluation.fingerprint !==
                      r.evaluation.fingerprint && (
                      <strong>
                        مرجع یا تنظیم تغییر کرده؛ ارزیابی تازه را بررسی کنید.
                      </strong>
                    )}
                  </>
                )}
                {r.reason && <p>{r.reason}</p>}
                {r.reviewed_by && (
                  <small>
                    بررسی:{" "}
                    {r.reviewed_by === "system"
                      ? "کنترل خودکار تلورانس"
                      : (state.users?.find((u) => u.id === r.reviewed_by)
                          ?.name ?? "ادمین")}
                  </small>
                )}
                {r.reviewed_at && <small>{dateTime(r.reviewed_at)}</small>}
              </>
            ),
          },
          {
            title: "عملیات",
            render: (r) =>
              admin && r.state === "pending" ? (
                <>
                  {r.stale && (
                    <Alert severity="warning">
                      نسخهٔ عرضه تغییر کرده؛ فروشنده باید قیمت و تخفیف را دوباره
                      ارسال کند.
                    </Alert>
                  )}
                  <Button
                    variant="contained"
                    disabled={
                      busy || !reason.trim() || !r.current_evaluation || r.stale
                    }
                    onClick={() => void run(r, true)}
                  >
                    تأیید قیمت و تخفیف
                  </Button>
                  <Button
                    color="error"
                    disabled={busy || !reason.trim()}
                    onClick={() => void run(r, false)}
                  >
                    رد با دلیل
                  </Button>
                </>
              ) : null,
          },
        ]}
      />
    </Container>
  );
}
