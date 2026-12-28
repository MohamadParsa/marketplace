
import { useEffect, useState, type ReactNode } from "react";
import ExpandMore from "@mui/icons-material/ExpandMore";
import SearchOutlined from "@mui/icons-material/SearchOutlined";
import StarBorder from "@mui/icons-material/StarBorder";
import Star from "@mui/icons-material/Star";
import { Button, Dialog, DialogActions, DialogContent, DialogTitle, TextField } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { apiRequest } from "../shared/api";
import { orderStatusMenu, sellerOrderStatusMenu, sellerOrderMatches, useSellerOrderList } from "../features/operations/order-status-menu";
import { Link, NavLink, useLocation } from "react-router-dom";

export type NavigationItem = { path: string; label: string; icon: ReactNode };
type Group = { heading: string; items: NavigationItem[] };

const financePaths = ["/finance-dashboard", "/seller-settlements", "/finance-settings", "/finance-report"] as const;

const adminGroups = [
  ["عملیات روزانه", ["/", "/orders", "/shipments", "/support-tickets", "/support", "/assignments"]],
  ["مالی", financePaths],
  ["فروش و محتوا", ["/products", "/categories", "/brands", "/attributes", "/warranties", "/product-reviews", "/product-questions", "/stores", "/vitrines", "/home-sections", "/home-section-layout", "/sales-methods", "/coupons", "/gold-pricing"]],
  ["پیکربندی و بررسی", ["/shipping", "/store-preparation", "/commerce-settings", "/users", "/roles", "/notifications", "/reports", "/home-cache"]],
] as const;
const sellerGroups = [
  ["کار روزانه", ["/", "/orders", "/shipments", "/products", "/products?tab=requests"]],
  ["مالی", ["/seller-settlements"]],
  ["مدیریت فروشگاه", ["/my-stores", "/store-preparation", "/gold-pricing", "/vitrines"]],
] as const;
const labels: Record<string, string> = {
  "/":"میز کار", "/commerce-settings":"تنظیمات خرید و سرویس‌ها", "/shipping":"حمل و پوشش",
  "/products":"کاتالوگ کالا", "/attributes":"ویژگی‌های کالا", "/support":"پرونده‌های پشتیبانی",
  "/finance":"عملیات مالی", "/wallet-operations":"واریز و برداشت کیف پول", "/pricing":"راهنمای کمیسیون",
};
const sellerLabels: Record<string, string> = {
  "/":"کارهای امروز", "/orders":"سفارش‌های فروشگاه", "/products":"قیمت و موجودی",
  "/products?tab=requests":"درخواست‌های من", "/my-stores":"تنظیم فروشگاه",
  "/store-preparation":"روزهای کاری و تعطیلی", "/vitrines":"ویترین فروشگاه", "/finance-report":"گردش مالی فروشگاه", "/seller-settlements":"مالی فروشگاه",
};
const keywords: Record<string, string> = {
  "/shipping":"پست تیپاکس پیک اسنپ کرایه پس‌کرایه هزینه ارسال تحویل حضوری",
  "/store-preparation":"وقفه ظرفیت تقویم تعطیلی مهلت زمان آماده‌سازی",
  "/commerce-settings":"زیبال دیجی‌پی ترب‌پی کربن درگاه پیامک otp بله جغرافیا کنترل فروش فوتر نقشه",
  "/orders":"خرید مشتری فروشنده پرداخت فاکتور مهلت تأمین",
  "/shipments":"کد رهگیری برچسب پستی ارسال بسته",
  "/products":"محصول عرضه قیمت موجودی کالا",
  "/warranties":"ضمانت گارانتی واقعی نهان نمایش",
  "/stores":"نماینده عضویت فروشگاه فروشنده مجوز فروش",
  "/users":"موبایل رمز عبور عضویت مشتری فروشگاه",
  "/finance":"استرداد مالی بازپرداخت تراکنش",
  "/seller-settlements":"بدهی طلب مانده موعد واریز تسویه پرداخت رسید فروشگاه",
  "/finance-settings":"کارمزد مالیات نرخ سهم کمیسیون فروشندگان درگاه حساب بانک دوره تسویه",
  "/finance-report":"مانده واریز تراکنش کمیسیون گردش مالی تسویه",
  "/finance-dashboard":"فروش درآمد سود زیان کسورات کارمزد هزینه عملیاتی",
  "/vitrines":"دامنه ساب‌دامین تم ویترین",
};

