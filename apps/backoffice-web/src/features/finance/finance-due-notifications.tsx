import { useQuery } from "@tanstack/react-query";
import { Button } from "@mui/material";
import { EventOutlined } from "@mui/icons-material";
import { Link } from "react-router-dom";
import { apiRequest } from "../../shared/api";
import { money } from "../../shared/format";
import { useWorkspace } from "../../shared/workspace";
import { WorkQueue, WorkQueueRow } from "../../shared/workspace-layout";
import type { SettlementOverview } from "./seller-settlement-page";

export function FinanceDueNotifications() {
  const { authToken } = useWorkspace();
  const due = useQuery({
    queryKey: ["seller-settlements", "backoffice", authToken, "all"],
    queryFn: () => apiRequest<SettlementOverview>("/backoffice/finance/reports?settlement_overview=true", authToken),
    refetchInterval: 60_000,
  });
  const stores = (due.data?.store_balances ?? []).filter(store => store.ready > 0);
  return <WorkQueue title="موعد تسویهٔ فروشندگان" busy={due.isPending} error={due.error?.message}
    empty={due.isSuccess && !stores.length ? "موعد تسویهٔ هیچ ماندهٔ آزاد نرسیده است." : undefined}
    actions={<h2 className="work-section-heading">موعد تسویهٔ فروشندگان</h2>}>
    {stores.map(store => <WorkQueueRow key={store.store_id} icon={<EventOutlined />}
      title={store.store_name || "فروشگاه سابق"} description={money(store.ready) + " ماندهٔ آزادِ سررسیدرسیده"}
      action={<Button component={Link} to={"/seller-settlements?store=" + encodeURIComponent(store.store_id)} size="small">ریز سفارش‌ها</Button>} />)}
  </WorkQueue>;
}
