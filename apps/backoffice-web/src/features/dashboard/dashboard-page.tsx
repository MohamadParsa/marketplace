import { Link } from "react-router-dom";
import {
  ArrowBack,
  Storefront,
  Inventory2,
  ReceiptLong,
  SupportAgent,
} from "@mui/icons-material";
import { useWorkspace } from "../../shared/workspace";
import { DataTable, PageHeader, Status } from "../../shared/components";
import { money, number, date, recordNumber } from "../../shared/format";
export function DashboardPage() {
  const { state } = useWorkspace();
  const orders = state.orders ?? [];
  const stores = state.stores ?? [];
  const cases = state.cases ?? [];
  const cards = [
    {
      label: "فروشگاه‌های فعال",
      value: stores.filter((s) => s.active).length,
      icon: <Storefront />,
      note: "از " + number(stores.length) + " فروشگاه",
      link: "/stores",
    },
    {
      label: "محصول در انتظار بررسی",
      value: (state.products ?? []).filter((p) => p.status === "pending")
        .length,
      icon: <Inventory2 />,
      note: "آماده بررسی محتوا",
      link: "/products?view=review",
    },
    {
      label: "سفارش‌های در جریان",
      value: orders.filter((o) => o.status !== "delivered").length,
      icon: <ReceiptLong />,
      note: "نیازمند پیگیری عملیات",
      link: "/orders",
    },
    {
      label: "پرونده‌های باز",
      value: cases.filter((c) => c.status !== "closed").length,
      icon: <SupportAgent />,
      note: "در صف رسیدگی پشتیبانی",
      link: "/support",
    },
  ];
  return (
    <>
      <PageHeader
        title="نمای کلی بازارگاه"
        description="وضعیت امروز، کارهای در انتظار و آخرین فعالیت‌های مجموعه"
        action={<span className="today">{date(new Date().toISOString())}</span>}
      />
      <section className="panel attention" aria-label="نیاز به اقدام">
        <h2>نیاز به اقدام</h2>
        <Link to="/orders?fulfillment=awaiting-supply"><div>سفارش‌های نیازمند تأمین<small>بررسی وضعیت آماده‌سازی</small></div><ArrowBack fontSize="small" /></Link>
        <Link to="/products?view=review"><div>صف بررسی محصولات<small>قیمت، محتوا و تنوع</small></div><ArrowBack fontSize="small" /></Link>
        <Link to="/support-tickets"><div>تیکت‌های مشتریان<small>پرسش و پیگیری سفارش</small></div><ArrowBack fontSize="small" /></Link>
      </section>
      <div className="metric-grid">
        {cards.map((card) => (
          <Link className="metric" key={card.label} to={card.link}>
            <div className="metric-top">
              <span>{card.label}</span>
              <i>{card.icon}</i>
            </div>
            <strong>{number(card.value)}</strong>
            <div className="metric-note">
              {card.note}
              <ArrowBack fontSize="small" />
            </div>
          </Link>
        ))}
      </div>
      <div className="dashboard-grid">
        <section className="panel">
          <div className="section-heading">
            <div>
              <h2>آخرین سفارش‌ها</h2>
              <p>خریدهای چندفروشگاهی، با وضعیت مستقل هر سفارش</p>
            </div>
            <Link to="/orders">مشاهده همه ←</Link>
          </div>
          <DataTable
            rows={orders}
            columns={[
              {
                title: "سفارش",
                render: (o) => <Link to={"/orders/" + o.id}>{o.purchase_number ?? recordNumber(state, "order", o.id)}</Link>,
              },
              {
                title: "فروشگاه",
                render: (o) => stores.find((s) => s.id === o.store_id)?.name,
              },
              {
                title: "مبلغ",
                render: (o) =>
                  money(
                    o.items.reduce(
                      (sum, i) => sum + i.quantity * i.unit_price,
                      0,
                    ),
                  ),
              },
              { title: "وضعیت", render: (o) => <Status value={o.status} /> },
            ]}
          />
        </section>
        <section className="panel attention">
          <span className="overline">نیازمند توجه شما</span>
          <h2>صف کارهای امروز</h2>
          <Link to="/support">
            <span className="queue-number">{number(cases.length)}</span>
            <div>
              پرونده پشتیبانی<small>عدم تأمین و کسری بسته</small>
            </div>
            <ArrowBack fontSize="small" />
          </Link>
          <Link to="/products?view=review">
            <span className="queue-number">
              {number(
                (state.products ?? []).filter((p) => p.status === "pending")
                  .length,
              )}
            </span>
            <div>
              بررسی محتوای محصول<small>در انتظار تصمیم بک‌آفیس</small>
            </div>
            <ArrowBack fontSize="small" />
          </Link>
          <Link to="/notifications">
            <span className="queue-number">
              {number(
                (state.notifications ?? []).filter(
                  (n) => n.status !== "success",
                ).length,
              )}
            </span>
            <div>
              اعلان ارسال‌نشده<small>بازبینی و تلاش مجدد</small>
            </div>
            <ArrowBack fontSize="small" />
          </Link>
        </section>
      </div>
      <section className="panel">
        <div className="section-heading">
          <div>
            <h2>فعالیت‌های اخیر</h2>
            <p>تغییرات ثبت‌شده در همین محیط</p>
          </div>
          <Link to="/reports">گزارش فعالیت ←</Link>
        </div>
        <DataTable
          rows={[...(state.audit ?? [])].reverse().slice(0, 5)}
          empty="هنوز فعالیتی ثبت نشده؛ اولین عملیات شما اینجا نمایش داده می‌شود."
          columns={[
            { title: "نوع عملیات", render: (a) => a.action },
            { title: "عامل", render: (a) => state.users?.find(u => u.id === a.actor)?.name ?? recordNumber(state, "user", a.actor) },
            { title: "دلیل", render: (a) => a.reason || "—" },
            { title: "زمان", render: (a) => date(a.at) },
          ]}
        />
      </section>
    </>
  );
}