export function panelNavigation(items: NavigationItem[], seller: boolean): Group[] {
  const available = new Map(items.map(item => [item.path, item]));
  if (seller && available.has("/products")) available.set("/products?tab=requests", {
    ...available.get("/products")!, path: "/products?tab=requests",
  });
  const dictionary = seller ? sellerLabels : labels;
  return (seller ? sellerGroups : adminGroups).flatMap(([heading, paths]) => {
    const group = paths.flatMap(path => {
      const entry = available.get(path);
      return entry ? [{ ...entry, label: dictionary[path] ?? entry.label }] : [];
    });
    return group.length ? [{ heading, items: group }] : [];
  });
}

export function navigationPath(pathname: string, search: string, seller: boolean) {
  const root = "/" + (pathname.split("/")[1] ?? "");
  return seller && root === "/products" && new URLSearchParams(search).get("tab") === "requests"
    ? "/products?tab=requests"
    : root;
}

function readPins(key: string): string[] {
  try {
    const saved = JSON.parse(localStorage.getItem(key) ?? "[]") as unknown;
    return Array.isArray(saved) ? saved.filter((value): value is string => typeof value === "string") : [];
  } catch {
    return [];
  }
}

export function usePanelPins(key: string) {
  const [stored, setStored] = useState<{ key: string; items: string[] }>(() => ({ key, items: readPins(key) }));
  const items = stored.key === key ? stored.items : readPins(key);
  function toggle(path: string) {
    const next = items.includes(path) ? items.filter(item => item !== path) : [...items, path];
    try { localStorage.setItem(key, JSON.stringify(next)); } catch {}
    setStored({ key, items: next });
  }
  return { items, toggle };
}

const clusters = [
  ["میز کار", ["/"]],
  ["سفارش و ارسال", ["/orders", "/shipments"]],
  ["پشتیبانی و مرجوعی", ["/support-tickets", "/support", "/assignments"]],
  ["مالی", financePaths],
  ["کاتالوگ کالا", ["/products", "/categories", "/brands", "/attributes", "/warranties", "/product-reviews", "/product-questions"]],
  ["فروشگاه‌ها و دسترسی", ["/stores", "/users", "/roles"]],
  ["سایت و ویترین‌ها", ["/vitrines", "/home-sections", "/home-section-layout", "/home-cache"]],
  ["تخفیف و قیمت‌گذاری", ["/sales-methods", "/coupons", "/gold-pricing"]],
  ["حمل و پوشش", ["/shipping", "/store-preparation"]],
  ["تنظیمات و اتصال‌ها", ["/commerce-settings"]],
  ["گزارش‌ها و اعلان‌ها", ["/reports", "/notifications"]],
] as const;

export function workAreaFor(groups: Group[], current: string, pathname: string, seller: boolean) {
  if (pathname !== current || ["/","/products","/orders","/support-tickets","/commerce-settings"].includes(current)) return null;
  const allowed = new Map(groups.flatMap(group => group.items.map(item => [item.path,item] as const)));
  const area = seller
    ? current === "/shipments" ? ["سفارش و ارسال",["/orders","/shipments"]] as const
    : ["فروشگاه",["/my-stores","/store-preparation","/gold-pricing","/vitrines"]] as const
    : clusters.find(([,paths]) => paths.some(path => path === current));
  if (!area || !area[1].some(path=>path===current)) return null;
  const [label,paths] = area;
  return {label,items:paths.flatMap(path=>{
    const item = allowed.get(path);
    return item ? [{to:path,label:item.label,current:path===current}] : [];
  })};
}

