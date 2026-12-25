import { Button } from "@mui/material";
import { Link } from "react-router-dom";
import {
  Add,
  HelpOutline,
  Inventory2Outlined,
  LocalShippingOutlined,
  ReceiptLongOutlined,
  ScheduleOutlined,
  SettingsOutlined,
  StorefrontOutlined,
  SupportAgentOutlined,
  WebAssetOutlined,
} from "@mui/icons-material";
import { useWorkspace } from "../../shared/workspace";
import { DataTable, PageHeader, Status } from "../../shared/components";
import { WorkQueue, WorkQueueRow } from "../../shared/workspace-layout";
import { money, number, date, recordNumber } from "../../shared/format";
import type { Order, Store } from "../../shared/types";
import type { ReactNode } from "react";

type DashboardTask = {
  title: string;
  description: string;
  action: string;
  to: string;
  icon: ReactNode;
  primary?: boolean;
};

function orderURL(order: Order, seller: boolean) {
  return "/orders/" + encodeURIComponent(seller ? order.id : order.purchase_id || order.id);
}

function DashboardQueue({ title, tasks, empty }: { title: string; tasks: DashboardTask[]; empty?: string }) {
  return <WorkQueue title={title}
    navigation={<div className="dashboard-queue-heading"><h2>{title}</h2></div>}
    empty={tasks.length ? undefined : empty}>
    {tasks.map(task => <WorkQueueRow key={task.title} icon={task.icon} title={task.title} description={task.description}
      action={task.to.startsWith("/guides/")
        ? <Button component="a" href={task.to} variant="outlined" size="small">{task.action}</Button>
        : <Button component={Link} to={task.to} variant={task.primary ? "contained" : "outlined"} size="small">{task.action}</Button>}/>)}
  </WorkQueue>;
}

function DashboardMetrics({ metrics }: { metrics: (Pick<DashboardTask, "title" | "description" | "icon" | "to"> & { value: number })[] }) {
  return <div className="work-metrics" aria-label="خلاصهٔ فعالیت‌ها">
    {metrics.map(metric => <Link className="work-metric" key={metric.title} to={metric.to}>
      <span><strong>{number(metric.value)}</strong><span className="work-metric-caption">{metric.title}<small>{metric.description}</small></span></span>
      <i aria-hidden>{metric.icon}</i>
    </Link>)}
  </div>;
}

function RecentOrders({ orders, stores }: { orders: Order[]; stores?: Store[] }) {
  const { state, surface } = useWorkspace();
  const recent = [...orders].sort((a, b) => b.created_at.localeCompare(a.created_at)).slice(0, 5);
  return <details className="work-queue dashboard-secondary">
    <summary>آخرین سفارش‌ها</summary>
    <DataTable rows={recent} searchable={false} showExport={false}
      empty="هنوز سفارشی برای نمایش وجود ندارد."
      mobileRow={row => <><h3>سفارش {row.purchase_number ?? recordNumber(state, "order", row.id)}</h3>
        <Status value={row.status}/><Link to={orderURL(row, surface === "seller")}>جزئیات سفارش</Link></>}
      columns={[
        { title: "سفارش", render: row => <Link to={orderURL(row, surface === "seller")}>{row.purchase_number ?? recordNumber(state, "order", row.id)}</Link> },
        ...(stores ? [{ title: "فروشگاه", render: (row: Order) => row.store_display_name || stores.find(store => store.id === row.store_id)?.name || "—" }] : []),
        { title: "مبلغ", render: row => money(row.items.reduce((sum, item) => sum + item.unit_price * item.quantity, 0)) },
        { title: "وضعیت", render: row => <Status value={row.status} /> },
      ]}/>
  </details>;
}