export function SellerDashboardPage({canManageVitrine}: {canManageVitrine: boolean}) {
  const {state} = useWorkspace();
  const openOrders = (state.orders ?? []).filter(order=>!["completed","cancelled","delivered"].includes(order.status));
  const offers = state.offers ?? [];
  const lowStock = offers.filter(offer=>offer.stock - offer.reserved <= 0);
  const pendingRequests = (state.products ?? []).filter(product=>product.request_store_id && product.status==="pending");
  const latest = [...(state.orders ?? [])].sort((a,b)=>b.created_at.localeCompare(a.created_at)).slice(0,5);
  return <>
    <PageHeader title="خانهٔ فروشنده" description="سفارش‌های باز، موجودی و درخواست‌های فروشگاه در یک نگاه" />
    <div className="metric-grid">
      <Link className="metric" to="/orders?status=work"><span>سفارش‌های باز</span><strong>{number(openOrders.length)}</strong><small>مشاهدهٔ سفارش‌ها</small></Link>
      <Link className="metric" to="/products?tab=offers&stock=empty"><span>عرضه‌های بدون موجودی آزاد</span><strong>{number(lowStock.length)}</strong><small>بررسی قیمت و موجودی</small></Link>
      <Link className="metric" to="/products?tab=requests"><span>درخواست‌های در انتظار بررسی</span><strong>{number(pendingRequests.length)}</strong><small>پیگیری درخواست محصول</small></Link>
    </div>
    <section className="panel">
      <div className="section-heading"><h2>شروع کار و اقدام‌های روزانه</h2></div>
      <div className="workspace-task-links">
        <Link to="/products?tab=catalog">پیداکردن محصول در کاتالوگ مجاز</Link>
        <Link to="/products?tab=requests">درخواست محصول جدید</Link>
        <Link to="/shipments">آماده‌سازی و پیگیری مرسوله</Link>
        <Link to="/my-stores">تنظیم ارسال و تقویم فروشگاه</Link>
        {canManageVitrine && <Link to="/vitrines">مدیریت ویترین فروشگاه</Link>}
        <a href="/guides/seller-guide.html">راهنمای قدم‌به‌قدم فروشنده</a>
      </div>
    </section>
    <section className="panel">
      <div className="section-heading"><h2>آخرین سفارش‌ها</h2><Link to="/orders">همهٔ سفارش‌ها</Link></div>
      <DataTable rows={latest} searchable={false} showExport={false} empty="هنوز سفارشی برای فروشگاه شما ثبت نشده است."
        mobileRow={row=><><h3>سفارش {row.purchase_number ?? recordNumber(state,"order",row.id)}</h3><Status value={row.status}/>
          <Link to={"/orders/"+encodeURIComponent(row.id)}>مشاهده و عملیات سفارش</Link></>}
        columns={[
          {title:"شماره سفارش",render:row=><Link to={"/orders/"+encodeURIComponent(row.id)}>{row.purchase_number ?? recordNumber(state,"order",row.id)}</Link>},
          {title:"وضعیت",render:row=><Status value={row.status}/>},
          {title:"مبلغ",render:row=>money(row.items.reduce((sum,item)=>sum+item.unit_price*item.quantity,0))},
        ]}/>
    </section>
  </>;
}