export function PanelRail({ groups, pinned, current, seller, onNavigate, cases, token, ordersAllowed }: {
  groups: Group[]; pinned: string[]; current: string; seller: boolean; onNavigate: () => void; cases?: number;
  token: string; ordersAllowed: boolean;
}) {
  const [expansions, setExpansions] = useState<Record<string, boolean>>({});
  const allowed = groups.flatMap(group => group.items);
  const pinnedItems = allowed.filter(item => pinned.includes(item.path));
  const byPath = new Map(allowed.map(item => [item.path, item]));
  const location = useLocation();
  const orderSection = seller ? "/orders" : "سفارش و ارسال";
  const ordersExpanded = expansions[orderSection] ?? (current === "/orders" || current === "/shipments");
  const sellerOrders = useSellerOrderList(token, ordersAllowed && seller && ordersExpanded);
  const adminOrders = useQuery({ queryKey: ["order-workspace-counts", token],
    queryFn: () => apiRequest<{ status_counts: Record<string, number> }>("/backoffice/order-workspace?counts_only=true", token),
    enabled: ordersAllowed && !seller && ordersExpanded, staleTime: 15_000, refetchInterval: ordersExpanded ? 45_000 : false });
  const selectedOrderStatus = current === "/orders" ? new URLSearchParams(location.search).get(seller ? "status" : "fulfillment") : "";
  const sellerQueues = sellerOrderStatusMenu.map(status => ({
    ...status, count: sellerOrders.data?.filter(row => sellerOrderMatches(row, status)).length,
  })).filter(item => (item.count ?? 0) > 0);
  const adminQueues = orderStatusMenu.map(status => ({
    ...status, count: adminOrders.data ? adminOrders.data.status_counts?.[status.id] ?? 0 : undefined,
  }));
  const orderLinks = (seller ? sellerQueues : adminQueues).map(status => {
    const count = status.count;
    const active = selectedOrderStatus === status.id;
    return <Link key={status.id} to={"/orders?" + (seller ? "status=" : "fulfillment=") + status.id}
      className={active ? "active" : undefined} aria-current={active ? "page" : undefined} onClick={onNavigate}>
      <span>{status.name}</span>{count !== undefined && <b>{count.toLocaleString("fa-IR")}</b>}
    </Link>;
  });
  function navItem(item: NavigationItem, isPin = false) {
    return <Link key={item.path} to={item.path} className={!isPin && item.path === current && !(item.path === "/orders" && selectedOrderStatus) ? "active" : undefined}
      aria-current={!isPin && item.path === current && !(item.path === "/orders" && selectedOrderStatus) ? "page" : undefined} onClick={onNavigate}>
      {isPin ? <Star fontSize="small" /> : item.icon}<span>{item.label}</span>
      {item.path === "/support" && !!cases && <b>{cases.toLocaleString("fa-IR")}</b>}
    </Link>;
  }

  // Keep the existing permission-filtered destinations; collapse only the presentation.
  const navigation = seller ? groups.map(group => <section key={group.heading}>
    <h2>{group.heading}</h2>{group.items.map(item => item.path === "/orders" && ordersAllowed ? <div key={item.path} className="workspace-rail-cluster">
      <div className="workspace-rail-cluster-heading">
        {navItem(item)}
        <button type="button" aria-label="زیرمنوی سفارش‌ها" aria-expanded={ordersExpanded}
          onClick={() => setExpansions(previous => ({ ...previous, [orderSection]: !ordersExpanded }))}><ExpandMore fontSize="small" /></button>
      </div>
      {ordersExpanded && <div className="workspace-rail-children">
        {orderLinks.length ? orderLinks : <small className="workspace-rail-empty">{sellerOrders.isError ? "دریافت وضعیت سفارش‌ها انجام نشد." :
          sellerOrders.isPending ? "در حال دریافت…" : "سفارشی برای اقدام نیست."}</small>}
      </div>}
    </div> : navItem(item))}
  </section>) : [
    {title: "عملیات روزانه", entries: clusters.slice(0, 3)},
    {title: "مالی", entries: clusters.slice(3, 4)},
    {title: "فروش و محتوا", entries: clusters.slice(4, 8)},
    {title: "پیکربندی و بررسی", entries: clusters.slice(8)},
  ].filter(({entries}) => entries.some(([, paths]) => paths.some(path => byPath.has(path))))
  .map(({title: groupName, entries}) => <section key={groupName}>
    <h2>{groupName}</h2>
    {entries.flatMap(([title, paths]) => {
      const items = paths.flatMap(path => byPath.has(path) ? [byPath.get(path)!] : []);
      if (!items.length) return [];
      if (title === "مالی") return items.map(item => navItem(item));
      const [primary, ...secondary] = items;
      const activeChild = secondary.some(item => item.path === current);
      const showOrderStatuses = title === orderSection && primary.path === "/orders" && ordersAllowed;
      const expanded = showOrderStatuses ? ordersExpanded : expansions[title] ?? activeChild;
      const hasChildren = showOrderStatuses || secondary.length > 0;
      return [<div key={title} className="workspace-rail-cluster">
        <div className="workspace-rail-cluster-heading">
          {navItem({ ...primary, label: title })}
          {hasChildren && <button type="button" aria-label={"زیرمنوی " + title} aria-expanded={expanded}
            onClick={() => setExpansions(previous => ({ ...previous, [title]: !expanded }))}>
            <ExpandMore fontSize="small"/>
          </button>}
        </div>
        {hasChildren && expanded && <div className="workspace-rail-children">{showOrderStatuses && orderLinks}{secondary.map(item => navItem(item))}</div>}
      </div>];
    })}
  </section>);
  return <nav className="workspace-rail-nav" aria-label="منوی پنل">
    {pinnedItems.length > 0 && <section><h2>سنجاق‌شده</h2>{pinnedItems.map(item => navItem(item, true))}</section>}
    {navigation}
  </nav>;
}

const fold = (text: string) => text.replace(/[يى]/g,"ی").replace(/ك/g,"ک").replace(/\u200c/g," ").toLowerCase().trim();

