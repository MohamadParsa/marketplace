export const ticketStatuses = {
  new: "جدید",
  "in-progress": "در حال بررسی",
  "waiting-customer": "منتظر پاسخ مشتری",
  closed: "بسته‌شده",
} as const;

export const ticketKinds = { general: "پرسش عمومی", order: "پیگیری سفارش" } as const;

export type Ticket = {
  id: string;
  kind: keyof typeof ticketKinds;
  subject: string;
  status: keyof typeof ticketStatuses;
  assignee?: string;
  purchase_id?: string;
  purchase_number?: string;
  shipment_id?: string;
  item_id?: string;
  related_label?: string;
  display_related_label?: string;
  updated_at: string;
  version: number;
};

export type TicketMessage = { id: string; author: "customer" | "support"; body: string; created_at: string };
export type TicketOption = { id: string; name: string };
export type TicketPage = { tickets: Ticket[]; next_offset?: number };
export type TicketDetail = Ticket & { messages: TicketMessage[]; next_before?: number; staff?: TicketOption[]; cases?: TicketOption[] };
export type TicketOrder = { purchase_id: string; purchase_number: string; shipments: (TicketOption & { items: TicketOption[] })[]; tickets: Ticket[] };
export type TicketMutation = Ticket & { existing?: boolean };

export function ticketDate(value: string) {
  return new Intl.DateTimeFormat("fa-IR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));
}
