import { useEffect, useRef, useState } from "react";
import { Alert, Autocomplete, Button, Checkbox, LinearProgress, Switch, TextField, createFilterOptions } from "@mui/material";
import { CreditCardOutlined, PaymentsOutlined } from "@mui/icons-material";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { apiRequest } from "../../shared/api";
import { SectionHelp } from "../../shared/section-help";

type Choice = { id: string; name: string; gateway: boolean; active: boolean; granted: boolean; enabled: boolean; product_ids?: string[] };
type ProductOption = { id: string; name: string; code?: string };
const filterProducts = createFilterOptions<ProductOption>({ limit: 50, stringify: product => product.name + " " + (product.code ?? "") });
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
  const [expandedGateway, setExpandedGateway] = useState("");
  const [productEdits, setProductEdits] = useState<Record<string, string[]>>({});
  const products = useQuery({
    queryKey: ["store-payment-products", endpoint, token],
    queryFn: () => apiRequest<ProductOption[]>(endpoint + "/products", token),
    enabled: enabled && !!expandedGateway,
  });
  const productOptions = products.data ?? [];
  const productsByID = new Map(productOptions.map(product => [product.id, product]));
  const request = useRef<{ body: string; key: string }>();

  function storedIDs(value: View) {
    return value.choices.filter(item => seller ? !item.enabled : item.granted).map(item => item.id);
  }

  useEffect(() => {
    if (!query.data) return;
    setView(query.data);
    setSelectedOnly(query.data.selected_only);
    setProductEdits({});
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
  const allowedProductEdits = Object.fromEntries(Object.entries(productEdits).filter(([id]) => seller || !selectedOnly || ids.includes(id)));
  const changed = !!view && (Object.keys(allowedProductEdits).length > 0 ||
    (seller ? choicesChanged : selectedOnly !== view.selected_only || (selectedOnly && choicesChanged)));

  function setGatewayProducts(item: Choice, next: ProductOption[]) {
    const ids = next.map(product => product.id).sort();
    const saved = item.product_ids ?? [];
    setNotice(false);
    setError("");
    setProductEdits(previous => {
      const updated = { ...previous };
      if (ids.length === saved.length && ids.every(id => saved.includes(id))) delete updated[item.id];
      else updated[item.id] = ids;
      return updated;
    });
  }

  async function save() {
    if (!view?.can_write || !changed || busy) return;
    const changes = { version: view.version, gateway_products: allowedProductEdits };
    const input = seller ? { ...changes, disabled_ids: ids }
      : { ...changes, selected_only: selectedOnly, allowed_ids: selectedOnly ? ids : [] };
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
      setProductEdits({});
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
        <p>{seller ? "درگاه‌های مجاز را روشن یا خاموش کنید و برای هر درگاه، کالاهای قابل پرداخت را انتخاب کنید."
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
      <ul className="store-payment-options">
        {view.choices.map(item => {
          const checked = seller ? !ids.includes(item.id) : !selectedOnly || ids.includes(item.id);
          const restricted = !seller && !checked;
          const productIDs = productEdits[item.id] ?? item.product_ids ?? [];
          const expanded = item.id === expandedGateway;
          const switchedOff = seller ? !checked : item.granted && !item.enabled;
          return <li key={item.id} className="store-payment-option">
            <span className="store-payment-icon" aria-hidden="true">
              {item.gateway ? <CreditCardOutlined fontSize="small" /> : <PaymentsOutlined fontSize="small" />}
            </span>
            <div className="store-payment-copy">
              <strong>{item.name}</strong>
              <small>{item.gateway ? "درگاه آنلاین" : "روش پرداخت"}{!item.active && " · غیرفعال در سایت"}</small>
              <span className="store-payment-status" data-muted={restricted || switchedOff}>
                {seller ? checked ? "روشن برای فروشگاه" : "خاموش برای فروشگاه"
                  : restricted ? "بدون مجوز برای فروشگاه"
                    : switchedOff ? "مجاز · خاموش توسط فروشگاه" : "مجاز برای فروشگاه"}
              </span>
              {item.gateway && !restricted && <div>
                <Button size="small" variant="text" aria-expanded={expanded}
                  onClick={() => setExpandedGateway(expanded ? "" : item.id)}>
                  {productIDs.length ? "کالاهای انتخاب‌شده (" + productIDs.length.toLocaleString("fa-IR") + ")" : "همهٔ محصولات فروشگاه"}
                </Button>
                {expanded && <div className="store-gateway-products">
                  <Autocomplete multiple size="small" filterOptions={filterProducts} limitTags={3}
                    options={productOptions}
                    loading={products.isFetching}
                    disabled={busy || !view.can_write || !item.active}
                    value={productIDs.map(id => productsByID.get(id) ?? { id, name: "کالای خارج از فهرست عرضه", code: id })}
                    isOptionEqualToValue={(a, b) => a.id === b.id}
                    getOptionLabel={item => item.code ? item.name + " · " + item.code : item.name}
                    onChange={(_, items) => setGatewayProducts(item, items)}
                    noOptionsText="کالایی پیدا نشد"
                    loadingText="در حال دریافت کالاها…"
                    renderInput={params => <TextField {...params} label="محصولات مجاز برای این درگاه"
                      helperText="فهرست خالی یعنی این درگاه برای همهٔ محصولات فروشگاه اعمال شود." />}
                  />
                  {!!productIDs.length && view.can_write && item.active && <Button size="small" disabled={busy}
                    onClick={() => setGatewayProducts(item, [])}>پاک‌کردن فهرست</Button>}
                  {products.isError && <Alert severity="error"
                    action={<Button onClick={() => void products.refetch()}>دریافت دوباره</Button>}>دریافت فهرست کالاها انجام نشد.</Alert>}
                </div>}
              </div>}
            </div>
            {seller
              ? <Switch size="small" checked={checked} disabled={!view.can_write || busy}
                  inputProps={{ "aria-label": "فعال‌بودن " + item.name + " برای فروشگاه" }} onChange={() => toggle(item.id)} />
              : <Checkbox size="small" checked={checked} disabled={!view.can_write || busy || !selectedOnly}
                  inputProps={{ "aria-label": "مجوز استفاده از " + item.name }} onChange={() => toggle(item.id)} />}
          </li>;
        })}
      </ul>
      {view.can_write && <div className="work-row-actions">
        <Button variant="contained" disabled={!changed || busy} onClick={() => void save()}>{busy ? "در حال ذخیره…" : "ذخیرهٔ روش‌های پرداخت"}</Button>
      </div>}
    </>}
  </section>;
}
