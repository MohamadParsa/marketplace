import { catalogID, catalogReference } from "../../shared/catalog-links";
import { CalendarMonthOutlined, CreditCardOutlined, LocalShippingOutlined } from "@mui/icons-material";
import { WorkTopics } from "../../shared/workspace-layout";
import { SectionHelp } from "../../shared/section-help";
import { useState } from "react";
import { useSearchParams, Navigate } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import {
  Alert,
  Button,
  LinearProgress,
} from "@mui/material";
import { DataTable, PageHeader } from "../../shared/components";
import { EditorTabs } from "../../shared/editor-tabs";
import { StorePaymentsPanel, useSellerPaymentStores } from "./store-payments-panel";
import { useWorkspace } from "../../shared/workspace";
import { ApiError } from "../../shared/api";
import {
  StoreShippingPanel,
  useStoreShippingDirectory,
} from "../commerce/store-shipping-page";
import {
  StorePreparationPage,
  type StorePreparation,
} from "./store-preparation-page";

export function LegacyStoreShippingRoute() {
  const { surface } = useWorkspace();
  const [params] = useSearchParams();
  const next = new URLSearchParams();
  if (params.get("store")) {
    next.set("store", params.get("store")!);
    next.set("tab", "shipping");
  }
  return (
    <Navigate
      replace
      to={
        (surface === "seller" ? "/my-stores" : "/stores") +
        (next.size ? "?" + next.toString() : "")
      }
    />
  );
}

