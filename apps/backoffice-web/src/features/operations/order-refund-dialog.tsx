
import { useRef, useState, type FormEvent } from "react";
import { useQuery } from "@tanstack/react-query";
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, Radio, RadioGroup, Stack, Table, TableBody, TableCell, TableHead, TableRow, TextField, Typography } from "@mui/material";
import { apiRequest } from "../../shared/api";
import { money, type PaymentRefund } from "../../../../../packages/commerce-client/types";

type Preview = {
  order_number: string; version: number; refundable_toman: string; wallet_toman: string;
  online_toman: string; gateway_to_wallet_toman: string; online_available: boolean;
  refund_wallet_withdrawable: boolean; reason?: string; history: PaymentRefund[];
  sources: { kind: string; name: string; paid_toman: string; refund_toman: string }[];
};

const statusLabel = { pending: "در انتظار نتیجهٔ درگاه", completed: "انجام‌شده", failed: "ناموفق" };

export function OrderRefundDialog({ purchase, token, onClose, onChanged }: {
  purchase: string; token: string; onClose: () => void; onChanged: () => Promise<void>;
}) {
  const path = "/backoffice/purchases/" + encodeURIComponent(purchase) + "/payment-refunds";
  const query = useQuery({ queryKey: ["payment-refund", token, purchase], queryFn: () => apiRequest<Preview>(path, token) });
  const plan = query.data;
  const [method, setMethod] = useState<"wallet" | "online">("wallet");
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<PaymentRefund>();
  const [error, setError] = useState("");
  const submitting = useRef(false);
  const key = useRef<{ signature: string; value: string }>();
  const online = method === "online" && Boolean(plan?.online_available);
  const wallet = online ? plan?.wallet_toman : plan?.refundable_toman;
  const eligible = Boolean(plan && !plan.reason && Number(plan.refundable_toman) > 0);
  async function run(work: () => Promise<PaymentRefund>) {
    if (submitting.current) return;
    submitting.current = true;
    setBusy(true);
    setError("");
    try {
      const result = await work();
      setNotice(result);
      if (result.status !== "failed") setReason("");
      await Promise.all([query.refetch(), onChanged()]);
    } catch (e) {
      setError(e instanceof Error ? e.message : "نتیجهٔ درخواست مشخص نیست. وضعیت سفارش را به‌روزرسانی کنید.");
      await query.refetch();
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    if (!plan || !eligible || !reason.trim()) return;
    const input = {
      version: plan.version, method: online ? "online" : "wallet", reason: reason.trim(),
      amount_toman: plan.refundable_toman, online_toman: online ? plan.online_toman : "0",
    };
    const signature = JSON.stringify(input);
    if (key.current?.signature !== signature) key.current = { signature, value: crypto.randomUUID() };
    const operation = key.current.value;
    void run(() => apiRequest<PaymentRefund>(path, token, input, operation));
  }

  return <Dialog open fullWidth maxWidth="sm" onClose={() => { if (!busy) onClose(); }}>
    <form onSubmit={submit}>
      <DialogTitle>استرداد سفارش {plan?.order_number}</DialogTitle>
      <DialogContent>
        <Stack spacing={2} sx={{ pt: 1 }}>
          {query.isPending && <Typography role="status">دریافت ریز پرداخت سفارش…</Typography>}
          {query.isError && <Alert severity="error" action={<Button onClick={() => void query.refetch()}>دریافت دوباره</Button>}>{query.error.message}</Alert>}
          {error && <Alert severity="error">{error}</Alert>}
          {notice && <Alert severity={notice.status === "completed" ? "success" : "warning"}>{statusLabel[notice.status]}</Alert>}
          {plan?.reason && <Alert severity="info">{plan.reason}</Alert>}
          {!!plan?.sources.length && <Table size="small" aria-label="ریز پرداخت سفارش">
            <TableHead><TableRow><TableCell>منشأ پرداخت</TableCell><TableCell>پرداخت‌شده</TableCell><TableCell>قابل استرداد</TableCell></TableRow></TableHead>
            <TableBody>{plan.sources.map(source => <TableRow key={source.kind}>
              <TableCell>{source.name}</TableCell><TableCell>{money(source.paid_toman)}</TableCell><TableCell>{money(source.refund_toman)}</TableCell>
            </TableRow>)}</TableBody>
          </Table>}
          {eligible && plan && <>
            <Typography fontWeight={700}>مبلغ استرداد {money(plan.refundable_toman)}</Typography>
            <Typography variant="body2">این اقدام برای اقلام واجد شرایطِ خرید ثبت می‌شود. برای رسیدگی به آماده‌سازی یا مرجوعی کالا از بخش عملیات سفارش استفاده کنید.</Typography>
            <RadioGroup aria-label="روش استرداد" value={online ? "online" : "wallet"} onChange={event => setMethod(event.target.value === "online" ? "online" : "wallet")}>
              <FormControlLabel value="wallet" control={<Radio disabled={busy} />} label="بازگشت به کیف پول" />
              {plan.online_available && <FormControlLabel value="online" control={<Radio disabled={busy} />} label={`استرداد آنلاین · ${money(plan.online_toman)}`} />}
            </RadioGroup>
            {Number(wallet) > 0 && <Typography>بازگشت به کیف پول {money(wallet ?? "0")}</Typography>}
            {online && Number(wallet) > 0 && <Typography variant="body2">سهم کیف پول پس از تأیید قطعی درگاه ثبت می‌شود.</Typography>}
            {!online && Number(plan.gateway_to_wallet_toman) > 0 && <Typography variant="body2">سهم درگاه در کیف پول {plan.refund_wallet_withdrawable ? "قابل برداشت است." : "فقط برای خرید قابل استفاده است."}</Typography>}
            <TextField required multiline minRows={2} label="دلیل استرداد" disabled={busy} value={reason} onChange={event => setReason(event.target.value)} inputProps={{ maxLength: 1000 }} />
          </>}
          {!!plan?.history.length && <>
            <Typography fontWeight={700}>سابقهٔ استرداد</Typography>
            {plan.history.map(refund => <Stack key={refund.id} direction="row" gap={1} alignItems="center" flexWrap="wrap">
              <Typography variant="body2">{statusLabel[refund.status]}{refund.provider && " · " + refund.provider}</Typography>
              {Number(refund.online_toman) > 0 && <Typography variant="body2">آنلاین {money(refund.online_toman)}</Typography>}
              {Number(refund.wallet_toman) > 0 && <Typography variant="body2">کیف پول {money(refund.wallet_toman)}</Typography>}
              {refund.provider_reference && <Typography variant="body2">مرجع <bdi>{refund.provider_reference}</bdi></Typography>}
              {refund.status === "pending" && <Button disabled={busy} size="small" variant="outlined" onClick={() =>
                void run(() => apiRequest<PaymentRefund>(path + "/" + encodeURIComponent(refund.id) + "/check", token, {}))}>استعلام نتیجه</Button>}
            </Stack>)}
          </>}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={busy}>بستن</Button>
        {eligible && <Button type="submit" variant="contained" disabled={busy || !reason.trim()}>تأیید استرداد</Button>}
      </DialogActions>
    </form>
  </Dialog>;
}
