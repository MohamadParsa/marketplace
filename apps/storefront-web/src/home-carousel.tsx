import { useCallback, useEffect, useRef, useState, type DragEvent, type KeyboardEvent, type MouseEvent, type PointerEvent } from "react";

type Direction = -1 | 1;
const dragThreshold = 8;
const slideThreshold = 44;
const mouseDragSpeed = 2;
const reducedMotion = () => matchMedia("(prefers-reduced-motion: reduce)").matches;

function cardStride(track: HTMLElement, style: CSSStyleDeclaration) {
  const first = track.firstElementChild;
  return first ? first.getBoundingClientRect().width + (parseFloat(style.columnGap) || 0) : 0;
}

export function useHomeDrag<T extends HTMLElement>(mode: "track" | "slides", enabled: boolean, changeSlide?: (step: Direction) => void) {
  const pointer = useRef<{ id: number; x: number; y: number; scroll: number; dragging: boolean; currentX: number }>();
  const dragFrame = useRef<number>();
  const suppressClick = useRef(false);

  const stopMotion = useCallback(() => {
    if (dragFrame.current !== undefined) cancelAnimationFrame(dragFrame.current);
    dragFrame.current = undefined;
  }, []);

  useEffect(() => stopMotion, [stopMotion]);

  function onPointerDown(event: PointerEvent<T>) {
    if (!event.isPrimary || event.button !== 0) return;
    stopMotion();
    suppressClick.current = false;
    if (!enabled || (mode === "track" && event.pointerType === "touch")) return;
    pointer.current = { id: event.pointerId, x: event.clientX, y: event.clientY, scroll: event.currentTarget.scrollLeft,
      dragging: false, currentX: event.clientX };
  }

  function onPointerMove(event: PointerEvent<T>) {
    const start = pointer.current;
    if (!start || start.id !== event.pointerId) return;
    const dx = event.clientX - start.x;
    const dy = event.clientY - start.y;
    if (!start.dragging) {
      if (Math.abs(dx) < dragThreshold || Math.abs(dx) <= Math.abs(dy)) return;
      start.dragging = true;
      suppressClick.current = true;
      event.currentTarget.setPointerCapture(event.pointerId);
      event.currentTarget.dataset.dragging = "true";
    }
    if (mode === "track") {
      event.preventDefault();
      const track = event.currentTarget;
      start.currentX = event.clientX;
      if (dragFrame.current === undefined) {
        dragFrame.current = requestAnimationFrame(() => {
          dragFrame.current = undefined;
          track.scrollLeft = start.scroll + (start.x - start.currentX) * mouseDragSpeed;
        });
      }
    }
  }

  function endPointer(event: PointerEvent<T>, complete = false) {
    const start = pointer.current;
    if (!start || start.id !== event.pointerId) return;
    pointer.current = undefined;
    const track = event.currentTarget;
    if (mode === "track") {
      stopMotion();
      if (complete && start.dragging) {
        track.scrollLeft = start.scroll + (start.x - event.clientX) * mouseDragSpeed;
      }
    } else if (complete && start.dragging) {
      const dx = event.clientX - start.x;
      if (Math.abs(dx) >= slideThreshold) {
        const rtl = getComputedStyle(track).direction === "rtl";
        changeSlide?.((dx > 0) === rtl ? 1 : -1);
      }
    }
    delete track.dataset.dragging;
  }

  const handlers = {
    onPointerDown,
    onPointerMove,
    onPointerUp: (event: PointerEvent<T>) => endPointer(event, true),
    onPointerCancel: (event: PointerEvent<T>) => endPointer(event),
    onLostPointerCapture: (event: PointerEvent<T>) => {
      // Touch starts with implicit capture on the image before capture moves to the track.
      if (event.target === event.currentTarget) endPointer(event);
    },
    onPointerLeave: (event: PointerEvent<T>) => {
      if (!pointer.current?.dragging) endPointer(event);
    },
    onDragStart: (event: DragEvent<T>) => { if (enabled) event.preventDefault(); },
    onClickCapture: (event: MouseEvent<T>) => {
      if (event.detail === 0 || !suppressClick.current) return;
      suppressClick.current = false;
      event.preventDefault();
      event.stopPropagation();
    },
  };
  return { handlers, stopMotion };
}

const empty = { previous: false, next: false, position: 0 };
const edgeTolerance = 3;

export function useHomeCarousel<T extends HTMLElement>(length: number) {
  const ref = useRef<T>(null);
  const [edges, setEdges] = useState(empty);
  const drag = useHomeDrag<T>("track", edges.previous || edges.next);

  useEffect(() => {
    const track = ref.current;
    if (!track) return;
    const update = () => {
      const range = Math.max(0, track.scrollWidth - track.clientWidth);
      const offset = Math.min(range, Math.abs(track.scrollLeft));
      const next = {
        previous: offset > edgeTolerance,
        next: range - offset > edgeTolerance,
        position: range > edgeTolerance ? Math.round(2 * offset / range) : 0,
      };
      setEdges(value => value.previous === next.previous && value.next === next.next && value.position === next.position ? value : next);
    };
    update();
    const observer = new ResizeObserver(update);
    observer.observe(track);
    for (const child of track.children) observer.observe(child);
    track.addEventListener("scroll", update, { passive: true });
    return () => { observer.disconnect(); track.removeEventListener("scroll", update); };
  }, [length]);

  function move(step: Direction) {
    const track = ref.current;
    if (!track) return;
    drag.stopMotion();
    const style = getComputedStyle(track);
    const increment = cardStride(track, style);
    if (increment <= 0) return;
    const visible = Math.max(1, Math.floor((track.clientWidth + 1) / Math.max(1, increment)));
    track.scrollBy({
      left: increment * visible * step * (style.direction === "rtl" ? -1 : 1),
      behavior: reducedMotion() ? "instant" : "smooth",
    });
  }

  function onKeyDown(event: KeyboardEvent<T>) {
    if (event.target !== event.currentTarget || (event.key !== "ArrowLeft" && event.key !== "ArrowRight")) return;
    const rtl = getComputedStyle(event.currentTarget).direction === "rtl";
    event.preventDefault();
    move((event.key === "ArrowLeft") === rtl ? 1 : -1);
  }

  return { ref, props: { ...drag.handlers, onKeyDown }, ...edges, move };
}

function Arrow({ previous = false }: { previous?: boolean }) {
  return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d={previous ? "m9 6 6 6-6 6" : "m15 6-6 6 6 6"} />
  </svg>;
}

export function HomeCarouselButtons({ id, label, previous = true, next = true, move }: {
  id: string;
  label: string;
  previous?: boolean;
  next?: boolean;
  move: (step: Direction) => void;
}) {
  return <div className="lh-carousel-buttons" role="group" aria-label={`پیمایش ${label}`}>
    <button type="button" className="lh-carousel-arrow" aria-controls={id} aria-label={`قبلی، ${label}`} disabled={!previous} onClick={() => move(-1)}><Arrow previous /></button>
    <button type="button" className="lh-carousel-arrow" aria-controls={id} aria-label={`بعدی، ${label}`} disabled={!next} onClick={() => move(1)}><Arrow /></button>
  </div>;
}
