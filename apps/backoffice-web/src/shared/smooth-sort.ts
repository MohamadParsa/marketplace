import { useLayoutEffect, useRef, useState, type PointerEvent } from "react";

type SortItem = { id: string; zone: string };
export type SortTarget<Zone extends string> = { zone: Zone; before?: string };
type Preview<Zone extends string> = { item: SortItem; target?: SortTarget<Zone>; height: number };
type Position = { x: number; y: number };
type Session<Zone extends string> = {
  item: SortItem;
  pointerId: number;
  root: HTMLElement;
  card: HTMLElement;
  start: Position;
  point: Position;
  frame: number;
  floating?: HTMLElement;
  target?: SortTarget<Zone>;
};

export function previewSortRows<Zone extends string>(
  ids: string[], zone: Zone | "library", preview: Preview<Zone> | undefined, transfer: boolean,
): (string | null)[] {
  if (!preview?.target) return ids;
  const { item, target } = preview;
  if (target.zone !== zone) return transfer && item.zone === zone ? ids.filter(id => id !== item.id) : ids;

  const rows: (string | null)[] = ids.filter(id => id !== item.id);
  const position = target.before ? rows.indexOf(target.before) : -1;
  rows.splice(position < 0 ? rows.length : position, 0, null);
  return rows;
}

function positionCards(root: HTMLElement) {
  return new Map(
    Array.from(root.querySelectorAll<HTMLElement>("[data-sort-item]")).map(card => [
      card, card.getBoundingClientRect(),
    ]),
  );
}

function scrollNearEdge(hit: Element | null, point: Position) {
  const page = document.scrollingElement;
  for (let node = hit; node; node = node.parentElement) {
    if (!(node instanceof HTMLElement)) continue;
    const isPage = node === page;
    if (!isPage && !/auto|scroll/.test(getComputedStyle(node).overflowY)) continue;
    if (node.scrollHeight <= node.clientHeight) continue;
    const bounds = node.getBoundingClientRect();
    const top = isPage ? 0 : Math.max(0, bounds.top);
    const bottom = isPage ? window.innerHeight : Math.min(window.innerHeight, bounds.bottom);
    const edge = Math.min(42, (bottom - top) / 4);
    if (edge <= 0) continue;
    const direction = point.y < top + edge ? -1 : point.y > bottom - edge ? 1 : 0;
    if (!direction) continue;
    const distance = direction < 0 ? point.y - top : bottom - point.y;
    const previous = node.scrollTop;
    node.scrollTop += direction * Math.ceil(14 * Math.max(0, 1 - distance / edge));
    if (node.scrollTop !== previous) return true;
  }
  return false;
}

