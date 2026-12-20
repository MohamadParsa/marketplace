import { useState } from "react";
import { AccountBalanceWalletOutlined, BarChartOutlined, PaymentsOutlined } from "@mui/icons-material";
import { Alert, Button, LinearProgress } from "@mui/material";
import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { addISODays, validISODate } from "../../../../../packages/date-controls/calendar";
import { PersianDateField } from "../../../../../packages/date-controls/persian-date-field";
import { apiRequest } from "../../shared/api";
import { PageHeader, WorkMetrics } from "../../shared/components";
import { dateTime, money, number } from "../../shared/format";
import { useWorkspace } from "../../shared/workspace";
import { localStart, tehranToday } from "./finance-form";

type SalesDay = { date: string; orders: number; net_sales: number };

type FinanceDashboard = {
  generated_at: string;
  orders: number;
  sales: number;
  refunds: number;
  net_sales: number;
  delivery_collections: number;
  marketplace_discounts: number;
  seller_share: number;
  seller_commission: number;
  seller_refund_payments: number;
  other_income: number;
  site_income: number;
  gateway_reported_fee: number;
  gateway_estimated_fee: number;
  financing_fee: number;
  gateway_other_deduction: number;
  internal_commission: number;
  replacement_cost: number;
  fulfillment_expense: number;
  operating_expense: number;
  tax_expense: number;
  deductions: number;
  operating_profit: number;
  incomplete_orders: number;
  unpriced_gateway_payments: number;
  estimated_gateway_payments: number;
  commission_exceptions: number;
  unclassified_book_entries: number;
  classified_book_entries: number;
  days: SalesDay[];
};

const todayRange = () => {
  const to = tehranToday();
  return { from: addISODays(to, -29), to };
};

const persianDay = new Intl.DateTimeFormat("fa-IR-u-ca-persian", {
  timeZone: "Asia/Tehran", month: "short", day: "numeric",
});
function dayLabel(day: string) {
  return persianDay.format(new Date(day + "T12:00:00+03:30"));
}

function DashboardBreakdown({ title, lines, total }: {
  title: string;
  lines: [label: string, value: number][];
  total: [label: string, value: number];
}) {
  return <section className="work-queue finance-dashboard-breakdown">
    <h2>{title}</h2>
    <dl>{lines.map(([label, amount]) => <div key={label}>
      <dt>{label}</dt><dd>{money(amount)}</dd>
    </div>)}
      <div className="finance-dashboard-total"><dt>{total[0]}</dt><dd>{money(total[1])}</dd></div>
    </dl>
  </section>;
}

function SalesTrend({ days }: { days: SalesDay[] }) {
  const step = days.length > 100 ? 14 : days.length > 37 ? 7 : 1;
  const buckets = [];
  for (let index = 0; index < days.length; index += step) {
    const group = days.slice(index, index + step);
    const start = dayLabel(group[0].date);
    const label = group.length === 1 ? start : start + " تا " + dayLabel(group[group.length - 1].date);
    buckets.push({
      key: group[0].date, label,
      sales: group.reduce((sum, day) => sum + day.net_sales, 0),
      orders: group.reduce((sum, day) => sum + day.orders, 0),
    });
  }
  const maximum = Math.max(1, ...buckets.map(bucket => bucket.sales));
  return <section className="work-queue finance-dashboard-trend">
    <h2>روند فروش خالص</h2>
    <div className="finance-dashboard-chart" aria-hidden="true">
      {buckets.map(bucket => <div key={bucket.key} title={bucket.label + " · " + money(bucket.sales)}>
        <span style={{ height: Math.max(bucket.sales ? 3 : 1, bucket.sales / maximum * 100) + "%" }} />
      </div>)}
    </div>
    <div className="finance-dashboard-axis" aria-hidden="true">
      <span>{dayLabel(days[0].date)}</span><span>{dayLabel(days[days.length - 1].date)}</span>
    </div>
    <details>
      <summary>جدول فروش در بازه</summary>
      <table><thead><tr><th>تاریخ</th><th>سفارش قطعی</th><th>فروش خالص</th></tr></thead>
        <tbody>{buckets.map(bucket => <tr key={bucket.key}>
          <th scope="row">{bucket.label}</th><td>{number(bucket.orders)}</td><td>{money(bucket.sales)}</td>
        </tr>)}</tbody>
      </table>
    </details>
  </section>;
}

