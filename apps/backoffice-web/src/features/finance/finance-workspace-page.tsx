import { Accordion, AccordionDetails, AccordionSummary, Button } from "@mui/material";
import { AccountBalanceOutlined, AccountBalanceWalletOutlined, AssignmentTurnedInOutlined, ExpandMore, PaymentsOutlined, ReceiptLongOutlined } from "@mui/icons-material";
import { Navigate, useSearchParams } from "react-router-dom";
import { PageHeader } from "../../shared/components";
import { useWorkspace } from "../../shared/workspace";
import { CommercePage } from "../commerce/commerce-page";
import { FinanceAdminPage } from "./finance-admin-page";
import { SellerSettlementPage } from "./seller-settlement-page";

const settings = [
  { id: "commission", title: "کمیسیون فروشندگان", hint: "اجزای کمیسیون و نرخ اختصاصی هر فروشگاه و دسته" },
  { id: "stores", title: "موعد یادآوری تسویهٔ فروشندگان", hint: "فاصله، مبدأ یادآوری و شرط وصول درگاه" },
  { id: "gateway", title: "قرارداد درگاه و زیردرگاه", hint: "کارمزد و زمان‌بندی دریافت وجه از درگاه" },
  { id: "accounts", title: "حساب‌های بانکی و صندوق", hint: "تعریف حساب برای ورود صورت‌حساب و ثبت سند" },
] as const;
const gatewayStages = [
  { id: "receivables", title: "بررسی مبلغ در انتظار وصول", description: "مبلغ خالص و موعد اعلام‌شدهٔ درگاه را بررسی کنید." },
  { id: "bank", title: "ورود فایل‌های مالی", description: "صورت‌حساب واریز یا گزارش تراکنش زیبال را باز کنید و فایل را پیش‌نمایش بگیرید." },
  { id: "matches", title: "تطبیق وجه دریافتی با درگاه", description: "ردیف واریز بانکی را به مطالبهٔ درگاه و سفارش‌های مربوط وصل کنید." },
] as const;
const operations = [
  { id: "seller", title: "تسویهٔ فروشندگان", icon: <PaymentsOutlined /> },
  { id: "gateway", title: "وصول درگاه", icon: <AccountBalanceOutlined /> },
  { id: "book", title: "دفتر وجوه", icon: <ReceiptLongOutlined /> },
  { id: "wallet", title: "کیف پول و بازپرداخت", icon: <AccountBalanceWalletOutlined /> },
  { id: "settlement", title: "اسناد تسویه", icon: <AssignmentTurnedInOutlined /> },
] as const;

export function FinanceSettingsPage() {
  const [params, setParams] = useSearchParams();
  const active = params.get("section");
  return <>
    <PageHeader title="تنظیمات مالی" description="شرایط تسویه، کمیسیون، قرارداد درگاه و حساب‌های بانکی" areaNavigation={false} />
    <div className="finance-setting-list">
      {settings.map(section => <Accordion key={section.id} expanded={active === section.id} disableGutters
        onChange={(_, open) => setParams(open ? { section: section.id } : {})}>
        <AccordionSummary expandIcon={<ExpandMore />} id={"finance-setting-" + section.id} aria-controls={"finance-panel-" + section.id}>
          <div><strong>{section.title}</strong><small>{section.hint}</small></div>
        </AccordionSummary>
        <AccordionDetails>
          {active === section.id && <FinanceAdminPage tab={section.id} preselectedStore={params.get("store") ?? ""} />}
        </AccordionDetails>
      </Accordion>)}
    </div>
  </>;
}

export function FinanceOperationsPage({ financeVisible, walletVisible }: { financeVisible: boolean; walletVisible: boolean }) {
  const { surface, authToken } = useWorkspace();
  const [params, setParams] = useSearchParams();
  if (surface === "seller") return <SellerSettlementPage />;
  const available = operations.filter(item => item.id === "wallet" ? walletVisible : financeVisible);
  const task = available.find(item => item.id === params.get("task"))?.id ?? available[0]?.id;
  if (!task) return <Navigate to="/" replace />;
  const stageIndex = Math.max(0, gatewayStages.findIndex(item => item.id === params.get("step")));
  const stage = gatewayStages[stageIndex];
  const goToStage = (index: number) => setParams({ task: "gateway", step: gatewayStages[index].id });
  return <>
    <PageHeader title="عملیات مالی" description="ثبت واریز فروشنده، تطبیق وجه درگاه و رسیدگی به پرداخت‌ها" areaNavigation={false} />
    <nav className="finance-operation-select" aria-label="نوع عملیات مالی">
      {available.map(item => <Button key={item.id} startIcon={item.icon} size="small"
        variant={item.id === task ? "contained" : "outlined"} aria-current={item.id === task ? "page" : undefined}
        onClick={() => item.id !== task && setParams(item.id === "seller" ? {} : { task: item.id })}>{item.title}</Button>)}
    </nav>
    {task === "seller" ? <SellerSettlementPage embedded /> :
      task === "wallet" ? <CommercePage token={authToken} financialOnly embedded /> :
      task === "gateway" ? <>
        <div className="finance-stage">
          <div><small>مرحلهٔ {["۱", "۲", "۳"][stageIndex]} از ۳</small><h2>{stage.title}</h2><p>{stage.description}</p></div>
          <div>
            {stageIndex > 0 && <Button size="small" onClick={() => goToStage(stageIndex - 1)}>مرحلهٔ قبل</Button>}
            {stageIndex < 2 && <Button variant="outlined" size="small" onClick={() => goToStage(stageIndex + 1)}>{gatewayStages[stageIndex + 1].title}</Button>}
          </div>
        </div>
        <FinanceAdminPage key={stage.id} tab={stage.id} />
      </> : <FinanceAdminPage key={task} tab={task} preselectedStore={params.get("store") ?? ""} />}
  </>;
}

export function FinanceToolsRedirect() {
  const [params] = useSearchParams();
  const tab = params.get("tab");
  const section = settings.find(item => item.id === tab)?.id;
  const stage = gatewayStages.find(item => item.id === tab)?.id;
  const store = params.get("store");
  const target = new URLSearchParams();
  if (store) target.set("store", store);
  if (section) {
    target.set("section", section);
    return <Navigate to={"/finance-settings?" + target} replace />;
  }
  if (stage) {
    target.set("task", "gateway");
    target.set("step", stage);
  } else if (tab === "book" || tab === "settlement") target.set("task", tab);
  return <Navigate to={"/seller-settlements" + (target.size ? "?" + target : "")} replace />;
}