export function useSmoothSort<Zone extends string>({
  canDrop, resolveTarget, onDrop,
}: {
  canDrop: (item: SortItem, zone: string) => zone is Zone;
  resolveTarget?: (item: SortItem, target: SortTarget<Zone>) => SortTarget<Zone>;
  onDrop: (item: SortItem, target: SortTarget<Zone>) => void;
}) {
  const root = useRef<HTMLDivElement>(null);
  const session = useRef<Session<Zone>>();
  const positions = useRef<ReturnType<typeof positionCards>>();
  const animations = useRef(new Map<HTMLElement, Animation>());
  const [preview, setPreview] = useState<Preview<Zone>>();

  function measure(workspace: HTMLElement) {
    if (!positions.current && !matchMedia("(prefers-reduced-motion: reduce)").matches) {
      positions.current = positionCards(workspace);
    }
  }

  useLayoutEffect(() => {
    const before = positions.current;
    positions.current = undefined;
    if (!before) return;
    for (const [card, old] of before) {
      animations.current.get(card)?.cancel();
      if (!card.isConnected) continue;
      const next = card.getBoundingClientRect();
      const dx = old.left - next.left;
      const dy = old.top - next.top;
      if (Math.abs(dx) < 1 && Math.abs(dy) < 1) continue;
      const animation = card.animate(
        [{ transform: `translate(${dx}px, ${dy}px)` }, { transform: "none" }],
        { duration: 190, easing: "cubic-bezier(.2,.8,.2,1)" },
      );
      animations.current.set(card, animation);
      animation.onfinish = animation.oncancel = () => {
        if (animations.current.get(card) === animation) animations.current.delete(card);
      };
    }
  });

  function locate(current: Session<Zone>, hit: Element | null) {
    const zone = hit?.closest<HTMLElement>("[data-sort-zone]");
    const name = zone?.dataset.sortZone;
    if (!zone || !name || !current.root.contains(zone) || !canDrop(current.item, name)) return;
    if (hit?.closest("[data-sort-placeholder]") && current.target?.zone === name) return current.target;

    const list = zone.querySelector<HTMLElement>("[data-sort-list]");
    const top = list ? list.getBoundingClientRect().top + list.clientTop - list.scrollTop : 0;
    const next = Array.from(list?.children ?? []).find(row =>
      row instanceof HTMLElement && row.dataset.sortItem && row.dataset.sortItem !== current.item.id &&
      current.point.y < top + row.offsetTop + row.offsetHeight / 2,
    ) as HTMLElement | undefined;
    const target = { zone: name, before: next?.dataset.sortItem };
    return resolveTarget?.(current.item, target) ?? target;
  }

  function tick(current: Session<Zone>) {
    if (session.current !== current || !current.floating) return;
    const { point, start, floating } = current;
    floating.style.transform = `translate3d(${point.x - start.x}px, ${point.y - start.y}px, 0)`;
    let hit = document.elementFromPoint(point.x, point.y);
    if (scrollNearEdge(hit, point)) hit = document.elementFromPoint(point.x, point.y);
    const target = locate(current, hit);
    if (target?.zone !== current.target?.zone || target?.before !== current.target?.before) {
      measure(current.root);
      current.target = target;
      setPreview({ item: current.item, target, height: floating.offsetHeight });
    }
    current.frame = requestAnimationFrame(() => tick(current));
  }

  function finish(commit: boolean) {
    const current = session.current;
    if (!current) return;
    session.current = undefined;
    if (current.floating) {
      measure(current.root);
      current.floating.remove();
      cancelAnimationFrame(current.frame);
      setPreview(undefined);
      if (commit && current.target) onDrop(current.item, current.target);
    }
    if (current.root.hasPointerCapture(current.pointerId)) current.root.releasePointerCapture(current.pointerId);
  }

  const cancel = useRef(() => finish(false));
  cancel.current = () => finish(false);
  useLayoutEffect(() => {
    function escape(event: KeyboardEvent) {
      if (event.key !== "Escape" || !session.current) return;
      event.stopPropagation();
      cancel.current();
    }
    const runningAnimations = animations.current;
    document.addEventListener("keydown", escape, true);
    return () => {
      document.removeEventListener("keydown", escape, true);
      const current = session.current;
      session.current = undefined;
      if (current) {
        current.floating?.remove();
        cancelAnimationFrame(current.frame);
      }
      for (const animation of runningAnimations.values()) animation.cancel();
    };
  }, []);

  function start(event: PointerEvent<HTMLElement>, item: SortItem) {
    const workspace = root.current;
    const card = event.currentTarget.closest<HTMLElement>("[data-sort-item]");
    if (!workspace || !card || session.current || event.button !== 0 || !event.isPrimary) return;
    const point = { x: event.clientX, y: event.clientY };
    workspace.setPointerCapture(event.pointerId);
    session.current = { item, pointerId: event.pointerId, root: workspace, card, start: point, point, frame: 0 };
  }

  function move(event: PointerEvent<HTMLElement>) {
    const current = session.current;
    if (!current || event.pointerId !== current.pointerId) return;
    current.point = { x: event.clientX, y: event.clientY };
    if (current.floating || Math.hypot(current.point.x - current.start.x, current.point.y - current.start.y) < 5) return;
    const rectangle = current.card.getBoundingClientRect();
    const floating = current.card.cloneNode(true) as HTMLElement;
    floating.removeAttribute("id");
    floating.removeAttribute("data-sort-item");
    floating.querySelectorAll("[id]").forEach(node => node.removeAttribute("id"));
    floating.inert = true;
    floating.setAttribute("aria-hidden", "true");
    floating.classList.add("smooth-sort-floating");
    Object.assign(floating.style, {
      left: rectangle.left + "px", top: rectangle.top + "px", width: rectangle.width + "px",
      direction: getComputedStyle(current.card).direction,
    });
    document.body.append(floating);
    current.floating = floating;
    tick(current);
  }

  function end(event: PointerEvent<HTMLElement>) {
    const current = session.current;
    if (!current || event.pointerId !== current.pointerId) return;
    if (current.floating) {
      current.point = { x: event.clientX, y: event.clientY };
      current.target = locate(current, document.elementFromPoint(event.clientX, event.clientY));
    }
    finish(true);
  }

  function cancelPointer(event: PointerEvent<HTMLElement>) {
    if (event.pointerId === session.current?.pointerId) finish(false);
  }

  return {
    preview, start, root,
    pointerEvents: { onPointerMove: move, onPointerUp: end, onPointerCancel: cancelPointer, onLostPointerCapture: cancelPointer },
  };
}
