import { useEffect, useRef, useState, type MouseEvent, type ReactNode } from "react";
import { itemPalette, paletteStyle, type HomePalette } from "./home-appearance";
import type { ManagedCircleItem } from "./home-managed-sections";
import { isListingLocation } from "./listing-location";
import { navigate } from "./navigation";
import { homeCategoryIcon } from "./home-category-icons";

const api = import.meta.env.VITE_API_BASE_URL ?? "";
const tapMotionMs = 145;

function TileIcon({ item, renderIcon }: { item: ManagedCircleItem; renderIcon: (name: string) => ReactNode }) {
  const [failed, setFailed] = useState(false);
  return <span className="lh-managed-item-icon" aria-hidden="true">
    {item.image_url && !failed
      ? <img src={api + item.image_url} alt="" width="24" height="24" loading="lazy"
          decoding="async" onError={() => setFailed(true)} />
      : renderIcon(homeCategoryIcon(item.link, item.icon))}
  </span>;
}

function prefersReducedMotion() {
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

export function HomeCategoryTiles({ title, items, itemAppearance, renderIcon }: {
  title: string;
  items: ManagedCircleItem[];
  itemAppearance?: HomePalette;
  renderIcon: (name: string) => ReactNode;
}) {
  const stage = useRef<HTMLDivElement>(null);
  const orb = useRef<HTMLSpanElement>(null);
  const motion = useRef<{ tile: HTMLAnchorElement; animation: Animation }>();
  const pendingNavigation = useRef<number>();

  useEffect(() => () => {
    window.clearTimeout(pendingNavigation.current);
    motion.current?.animation.cancel();
  }, []);

  function moveOrb(tile: HTMLAnchorElement, duration: number) {
    const dot = orb.current;
    const root = stage.current;
    const icon = tile.querySelector(".lh-managed-item-icon");
    const dock = tile.querySelector(".lh-category-tile-dock");
    if (!dot?.animate || !root || !icon || !dock || prefersReducedMotion()) return false;

    const region = root.getBoundingClientRect();
    const center = (node: Element) => {
      const bounds = node.getBoundingClientRect();
      return { x: bounds.left - region.left + bounds.width / 2, y: bounds.top - region.top + bounds.height / 2 };
    };
    const from = center(dot.hidden ? icon : dot);
    const to = center(dock);
    const lift = Math.min(28, 8 + Math.abs(to.x - from.x) * .075);
    const transform = (x: number, y: number, scale: number) =>
      `translate3d(${x}px, ${y}px, 0) translate(-50%, -50%) scale(${scale})`;
    motion.current?.animation.cancel();
    dot.hidden = false;
    dot.style.setProperty("--category-orb-accent", getComputedStyle(icon).color);
    dot.style.transform = transform(to.x, to.y, .48);
    const animation = dot.animate([
      { transform: transform(from.x, from.y, .48) },
      { transform: transform(from.x + (to.x - from.x) * .56, Math.max(6, (from.y + to.y) / 2 - lift), .96), offset: .43 },
      { transform: transform(to.x, to.y, .48) },
    ], { duration, easing: "cubic-bezier(.2,.65,.3,1)" });
    motion.current = { tile, animation };
    return true;
  }

  function preview(tile: HTMLAnchorElement) {
    if (pendingNavigation.current !== undefined || motion.current?.tile === tile) return;
    moveOrb(tile, 300);
  }

  function clearPreview() {
    if (pendingNavigation.current !== undefined || !orb.current) return;
    motion.current?.animation.cancel();
    motion.current = undefined;
    orb.current.hidden = true;
  }

  function activate(event: MouseEvent<HTMLAnchorElement>) {
    if (event.defaultPrevented || event.button !== 0 || event.ctrlKey || event.metaKey ||
      event.shiftKey || event.altKey || prefersReducedMotion()) return;

    const tile = event.currentTarget;
    const destination = new URL(tile.href);
    if (destination.origin !== location.origin || !isListingLocation(destination.pathname)) return;
    if (motion.current?.tile === tile && motion.current.animation.playState === "finished" &&
      pendingNavigation.current === undefined) return;
    if (!moveOrb(tile, tapMotionMs)) return;

    event.preventDefault();
    window.clearTimeout(pendingNavigation.current);
    pendingNavigation.current = window.setTimeout(() => {
      pendingNavigation.current = undefined;
      navigate(destination.href);
    }, tapMotionMs);
  }

  return <div className="lh-category-tile-stage" ref={stage}
    onPointerLeave={clearPreview}
    onBlur={event => {
      if (!event.currentTarget.contains(event.relatedTarget)) clearPreview();
    }}>
    <ul className="lh-category-tiles-list" aria-label={title}>
      {items.map((item, index) => <li key={index}>
        <a href={item.link} data-category-icon={homeCategoryIcon(item.link, item.icon)}
          style={paletteStyle(itemPalette(itemAppearance, item.appearance), "item")}
          onPointerEnter={event => {
            if (event.pointerType === "mouse") preview(event.currentTarget);
          }}
          onFocus={event => {
            if (event.currentTarget.matches(":focus-visible")) preview(event.currentTarget);
          }}
          onClick={activate}>
          <TileIcon key={item.image_url ?? ""} item={item} renderIcon={renderIcon} />
          <span className="lh-category-tile-title">{item.title}</span>
          <span className="lh-category-tile-dock" aria-hidden="true" />
        </a>
      </li>)}
    </ul>
    <span ref={orb} className="lh-category-tile-orb" aria-hidden="true" hidden />
  </div>;
}
