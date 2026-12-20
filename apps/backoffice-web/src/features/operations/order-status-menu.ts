import { useQuery } from "@tanstack/react-query";
import { apiRequest } from "../../shared/api";
import type { DeliveryPlan } from "../../../../../packages/commerce-client/types";

export const orderStatusMenu = [
  { id: "awaiting-payment", name: "در انتظار پرداخت", states: ["awaiting-payment", "awaiting-confirmation"] },
  { id: "awaiting-supply", name: "در انتظار تأمین", states: ["placed", "awaiting-supply"] },
  { id: "supply-confirmed", name: "تأمین تأییدشده", states: ["confirmed", "supplied"] },
  { id: "order-processing", name: "در حال آماده‌سازی", states: ["preparing", "packing"] },
  { id: "awaiting-shipment", name: "آمادهٔ ارسال", states: ["ready-to-ship", "awaiting-dispatch"] },
  { id: "shipped", name: "ارسال‌شده", states: ["shipped"] },
  { id: "delivered", name: "تحویل‌شده", states: ["delivered"] },
  { id: "on-hold", name: "نیازمند رسیدگی", states: ["supply-exception", "on-hold"] },
  { id: "mixed", name: "مرسوله‌ها در چند مرحله", states: ["mixed"] },
  { id: "cancelled", name: "لغوشده", states: ["cancelled"] },
];

export const sellerOrderStatusMenu = [
  { id: "awaiting-supply", name: "در انتظار شروع یا تأمین", actions: ["start", "supply"] },
  { id: "supply-confirmed", name: "در انتظار بسته‌بندی", actions: ["pack"] },
  { id: "awaiting-shipment", name: "در انتظار ثبت ارسال", actions: ["ship"] },
  { id: "shipped", name: "در انتظار تأیید تحویل", actions: ["deliver"] },
];

type SellerOrder = {
  allowed_actions?: string[];
  id: string;
  purchase_number: string;
  store_id: string;
  can_print?: boolean;
  city: string;
  status: string;
  order_status: string;
  payment_status: string;
  shipping_method: string;
  collection_mode?: string;
  shipping_fee_toman?: string;
  delivery?: DeliveryPlan;
  delivery_from: string;
  delivery_to: string;
  items: { name: string; quantity: number; unit_price_toman: string }[];
};

export const sellerOrderListKey = (token: string) => ["seller-order-list", token];

export function useSellerOrderList(token: string, enabled = true) {
  return useQuery({
    queryKey: sellerOrderListKey(token),
    queryFn: () => apiRequest<SellerOrder[]>("/seller/checkout/orders", token),
    enabled,
    staleTime: 15_000,
  });
}

export function sellerOrderMatches(row: SellerOrder, status: typeof sellerOrderStatusMenu[number]) {
  return row.allowed_actions?.some(action => status.actions.includes(action)) ?? false;
}
