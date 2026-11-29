import type { Cart, Quote } from "./types";

// A response is scoped to the authentication lifetime that started its request.
// Version wins over arrival order; sequence resolves equal-version projections.
export class CartResponseGate {
  private epoch = 0;
  private sequence = 0;
  private acceptedSequence = 0;
  private value: Cart | null = null;
  begin() { return { epoch: this.epoch, sequence: ++this.sequence }; }
  current() { return this.value; }
  reset() { this.epoch++; this.value = null; this.acceptedSequence = 0; }
  active(ticket: ReturnType<CartResponseGate["begin"]>) { return ticket.epoch === this.epoch; }
  relevant(ticket: ReturnType<CartResponseGate["begin"]>) { return this.active(ticket) && ticket.sequence >= this.acceptedSequence; }
  accept(ticket: ReturnType<CartResponseGate["begin"]>, incoming: Cart): Cart | null {
    if (!this.active(ticket)) return null;
    const old = this.value;
    if (old && (old.id !== incoming.id || old.version > incoming.version ||
      (old.version === incoming.version && ticket.sequence < this.acceptedSequence))) return old;
    this.value = incoming;
    this.acceptedSequence = ticket.sequence;
    return incoming;
  }
}

export const sameCart = (a: Cart | null | undefined, b: Cart | null | undefined) =>
  !!a && !!b && a.id === b.id && a.version === b.version;

export function checkoutMatchesCart(cart: Cart | null, quote: Quote): boolean {
  if (!cart || quote.cart_id !== cart.id || quote.cart_version !== cart.version) return false;
  const signature = (rows: {offer_id:string; quantity:number; store_id:string}[]) =>
    rows.map(row=>`${row.offer_id}:${row.quantity}:${row.store_id}`).sort().join("|");
  if (signature(cart.items) !== signature(quote.lines)) return false;
  const stores = [...new Set(cart.items.map(row=>row.store_id))].sort();
  return JSON.stringify(stores) === JSON.stringify(quote.shipments.map(row=>row.store_id).sort());
}