export function DashboardPage() {
  const { role, state } = useWorkspace();
  const orders = state.orders ?? [];
  const stores = state.stores ?? [];
  const cases = (state.cases ?? []).filter(item => item.status !== "closed");
  const pendingProducts = (state.products ?? []).filter(product => product.status === "pending");
  const awaitingSupply = orders.filter(order => order.status === "awaiting-supply");
  const failedNotifications = (state.notifications ?? []).filter(item => item.status !== "success");
  const supply = {
    title: "در انتظار تأمین", description: "سفارش‌ها", icon: <ScheduleOutlined/>, to: "/orders?tab=supply",
  };
  const support = {
    title: "پرونده‌های باز", description: "پشتیبانی و مرجوعی", icon: <SupportAgentOutlined/>, to: "/support",
  };
  const catalog = {
    title: "محصول در انتظار بررسی", description: "کاتالوگ کالا", icon: <Inventory2Outlined/>, to: "/products?view=review",
  };
  const tasks: DashboardTask[] = [
    ...(awaitingSupply.length ? [{ ...supply, title: number(awaitingSupply.length) + " سفارش در انتظار تأمین", action: "بررسی مهلت تأمین", primary: true }] : []),
    ...(cases.length ? [{ ...support, title: number(cases.length) + " پروندهٔ پشتیبانی باز", action: "باز کردن صف رسیدگی" }] : []),
    ...(pendingProducts.length ? [{ ...catalog, title: number(pendingProducts.length) + " کالا در انتظار بررسی", action: "بررسی کالاها" }] : []),
    ...(failedNotifications.length ? [{ title: number(failedNotifications.length) + " اعلان نیازمند بررسی",
      description: "مشاهدهٔ تلاش‌ها و وضعیت ارسال", action: "باز کردن اعلان‌ها", to: "/notifications", icon: <ReceiptLongOutlined/> }] : []),
  ];
  return <>
    <PageHeader title="میز کار ادمین" description="کارهای نیازمند رسیدگی را ببینید و به مرحلهٔ مربوط بروید."
      action={<div className="work-row-actions">
        <Button component={Link} to="/orders" variant="outlined">همهٔ سفارش‌ها</Button>
        <Button component={Link} to="/stores" variant="contained">مدیریت فروشگاه‌ها</Button>
      </div>}/>
    <DashboardMetrics metrics={[
      { ...supply, value: awaitingSupply.length },
      { ...support, value: cases.length },
      { ...catalog, value: pendingProducts.length },
    ]}/>
    <div className="dashboard-work-queues">
      <DashboardQueue title="نیاز به اقدام" tasks={tasks} empty="فعلاً کاری در این صف نیست."/>
      <DashboardQueue title="دسترسی سریع" tasks={[
        { title: "کاتالوگ کالا", description: "کالا، دسته، برند، ویژگی و گارانتی", action: "باز کردن", to: "/products", icon: <Inventory2Outlined/> },
        ...(role === "super-admin" ? [{ title: "پوشش موجودی", description: "کالاهای قابل خرید به تفکیک دسته و فروشگاه", action: "مشاهدهٔ پوشش", to: "/reports?view=availability", icon: <StorefrontOutlined/> }] : []),
        { title: "تیکت‌های مشتریان", description: "پرسش عمومی و پیگیری سفارش", action: "باز کردن", to: "/support-tickets", icon: <SupportAgentOutlined/> },
        { title: "حمل و پوشش", description: "روش ارسال، فروشگاه و ظرفیت", action: "باز کردن", to: "/shipping", icon: <LocalShippingOutlined/> },
        { title: "تنظیمات و اتصال‌ها", description: "درگاه، اعلان و کنترل فروش", action: "باز کردن", to: "/commerce-settings", icon: <SettingsOutlined/> },
      ]}/>
    </div>
    <RecentOrders orders={orders} stores={stores}/>
    <details className="work-queue dashboard-secondary">
      <summary>فعالیت‌های اخیر</summary>
      <DataTable rows={[...(state.audit ?? [])].reverse().slice(0, 5)}
        searchable={false} showExport={false} empty="هنوز فعالیتی ثبت نشده است."
        actions={<Button component={Link} to="/reports" variant="outlined" size="small">گزارش فعالیت</Button>}
        columns={[
          { title: "نوع عملیات", render: row => row.action },
          { title: "عامل", render: row => state.users?.find(user => user.id === row.actor)?.name ?? recordNumber(state, "user", row.actor) },
          { title: "دلیل", render: row => row.reason || "—" },
          { title: "زمان", render: row => date(row.at) },
        ]}/>
    </details>
  </>;
}

