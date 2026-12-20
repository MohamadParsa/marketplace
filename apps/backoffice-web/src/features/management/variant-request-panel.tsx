import { GuidedFormTitle } from "../../shared/section-help";
import { WarrantyCaption, warrantyTitle } from "./warranty-settings";
import { useState } from "react";
import {
  Alert,
  Button,
  TextField,
  Dialog,
  DialogContent,
  DialogActions,
  MenuItem,
} from "@mui/material";
import { useWorkspace } from "../../shared/workspace";
import type { ProductWorkspace, VariantRequest } from "../../shared/types";
import { DataTable } from "../../shared/components";

const labels: Record<string, string> = {
  draft: "پیش‌نویس",
  pending: "در انتظار بررسی",
  rejected: "نیازمند اصلاح",
  approved: "تأیید شده",
  withdrawn: "لغوشده",
};
export function VariantRequestPanel({
  workspace: w,
}: {
  workspace: ProductWorkspace;
}) {
  const { execute, surface, busy } = useWorkspace();
  const [reason, setReason] = useState(""),
    [error, setError] = useState("");
  const [editing, setEditing] = useState<VariantRequest>();
  const [cancelling, setCancelling] = useState<VariantRequest>();
  const [selected, setSelected] = useState<Record<string, string>>({});
  const run = async (r: VariantRequest, action: string) => {
    setError("");
    try {
      await execute({
        action,
        target: r.id,
        version: r.version,
        reason,
        variant:
          action === "variant.request.submit"
            ? {
                product_id: w.product.id,
                sku: "",
                values: w.axes.map((a) => ({
                  attribute_id: a.id,
                  value: selected[a.id] ?? "",
                })),
              }
            : undefined,
        idempotency_key: crypto.randomUUID(),
      });
      setReason("");
      setEditing(undefined);
      setCancelling(undefined);
    } catch (e) {
      setError((e as Error).message);
    }
  };
  if (!w.variant_requests?.length) return null;
  return (
    <section className="work-queue compact-editor-stack" aria-label="درخواست‌های تنوع">
      {error && <Alert severity="error">{error}</Alert>}
      <DataTable
        intro={<div className="work-content-body compact-editor-stack">
          <div><h3>درخواست‌های تنوع</h3><p>ترکیب پیشنهادی، فروشگاه و نتیجهٔ بررسی هر درخواست را ببینید.</p></div>
          {surface === "backoffice" && w.permissions.review_content && <TextField
            label="دلیل بررسی تنوع" value={reason} onChange={(event) => setReason(event.target.value)}
            fullWidth multiline minRows={2}/>}
        </div>}
        rows={w.variant_requests}
        columns={[
          {
            title: "ترکیب پیشنهادی",
            render: (r) => (
              <><b>{r.values.map((v) => v.value).join(" / ") || "بدون محور"}</b><WarrantyCaption axes={w.axes} values={r.values} /></>
            ),
          },
          {
            title: "فروشگاه",
            render: (r) =>
              w.stores.find((s) => s.id === r.store_id)?.name ??
              "فروشگاه درخواست‌کننده",
          },
          {
            title: "نتیجه",
            render: (r) => (
              <>
                {labels[r.state] ?? r.state}
                {r.reason && <p>{r.reason}</p>}
                {r.state === "approved" && (
                  <small>تنوع مرجع تأییدشده قابل انتخاب در عرضه است.</small>
                )}
              </>
            ),
          },
          {
            title: "عملیات",
            render: (r) => (
              <>
                {surface === "seller" &&
                  (r.state === "draft" || r.state === "rejected") && (
                    <Button
                      disabled={busy}
                      onClick={() => {
                        setSelected(
                          Object.fromEntries(
                            r.values.map((v) => [v.attribute_id, v.value]),
                          ),
                        );
                        setError("");
                        setEditing(r);
                      }}
                    >
                      اصلاح و ارسال برای بررسی
                    </Button>
                  )}
                {surface === "seller" && ["pending", "draft", "rejected"].includes(r.state) &&
                  <Button color="error" disabled={busy} onClick={() => { setError(""); setCancelling(r); }}>
                    {r.state === "pending" ? "پس‌گرفتن درخواست" : "لغو پیش‌نویس"}
                  </Button>}
                {surface === "backoffice" &&
                  w.permissions.review_content &&
                  r.state === "pending" && (
                    <>
                      <Button
                        variant="contained"
                        disabled={busy}
                        onClick={() => void run(r, "variant.request.approve")}
                      >
                        تأیید تنوع
                      </Button>
                      <Button
                        disabled={busy || !reason.trim()}
                        color="error"
                        onClick={() => void run(r, "variant.request.reject")}
                      >
                        رد تنوع با دلیل
                      </Button>
                    </>
                  )}
              </>
            ),
          },
        ]}
      />
      {cancelling && <Dialog open fullWidth maxWidth="xs" onClose={() => !busy && setCancelling(undefined)}>
        <GuidedFormTitle section="variant-request-edit">{cancelling.state === "pending" ? "پس‌گرفتن درخواست تنوع" : "لغو پیش‌نویس تنوع"}</GuidedFormTitle>
        <DialogContent dividers>
          <p>{cancelling.state === "pending" ? "درخواست دوباره پیش‌نویس می‌شود." : "درخواست از صف کار خارج می‌شود و سابقه باقی می‌ماند."}</p>
          {error && <Alert severity="error">{error}</Alert>}
        </DialogContent>
        <DialogActions>
          <Button disabled={busy} onClick={() => setCancelling(undefined)}>انصراف</Button>
          <Button color="error" variant="contained" disabled={busy} onClick={() => void run(cancelling, "variant.request.cancel")}>تأیید</Button>
        </DialogActions>
      </Dialog>}
      {editing && (
        <Dialog
          open
          fullWidth
          maxWidth="sm"
          onClose={() => {
            if (!busy) setEditing(undefined);
          }}
        >
          <GuidedFormTitle section="variant-request-edit">اصلاح درخواست تنوع</GuidedFormTitle>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void run(editing, "variant.request.submit");
            }}
          >
            <DialogContent className="product-form compact-editor-stack">
              {error && <Alert severity="error">{error}</Alert>}
              {!!editing.reason && <Alert severity="info">{editing.reason}</Alert>}
              <div className="compact-editor-grid">
              {w.axes.map((a) => (
                <TextField
                  select
                  required
                  key={a.id}
                  label={a.is_warranty ? "گارانتی واقعی" : a.name}
                  helperText={a.is_warranty && selected[a.id] ? "نمایش در سایت · " + warrantyTitle(a, selected[a.id]) : undefined}
                  value={selected[a.id] ?? ""}
                  disabled={busy}
                  onChange={(e) =>
                    setSelected({ ...selected, [a.id]: e.target.value })
                  }
                >
                  <MenuItem value="">انتخاب کنید</MenuItem>
                  {a.options.map((o) => (
                    <MenuItem key={o} value={o}>
                      {o}
                    </MenuItem>
                  ))}
                </TextField>
              ))}
              </div>
            </DialogContent>
            <DialogActions>
              <Button disabled={busy} onClick={() => setEditing(undefined)}>
                انصراف
              </Button>
              <Button disabled={busy} variant="contained" type="submit">
                ارسال تنوع برای بررسی
              </Button>
            </DialogActions>
          </form>
        </Dialog>
      )}
    </section>
  );
}