export function FinanceDashboardPage() {
  const { authToken } = useWorkspace();
  const [draft, setDraft] = useState(todayRange);
  const [range, setRange] = useState(draft);
  const hasDates = validISODate(draft.from) && validISODate(draft.to);
  const validRange = hasDates && draft.from <= draft.to && draft.to <= addISODays(draft.from, 365);
  const query = useQuery({
    queryKey: ["finance-dashboard", authToken, range],
    queryFn: () => {
      const params = new URLSearchParams({ from: localStart(range.from)!, to: localStart(addISODays(range.to, 1))! });
      return apiRequest<FinanceDashboard>("/backoffice/finance/dashboard?" + params, authToken);
    },
    staleTime: 30_000,
  });
  const result = query.data;
  const warnings = result ? [
    result.incomplete_orders > 0 && number(result.incomplete_orders) + " سفارش با اطلاعات ناقصِ قیمت یا اقلام",
    result.unpriced_gateway_payments > 0 && number(result.unpriced_gateway_payments) + " پرداخت بدون کارمزد قابل محاسبه",
    result.estimated_gateway_payments > 0 && number(result.estimated_gateway_payments) + " پرداخت با بخشی از کسورات برآوردی",
    result.commission_exceptions > 0 && number(result.commission_exceptions) + " محاسبهٔ کمیسیون نیازمند بررسی",
    result.unclassified_book_entries > 0 && number(result.unclassified_book_entries) + " سند ورود یا خروج وجه با نوع مالی نامشخص",
  ].filter(Boolean) : [];

  return <div className="finance-dashboard">
    <PageHeader title="داشبورد مالی" description="فروش قطعی، درآمد چریوا و سود عملیاتی بر اساس ثبت‌های مالی" />
    <form className="work-queue work-filter-bar finance-dashboard-filters" onSubmit={event => {
      event.preventDefault();
      if (validRange) {
        if (range.from === draft.from && range.to === draft.to) void query.refetch();
        else setRange(draft);
      }
    }}>
      <PersianDateField label="از تاریخ" value={draft.from} onChange={from => setDraft(current => ({ ...current, from }))} required />
      <PersianDateField label="تا تاریخ" value={draft.to} onChange={to => setDraft(current => ({ ...current, to }))} required />
      <Button type="submit" variant="contained" disabled={!validRange || query.isFetching}>اعمال بازه</Button>
      <Button type="button" onClick={() => { const next = todayRange(); setDraft(next); setRange(next); }}>۳۰ روز اخیر</Button>
      {!validRange && <p role="status">هر دو تاریخ را در یک بازهٔ حداکثر ۳۶۶ روزه انتخاب کنید.</p>}
    </form>
    {query.isFetching && <LinearProgress aria-label="دریافت داشبورد مالی" />}
    {query.isError && <Alert severity="error" action={<Button onClick={() => void query.refetch()}>تلاش مجدد</Button>}>دریافت داشبورد مالی انجام نشد.</Alert>}
    {result && <>
      <WorkMetrics label="شاخص‌های مالی" items={[
        { title: "فروش خالص", value: money(result.net_sales), note: number(result.orders) + " سفارش قطعی", icon: <BarChartOutlined /> },
        { title: "درآمد چریوا", value: money(result.site_income), icon: <PaymentsOutlined /> },
        { title: "سود عملیاتی ثبت‌شده", value: money(result.operating_profit), icon: <AccountBalanceWalletOutlined /> },
      ]} />
      {warnings.length > 0 && <Alert severity="warning">جمع‌ها بر اساس داده‌های در دسترس‌اند. {warnings.join("، ")}.</Alert>}
      <div className="finance-dashboard-breakdowns">
        <DashboardBreakdown title="از فروش تا درآمد چریوا" lines={[
          ["فروش قطعی پیش از استرداد", result.sales],
          ["کسر استرداد ثبت‌شدهٔ سفارش", -result.refunds],
          ["کسر وجه خالص ارسال و بسته‌بندی", -result.delivery_collections],
          ["کسر سهم اقلام فروشندگان", -result.seller_share],
          ["کمیسیون خالص فروشندگان", result.seller_commission],
          ["بازپرداخت مستقیم فروشندگان به مشتری", result.seller_refund_payments],
          ["سایر درآمدهای ثبت‌شده", result.other_income],
        ]} total={["درآمد چریوا", result.site_income]} />
        <DashboardBreakdown title="کسورات سایت" lines={[
          ["کارمزد درگاه و شبکه طبق صورت‌حساب", result.gateway_reported_fee],
          ["کارمزد برآوردی درگاه", result.gateway_estimated_fee],
          ["هزینهٔ تأمین مالی طبق قرارداد", result.financing_fee],
          ["سایر کسورات قرارداد درگاه", result.gateway_other_deduction],
          ["پورسانت داخلی پس از تعدیل", result.internal_commission],
          ["بهای تأمین جایگزین", result.replacement_cost],
          ["هزینهٔ پرداختی ارسال و بسته‌بندی", result.fulfillment_expense],
          ["سایر هزینه‌های عملیاتی", result.operating_expense],
          ["مالیات ثبت‌شده", result.tax_expense],
        ]} total={["جمع کسورات", result.deductions]} />
      </div>
      {!result.orders && <Alert severity="info">در تاریخ انتخاب‌شده سفارش قطعی ثبت نشده است.</Alert>}
      {result.orders > 0 && !!result.days.length && <SalesTrend days={result.days} />}
      <section className="work-queue finance-dashboard-notes">
        <h2>مبنای محاسبه</h2>
        <p>فروش با تاریخ تأیید سفارش وارد بازه می‌شود. استردادها و تعدیل‌های بعدی همان سفارش‌ها در جمع‌ها لحاظ می‌شوند. مبلغ {money(result.marketplace_discounts)} تخفیف چریوا از قبل در فروش لحاظ شده است.</p>
        <p>هزینه‌ها و درآمدهای دستی با تاریخ ثبت مالی سند قطعی وارد بازه می‌شوند. وجه ارسال و بسته‌بندی جدا از درآمد چریواست. هزینهٔ ثبت‌شده‌ای را که خود چریوا پرداخته در «کسورات سایت» می‌بینید.</p>
        <p>شارژ کیف پول، واریز بانک، وصول درگاه و تسویهٔ فروشنده انتقال وجه‌اند. هزینه‌ها و درآمدهای ثبت‌نشده در این سود لحاظ نمی‌شوند.</p>
        <p>تعداد اسناد قطعی طبقه‌بندی‌شده {number(result.classified_book_entries)} · زمان تهیهٔ گزارش {dateTime(result.generated_at)}</p>
        <div><Button component={Link} to="/finance-report">گزارش گردش مالی</Button>
          <Button component={Link} to="/seller-settlements?task=book">دفتر وجوه</Button></div>
      </section>
    </>}
  </div>;
}
