import { catalogID } from "../../shared/catalog-links";
import { ModerationFilters } from "./moderation-filters";
import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { Alert, Button, CircularProgress, Stack, Tab, Tabs } from "@mui/material";
import { PageHeader } from "../../shared/components";
import { useWorkspace } from "../../shared/workspace";
import { api } from "../../shared/api";
import { QuestionEditor } from "./product-qa";

export function ProductQuestionsPage() {
  const { authToken } = useWorkspace();
  const [params, setParams] = useSearchParams();
  const product = catalogID("p", params.get("product") ?? "");
  const status = params.get("status") ?? "pending";
  const filters = { q: params.get("q") ?? "", category: catalogID("c", params.get("category") ?? "") };
  const [cursors, setCursors] = useState([0]);
  const after = cursors[cursors.length - 1];
  const query = useQuery({
    queryKey: ["product-questions", authToken, product, status, after, filters],
    queryFn: () => api.productQuestions(authToken, product, status, after, filters),
  });
  return <>
    <PageHeader title="پرسش و پاسخ محصولات" description="بررسی پرسش‌های تمام محصولات و پاسخ‌گویی؛ محصول فیلتر اختیاری است." />
    <section className="work-queue review-queue" aria-label="صف بررسی پرسش‌ها">
      <Tabs value={["pending", "approved", "rejected", ""].includes(status) ? status : false} aria-label="وضعیت پرسش‌ها" variant="scrollable" onChange={(_, value: string) => {
        setCursors([0]);
        setParams({ ...filters, ...(product ? { product } : {}), status: value });
      }}>
        <Tab value="pending" label="در انتظار بررسی" />
        <Tab value="approved" label="تأییدشده" />
        <Tab value="rejected" label="ردشده" />
        <Tab value="" label="همه" />
      </Tabs>
      <ModerationFilters key={product} value={filters} onApply={value => {
        setCursors([0]);
        setParams({ status, ...value });
      }} />
      <Stack className="moderation-results" spacing={2}>
        {query.isPending && <CircularProgress size={24} aria-label="در حال دریافت پرسش‌ها" />}
        {query.error && <Alert severity="error" action={<Button onClick={() => void query.refetch()}>تلاش مجدد</Button>}>{query.error.message}</Alert>}
        {query.data?.questions.length === 0 && <p>{status || product ? "پرسشی با این فیلتر وجود ندارد." : "هنوز پرسشی ثبت نشده است."}</p>}
        {!!query.data?.questions.length && <p className="muted">{query.data.questions.length.toLocaleString("fa-IR")} پرسش در این صفحه</p>}
        {query.data?.questions.map(q => <QuestionEditor key={q.id} productId={q.product_id!} question={q} canReply={!!q.can_reply}
          productName={q.product_name || "محصول در دسترس نیست"} refresh={query.refetch} />)}
        {(cursors.length > 1 || query.data?.next_cursor) && <nav aria-label="صفحه‌های پرسش و پاسخ">
          <Button disabled={cursors.length < 2} onClick={() => setCursors(v => v.slice(0, -1))}>صفحه قبل</Button>
          <Button disabled={!query.data?.next_cursor} onClick={() => { const next = query.data?.next_cursor; if (next) setCursors(v => [...v, next]); }}>صفحه بعد</Button>
        </nav>}
      </Stack>
    </section>
  </>;
}
