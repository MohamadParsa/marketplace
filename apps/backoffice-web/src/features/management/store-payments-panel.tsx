import { useEffect, useRef, useState } from "react";
import { Alert, Button, Checkbox, Chip, FormControlLabel, LinearProgress, Switch } from "@mui/material";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { apiRequest } from "../../shared/api";
import { SectionHelp } from "../../shared/section-help";

type Choice = { id: string; name: string; gateway: boolean; active: boolean; granted: boolean; enabled: boolean };
type View = { version: number; selected_only: boolean; can_write: boolean; choices: Choice[] };
export type StorePaymentDirectoryRow = { id: string; name: string };

export function useSellerPaymentStores(token: string) {
  return useQuery({
    queryKey: ["seller-payment-stores", token],
    queryFn: () => apiRequest<StorePaymentDirectoryRow[]>("/seller/stores/payment-methods", token),
  });
}

export function StorePaymentsPanel({ token, storeID, seller = false, enabled, onBusyChange }: {
  token: string; storeID: string; seller?: boolean; enabled: boolean; onBusyChange: (value: boolean) => void;
}) {
  const endpoint = (seller ? "/seller" : "/backoffice") + "/stores/" + encodeURIComponent(storeID) + "/payment-methods";
  const client = useQueryClient();
  const queryKey = ["store-payments", endpoint, token];
  const query = useQuery({ queryKey, queryFn: () => apiRequest<View>(endpoint, token), enabled });
  const [view, setView] = useState<View>();
  const [selectedOnly, setSelectedOnly] = useState(false);
  const [ids, setIDs] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState(false);
  const request = useRef<{ body: string; key: string }>();

  function storedIDs(value: View) {
    return value.choices.filter(item => seller ? !item.enabled : item.granted).map(item => item.id);
  }

  useEffect(() => {
    if (!query.data) return;
    setView(query.data);
    setSelectedOnly(query.data.selected_only);
    setIDs(query.data.choices.filter(item => seller ? !item.enabled : item.granted).map(item => item.id));
    request.current = undefined;
  }, [query.data, seller]);

  function toggle(id: string) {
    setIDs(previous => previous.includes(id) ? previous.filter(value => value !== id) : [...previous, id]);
    setNotice(false);
    setError("");
  }

  const original = view ? storedIDs(view) : [];
  const choicesChanged = ids.length !== original.length || ids.some(id => !original.includes(id));
  const changed = !!view && (seller ? choicesChanged : selectedOnly !== view.selected_only || (selectedOnly && choicesChanged));

  async function save() {
    if (!view?.can_write || !changed || busy) return;
    const input = seller ? { version: view.version, disabled_ids: ids }
      : { version: view.version, selected_only: selectedOnly, allowed_ids: selectedOnly ? ids : [] };
    const body = JSON.stringify(input);
    if (request.current?.body !== body) request.current = { body, key: crypto.randomUUID() };
    setBusy(true);
    onBusyChange(true);
    setError("");
    setNotice(false);
    try {
      const result = await apiRequest<View>(endpoint, token, input, request.current.key);
      client.setQueryData(queryKey, result);
      setView(result);
      setSelectedOnly(result.selected_only);
      setIDs(storedIDs(result));
      request.current = undefined;
      setNotice(true);
    } catch (problem) {
      setError(problem instanceof Error ? problem.message : "ذخیرهٔ روش‌های پرداخت انجام نشد.");
    } finally {
      setBusy(false);
      onBusyChange(false);
    }
  }

  if (!enabled) return null;
  return <section className="compact-editor-stack" aria-label="روش‌های پرداخت فروشگاه">
    <div className="dashboard-queue-heading">
      <div>
        <h3>{seller ? "روش‌های پرداخت فروشگاه" : "مجوز درگاه‌ها و روش‌های پرداخت"}</h3>
        <p>{seller ? "روش‌هایی را که برای این فروشگاه مجاز شده‌اند روشن یا خاموش کنید."
          : "تعیین کنید مشتری برای خرید از این فروشگاه از کدام درگاه یا روش پرداخت بتواند استفاده کند."}</p>
      </div>
      <SectionHelp section={seller ? "seller-store-payments" : "admin-store-payments"} label="راهنمای روش‌های پرداخت" />
    </div>
    {!view && query.isPending && <LinearProgress aria-label="دریافت روش‌های پرداخت" />}
    {(error || query.error) && <Alert severity="error"
      action={<Button disabled={busy} onClick={() => { setError(""); void query.refetch().then(fresh => {
        if (fresh.data) { setView(fresh.data); setSelectedOnly(fresh.data.selected_only); setIDs(storedIDs(fresh.data)); }
      }); }}>خواندن دوباره</Button>}>
      {error || "دریافت روش‌های پرداخت انجام نشد."}
    </Alert>}
    {notice && <Alert severity="success">روش‌های پرداخت فروشگاه ذخیره شد.</Alert>}
    {view && <>
      {!seller && <div className="work-row-actions" role="group" aria-label="محدودهٔ مجوزها">
        <Button size="small" variant={!selectedOnly ? "contained" : "outlined"} aria-pressed={!selectedOnly}
          disabled={!view.can_write || busy} onClick={() => { setSelectedOnly(false); setNotice(false); }}>همهٔ روش‌های سایت</Button>
        <Button size="small" variant={selectedOnly ? "contained" : "outlined"} aria-pressed={selectedOnly}
          disabled={!view.can_write || busy} onClick={() => { setSelectedOnly(true); setNotice(false); }}>فقط گزینه‌های انتخاب‌شده</Button>
      </div>}
      {!view.choices.length && <Alert severity="info">
        {seller ? "هنوز روشی برای این فروشگاه مجاز نشده است." : "هنوز روش پرداختی در سیستم تعریف نشده است."}
      </Alert>}
      <div className="compact-editor-grid">
        {view.choices.map(item => <div key={item.id} className="compact-editor-box">
          <div className="work-row-actions">
            <FormControlLabel label={item.name} control={seller
              ? <Switch checked={!ids.includes(item.id)} disabled={!view.can_write || busy} onChange={() => toggle(item.id)} />
              : <Checkbox checked={!selectedOnly || ids.includes(item.id)} disabled={!view.can_write || busy || !selectedOnly} onChange={() => toggle(item.id)} />} />
            {item.gateway && <Chip size="small" label="درگاه" />}
            {!item.active && <Chip size="small" label="غیرفعال در سایت" />}
            {!seller && item.granted && !item.enabled && <Chip size="small" label="خاموش توسط فروشگاه" />}
          </div>
        </div>)}
      </div>
      {view.can_write && <div className="work-row-actions">
        <Button variant="contained" disabled={!changed || busy} onClick={() => void save()}>{busy ? "در حال ذخیره…" : "ذخیرهٔ روش‌های پرداخت"}</Button>
      </div>}
    </>}
  </section>;
}