export function SellerStoresPage() {
  const { authToken, surface } = useWorkspace();
  const [params, setParams] = useSearchParams();
  const [shippingBusy, setShippingBusy] = useState(false),
    [preparationBusy, setPreparationBusy] = useState(false),
    [paymentsBusy, setPaymentsBusy] = useState(false);
  const busy = shippingBusy || preparationBusy || paymentsBusy;
  const payments = useSellerPaymentStores(authToken);
  const { query: shipping } = useStoreShippingDirectory();
  const preparation = useQuery<StorePreparation[]>({
    queryKey: ["store-preparation", surface, authToken],
    queryFn: async ({ signal }) => {
      const response = await fetch(
        (import.meta.env.VITE_API_BASE_URL ?? "") +
          "/seller/stores/preparation",
        {
          signal,
          cache: "no-store",
          headers: { Authorization: "Bearer " + authToken },
        },
      );
      if (!response.ok) throw new ApiError(response.status);
      return response.json();
    },
  });
  const loading = shipping.isPending || preparation.isPending || payments.isPending;
  const stores = new Map<
    string,
    { id: string; name: string; shipping: boolean; preparation: boolean; payments: boolean }
  >();
  for (const store of shipping.data?.stores ?? [])
    stores.set(store.id, {
      id: store.id,
      name: store.name,
      shipping: true,
      preparation: false,
      payments: false,
    });
  for (const store of preparation.data ?? [])
    stores.set(store.id, {
      id: store.id,
      name: store.name,
      shipping: stores.get(store.id)?.shipping ?? false,
      preparation: true,
      payments: false,
    });
  for (const store of payments.data ?? []) {
    stores.set(store.id, { id: store.id, name: store.name, shipping: stores.get(store.id)?.shipping ?? false,
      preparation: stores.get(store.id)?.preparation ?? false, payments: true });
  }
  const rows = [...stores.values()].sort((a, b) =>
    a.name.localeCompare(b.name, "fa"),
  );
  const storeParam = catalogID("s", params.get("store") ?? "");
  const selected = storeParam ? rows.find(store => store.id === storeParam) :
    rows.length === 1 && !loading ? rows[0] : undefined;
  const requestedTab = params.get("tab");
  const tab = requestedTab === "payments" && selected?.payments ? "payments"
    : requestedTab === "preparation" && selected?.preparation ? "preparation"
      : selected?.shipping ? "shipping" : selected?.payments ? "payments" : "preparation";
  const changeTab = (tab: string) => {
    const next = new URLSearchParams(params);
    next.set("tab", tab);
    setParams(next, { replace: true });
  };
  const close = () => {
    const next = new URLSearchParams(params);
    next.delete("store");
    next.delete("tab");
    setParams(next, { replace: true });
  };
  const panels = selected
    ? [
        ...(selected.payments ? [{ id: "payments", label: "روش‌های پرداخت", content: (
          <StorePaymentsPanel key={selected.id} token={authToken} storeID={selected.id} seller
            enabled={tab === "payments"} onBusyChange={setPaymentsBusy} />
        ) }] : []),
        ...(selected.shipping
          ? [
              {
                id: "shipping",
                label: "روش‌های حمل",
                content: (
                  <StoreShippingPanel
                    key={selected.id}
                    storeID={selected.id}
                    enabled={tab === "shipping"}
                    onBusyChange={setShippingBusy}
                  />
                ),
              },
            ]
          : []),
        ...(selected.preparation
          ? [
              {
                id: "preparation",
                label: "وقفه و تقویم",
                content: (
                  <StorePreparationPage
                    key={selected.id}
                    storeID={selected.id}
                    embedded
                    enabled={tab === "preparation"}
                    onBusyChange={setPreparationBusy}
                  />
                ),
              },
            ]
          : []),
      ]
    : [];
  return (
    <>
      <PageHeader
        title={selected ? "تنظیم فروشگاه" : "فروشگاه‌های من"}
        action={<>{selected && rows.length > 1 && <Button variant="outlined" disabled={busy} onClick={close}>بازگشت به فروشگاه‌ها</Button>}<SectionHelp section="shipping" label="راهنمای فروشگاه و ارسال" /></>}
        description={selected ? selected.name + " · پرداخت، ارسال و تقویم کاری" : "فروشگاهی را که می‌خواهید تنظیم کنید انتخاب کنید."} areaNavigation={false}
      />
      {loading && (
        <LinearProgress aria-label="دریافت فروشگاه‌های من" />
      )}
      {shipping.error && (
        <Alert severity="error">
          دریافت دسترسی حمل انجام نشد.{" "}
          <Button onClick={() => void shipping.refetch()}>تلاش دوباره</Button>
        </Alert>
      )}
      {preparation.error && (
        <Alert severity="error">
          دریافت دسترسی تقویم انجام نشد.{" "}
          <Button onClick={() => void preparation.refetch()}>
            تلاش دوباره
          </Button>
        </Alert>
      )}
      {payments.error && <Alert severity="error">دریافت دسترسی پرداخت انجام نشد. <Button onClick={() => void payments.refetch()}>تلاش دوباره</Button></Alert>}
      {!loading &&
        !rows.length &&
        !shipping.error &&
        !preparation.error && !payments.error && (
          <Alert severity="info">
            هنوز فروشگاهی برای تنظیم پرداخت، حمل یا تقویم در دسترس نیست.
          </Alert>
        )}
      {!selected && <DataTable
        rows={rows}
        searchable={rows.length > 1}
        showExport={false}
        refresh={async()=>{await Promise.all([shipping.refetch(), preparation.refetch(), payments.refetch()]);}}
        columns={[
          { title: "فروشگاه", render: (store) => <b>{store.name}</b> },
          {
            title: "تنظیمات مجاز",
            render: (store) =>
              [
                store.shipping ? "روش‌های حمل" : "",
                store.preparation ? "وقفه و تقویم" : "",
                store.payments ? "روش‌های پرداخت" : "",
              ]
                .filter(Boolean)
                .join(" · "),
          },
          {
            title: "عملیات",
            render: (store) => (
              <Button
                onClick={() => {
                  setParams({
                    store: catalogReference("s", store.id),
                    tab: store.shipping ? "shipping" : store.payments ? "payments" : "preparation",
                  });
                }}
              >
                تنظیمات فروشگاه
              </Button>
            ),
          },
        ]}
      />}
      {params.has("store") &&
        !selected &&
        !loading && (
          <Alert severity="warning">
            فروشگاه در دسترس نیست یا مجوز مشاهدهٔ آن را ندارید.
            <Button onClick={close}>بازگشت به فروشگاه‌های من</Button>
          </Alert>
        )}

      {selected && <WorkTopics label="تنظیم فروشگاه" items={[
        ...(selected.payments ? [{ to: "/my-stores?" + new URLSearchParams({ store: catalogReference("s", selected.id), tab:"payments" }), label:"روش‌های پرداخت فروشگاه", description:"فعال یا غیرفعال کردن گزینه‌های مجاز", icon:<CreditCardOutlined/> }] : []),
        ...(selected.shipping ? [{ to: "/my-stores?" + new URLSearchParams({ store: catalogReference("s", selected.id), tab:"shipping" }), label:"روش‌های ارسال فروشگاه", description:"تنظیمات مؤثر در خرید و درخواست تغییر اختصاصی", icon:<LocalShippingOutlined/> }] : []),
        ...(selected.preparation ? [{ to: "/my-stores?" + new URLSearchParams({ store: catalogReference("s", selected.id), tab:"preparation" }), label:"روزهای کاری و تعطیلی", description:"زمان آماده‌سازی، وقفه و تقویم", icon:<CalendarMonthOutlined/> }] : []),
      ].filter(() => !busy)}/>}
      {selected && <div className={tab === "preparation" ? "work-split" : "work-stack"}>
        <EditorTabs contained label="بخش‌های فروشگاه من" value={tab} onChange={changeTab} disabled={busy} panels={panels}/>
        {tab === "preparation" && <aside className="panel work-record-side">
          <h2>اثر تنظیمات برای خریدار</h2>
          <dl className="work-record-facts">
            {selected.shipping && <div><dt>روش‌های حمل</dt><dd>روش‌های مجاز و مبلغ کرایه در سبد خرید نمایش داده می‌شوند.</dd></div>}
            {selected.preparation && <div><dt>وقفه و تقویم</dt><dd>روزهای کاری و تعطیلی‌ها در زمان آماده‌شدن سفارش اثر دارند.</dd></div>}
          </dl>
        </aside>}
      </div>}
    </>
  );
}