export function PanelFind({ groups, current, pinned, onPin }: {
  groups: Group[]; current: string; pinned: boolean; onPin: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [term, setTerm] = useState("");
  useEffect(() => {
    const focusSearch = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k") {
        event.preventDefault();
        setOpen(true);
      }
    };
    window.addEventListener("keydown", focusSearch);
    return () => window.removeEventListener("keydown", focusSearch);
  }, []);
  const words = fold(term).split(/\s+/).filter(Boolean);
  const destinations = groups.flatMap(group => group.items.map(item => ({ ...item, group: group.heading })));
  const settings = destinations.find(item => item.path === "/commerce-settings");
  const topics = settings ? [
    { ...settings, path: "/commerce-settings?tab=payment", label: "درگاه و مقصد وجه · زیبال، دیجی‌پی، ترب‌پی و کربن" },
    { ...settings, path: "/commerce-settings?tab=integrations", label: "سرویس‌ها · بله و پیامک" },
    { ...settings, path: "/commerce-settings?tab=sales-control", label: "کنترل فروش · ثبت سفارش" },
    { ...settings, path: "/commerce-settings?tab=geography", label: "استان‌ها و شهرها · جغرافیا" },
    { ...settings, path: "/commerce-settings?tab=business", label: "اطلاعات چریوا · فوتر و پشتیبانی" },
  ] : [];
  const key = term.trim().replace(/[۰-۹٠-٩]/g,d=>String(d.charCodeAt(0)-(d>="۰"?1776:1632))).replace(/^#\s*/,"");
  const direct = destinations.flatMap(item=>{
    if(item.path==="/orders" && /^\d{3,}$/.test(key))return [{...item,path:"/orders?q="+encodeURIComponent(key),label:"جست‌وجوی سفارش "+key}];
    if(item.path==="/products" && /^chr[- ]?\d+$/i.test(key))return [{...item,path:"/products?q="+encodeURIComponent(key.toLowerCase().replace(/^chr[- ]?/,"chr-")),label:"جست‌وجوی کالا "+key}];
    return [];
  });
  const results = [...direct,...[...topics, ...destinations].filter(item =>
    words.every(word => fold(item.label + " " + (keywords[item.path] ?? "")).includes(word)))];
  const canPin = groups.some(group => group.items.some(item => item.path === current));
  const pinLabel = pinned ? "برداشتن سنجاق صفحه" : "سنجاق کردن صفحه";
  return <>
    <button className="panel-utility panel-find" type="button" onClick={() => setOpen(true)} aria-label="جست‌وجو در منو">
      <SearchOutlined fontSize="small" /><span>جست‌وجو در منو</span><kbd>Ctrl K</kbd>
    </button>
    {canPin && <button className="panel-utility" type="button" aria-label={pinLabel} title={pinLabel} aria-pressed={pinned} onClick={onPin}>
      {pinned ? <Star fontSize="small" /> : <StarBorder fontSize="small" />}
    </button>}
    {open && <Dialog open fullWidth maxWidth="sm" onClose={() => setOpen(false)}>
      <DialogTitle>پیدا کردن صفحه یا کار</DialogTitle>
      <DialogContent>
        <TextField autoFocus label="جست‌وجو در منو" placeholder="مثلاً تیپاکس، گارانتی یا درگاه" value={term} onChange={(event) => setTerm(event.target.value)} />
        <div className="panel-search-results" aria-live="polite">
          {results.length ? results.map(item => <Link key={item.path} to={item.path} onClick={() => setOpen(false)}>
            {item.icon}<span>{item.label}<small>{item.group}</small></span>
          </Link>) : <p>صفحه‌ای پیدا نشد. نام کوتاه‌تر یا نام خود کار را جست‌وجو کنید.</p>}
        </div>
      </DialogContent>
      <DialogActions><Button onClick={() => setOpen(false)}>بستن</Button></DialogActions>
    </Dialog>}
  </>;
}

export function PanelMobileNav({ groups, seller, current }: {groups: Group[]; seller: boolean; current: string}) {
  const paths = seller ? ["/", "/orders", "/products", "/my-stores"] : ["/", "/orders", "/products", "/commerce-settings"];
  const allowed = groups.flatMap(group => group.items);
  return <nav className="panel-mobile-nav" aria-label="میان‌برهای پنل">
    {paths.flatMap(path => {
      const entry = allowed.find(item => item.path === path);
      return entry ? [<NavLink key={path} to={path} end aria-current={path === current ? "page" : undefined}>
        {entry.icon}<span>{entry.label}</span>
      </NavLink>] : [];
    })}
  </nav>;
}
