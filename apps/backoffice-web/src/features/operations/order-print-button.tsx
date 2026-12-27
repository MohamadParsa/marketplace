import { useState } from "react";
import { Alert, Button } from "@mui/material";
import { openOrderPrint, type OrderPrintResponse } from "../../../../../packages/commerce-client/order-print";
import { ApiError, apiRequest } from "../../shared/api";
import { useWorkspace } from "../../shared/workspace";

export function OrderPrintButton({ label, path, ids, disabled }: {
  label: string;
  path: string;
  ids?: readonly string[];
  disabled?: boolean;
}) {
  const { authToken } = useWorkspace();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function print() {
    setBusy(true);
    setError("");
    try {
      await openOrderPrint(() => apiRequest<OrderPrintResponse>(path, authToken, ids ? { ids } : undefined));
    } catch (reason) {
      if (reason instanceof ApiError && reason.code === "sender_address_incomplete") {
        setError("برای چاپ برچسب، ابتدا نشانی فرستنده را در مشخصات فروشگاه ثبت کنید.");
      } else if (reason instanceof ApiError && reason.code === "address_incomplete") {
        setError("نام، نشانی، کد پستی یا شماره تماس گیرنده کامل نیست.");
      } else {
        setError(reason instanceof Error ? reason.message : "آماده‌سازی چاپ انجام نشد.");
      }
    } finally {
      setBusy(false);
    }
  }

  return <>
    <Button size="small" variant="outlined" disabled={disabled || busy} onClick={() => void print()}>
      {busy ? "در حال آماده‌سازی…" : label}
    </Button>
    {error && <Alert severity="error" onClose={() => setError("")}>{error}</Alert>}
  </>;
}

export function SellerOrderPrintButtons({ id }: { id: string }) {
  const base = "/seller/checkout/orders/" + encodeURIComponent(id);
  return <>
    <OrderPrintButton path={base + "/postal-label/thermal"} label="چاپ لیبل پستی ۱۰×۵" />
    <OrderPrintButton path={base + "/postal-label"} label="چاپ برچسب پستی A5" />
    <OrderPrintButton path={base + "/invoice"} label="چاپ فاکتور فروشگاه" />
  </>;
}