export function SellerDashboardPage({ canManageVitrine }: { canManageVitrine: boolean }) {
  const { state } = useWorkspace();
  const orders = state.orders ?? [];
  const openOrders = orders.filter(order => !["completed", "cancelled", "delivered"].includes(order.status));
  const offers = state.offers ?? [];
  const lowStock = offers.filter(offer => offer.stock - offer.reserved <= 0);
  const review = (state.products ?? []).filter(product => product.request_store_id && product.status === "pending");
  const catalogURL = "/products?tab=catalog";
  const requestURL = "/products?tab=requests";
  const stockURL = "/products?tab=offers&stock=empty";
  const guideURL = "/guides/seller-guide.html";
  const start = { title: "ثبت قیمت کالا", description: "کالا و تنوع را پیدا کنید و قیمت و تعداد را وارد کنید.", action: "شروع",
    to: catalogURL, icon: <Add/> };
  const tasks: DashboardTask[] = [
    ...openOrders.slice(0, 3).map((order, index) => ({
      title: "سفارش " + (order.purchase_number ?? recordNumber(state, "order", order.id)),
      description: "وضعیت سفارش و اقدام بعدی را در پرونده بررسی کنید.",
      action: "باز کردن سفارش", to: orderURL(order, true), icon: <ScheduleOutlined/>, primary: index === 0,
    })),
    ...(lowStock.length ? [{ title: number(lowStock.length) + " عرضهٔ بدون موجودی آزاد", description: "تعداد قابل فروش کالا را به‌روز کنید.",
      action: "بررسی موجودی", to: stockURL, icon: <Inventory2Outlined/> }] : []),
  ];
  return <>
    <PageHeader title="کارهای امروز" description="سفارش، ارسال، قیمت و موجودی فروشگاه را پیگیری کنید."
      action={<div className="work-row-actions">
        <Button component="a" href={guideURL} variant="outlined">راهنمای فروشنده</Button>
        <Button component={Link} to={catalogURL} variant="contained">ثبت قیمت کالا</Button>
      </div>} />
    {!offers.length && <section className="seller-start-card" aria-label="شروع کار فروشنده">
      <div><h2>اولین کالایتان را برای فروش آماده کنید</h2><p>برای شروع، کالا و تنوع آن را از کاتالوگ انتخاب کنید.</p>
        <Button component={Link} to={catalogURL} variant="contained">ثبت قیمت اولین کالا</Button></div>
      <ol><li>کالا و رنگ یا گارانتی را انتخاب کنید.</li><li>قیمت واحد و تعداد را وارد کنید.</li><li>خلاصه را مرور و ثبت را تأیید کنید.</li></ol>
    </section>}
    <DashboardMetrics metrics={[
      { title: "سفارش باز", description: "بررسی تأمین و ارسال", to: "/orders?status=work", value: openOrders.length, icon: <ScheduleOutlined/> },
      { title: "عرضهٔ بدون موجودی آزاد", description: "قیمت و موجودی", to: stockURL, value: lowStock.length, icon: <Inventory2Outlined/> },
      { title: "درخواست در حال بررسی", description: "کالا و تنوع", to: requestURL, value: review.length, icon: <SupportAgentOutlined/> },
    ]}/>
    <div className="dashboard-work-queues">
      <DashboardQueue title="اول این کارها" tasks={tasks} empty="سفارش باز یا عرضهٔ نیازمند موجودی ندارید."/>
      <DashboardQueue title="شروع و پیگیری" tasks={[
        start,
        { title: "درخواست‌های من", description: "درخواست کالا یا تنوع و نتیجهٔ بررسی", action: "مشاهده", to: requestURL, icon: <SupportAgentOutlined/> },
        { title: "ثبت ارسال", description: "مرسوله‌ها، برچسب و کد رهگیری", action: "باز کردن", to: "/shipments", icon: <LocalShippingOutlined/> },
        { title: "تنظیم ارسال فروشگاه", description: "روش ارسال، تقویم و تعطیلی", action: "مدیریت", to: "/my-stores", icon: <StorefrontOutlined/> },
        ...(canManageVitrine ? [{ title: "ویترین فروشگاه", description: "ظاهر و محتوای سایت فروشگاه", action: "مدیریت", to: "/vitrines", icon: <WebAssetOutlined/> }] : []),
        { title: "راهنمای تصویری", description: "ثبت قیمت، تأمین و ارسال", action: "راهنما", to: guideURL, icon: <HelpOutline/> },
      ]}/>
    </div>
    <RecentOrders orders={orders}/>
  </>;
}
