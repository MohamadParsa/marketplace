export const baleEventOptions = [
  { id: "order.accepted", name: "ثبت سفارش" },
  { id: "order.paid", name: "پرداخت قطعی سفارش" },
  { id: "supply.exception", name: "عدم تأمین سفارش" },
  { id: "fulfillment.ship", name: "ارسال مرسوله" },
  { id: "fulfillment.deliver", name: "تحویل مرسوله" },
  { id: "request.created", name: "درخواست لغو یا مرجوعی" },
  { id: "support.ticket.created", name: "ثبت تیکت پشتیبانی" },
  { id: "support.ticket.order-created", name: "ثبت تیکت پیگیری سفارش" },
  { id: "support.ticket.customer-replied", name: "پاسخ مشتری در تیکت پشتیبانی" },
  { id: "support.ticket.order-customer-replied", name: "پاسخ مشتری در تیکت پیگیری سفارش" },
  { id: "stock.global-zero", name: "صفر شدن موجودی تنوع در همهٔ فروشگاه‌ها" },
  { id: "stock.store-zero", name: "صفر شدن موجودی تنوع در یک فروشگاه" },
  { id: "offer.price-high", name: "قیمت بالاتر از تلورانس" },
  { id: "offer.price-low", name: "قیمت پایین‌تر از تلورانس" },
  { id: "offer.discount-outlier", name: "تخفیف بالاتر از سقف مجاز" },
  { id: "finance.seller-settlement-due", name: "موعد تسویهٔ فروشندگان" },
];
export const baleEventName = (event: string) => baleEventOptions.find(o => o.id === event)?.name ?? event;
