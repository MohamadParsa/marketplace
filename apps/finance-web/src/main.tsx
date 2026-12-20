import { StrictMode, useEffect, useMemo, useState } from "react";
import type { FormEvent } from "react";
import { createRoot } from "react-dom/client";
import "./styles.css";

type Role = "super-admin" | "finance" | string;
type Session = {
  token: string;
  expires_at: string;
  user: { Name: string; Role: Role; Surface: string; Permissions?: string[] };
};
type Transfer = {
  id: string;
  kind: string;
  order_id?: string;
  amount: number;
  status: string;
  source: string;
  reserved?: boolean;
  version: number;
};
type LedgerEntry = {
  transfer_id: string;
  kind: string;
  amount: number;
  source: string;
};
type FinanceOperation = {
  id: string;
  event_id: string;
  event_type: string;
  order_id?: string;
  item_id?: string;
  status: string;
  exception_code?: string;
  received_at: string;
};
type FinanceAccount = {
  id: string;
  name: string;
  kind: string;
  currency: string;
  balance?: number;
};
type FinanceBookEntry = {
  id: string;
  entry_type: string;
  status: string;
  amount: number;
  currency: string;
  from_account_id?: string;
  to_account_id?: string;
  bank_reference?: string;
  reverses_entry_id?: string;
  adjusts_entry_id?: string;
  version: number;
};
type FinanceBook = {
  accounts?: FinanceAccount[];
  balances?: { account: FinanceAccount; balance: number }[];
  entries?: FinanceBookEntry[];
};
type GatewayReceivable = {
  id: string;
  operation_id: string;
  gateway_id: string;
  sub_gateway_id?: string;
  gross_amount: number;
  gateway_fee: number;
  financing_fee: number;
  other_deduction: number;
  net_amount: number;
  status: string;
  exception_code?: string;
  expected_at?: string;
};
type FinanceStatementRow = {
  id: string;
  effective_at: string;
  amount: number;
  reference: string;
  direction: string;
  status: string;
  error_code?: string;
};
type FinanceStatements = { rows?: FinanceStatementRow[] };
type ReconciliationItem = {
  receivable?: {
    id: string;
    gross_amount: number;
    net_amount: number;
    gateway_id: string;
    sub_gateway_id?: string;
  };
  row?: { id: string; amount: number; reference: string };
  allocated: number;
  remaining: number;
  status: string;
};
type ReconciliationView = {
  receivables?: ReconciliationItem[];
  statements?: ReconciliationItem[];
};
type Workspace = {
  transfers?: Transfer[];
  ledger?: LedgerEntry[];
  finance_operations?: FinanceOperation[];
};

const money = (value: number) =>
  `${new Intl.NumberFormat("fa-IR").format(value)} ریال`;
const kindNames: Record<string, string> = {
  payment: "پرداخت",
  refund: "بازپرداخت",
  withdrawal: "برداشت",
  settlement: "تسویه",
  debt: "بدهی",
};
const normalizeIdentifier = (value: string) =>
  value
    .trim()
    .replace(/[۰-۹]/g, (digit) => String(digit.charCodeAt(0) - 1776))
    .replace(/[٠-٩]/g, (digit) => String(digit.charCodeAt(0) - 1632));

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch(path, {
    ...init,
    credentials: "same-origin",
    headers: { "Content-Type": "application/json", ...init.headers },
  });
  if (!response.ok)
    throw new Error(
      response.status === 403
        ? "این حساب مجوز مالی ندارد."
        : "ارتباط با سرور برقرار نشد.",
    );
  if (response.status === 204) return undefined as T;
  return response.json();
}

function Login({ onLogin }: { onLogin: (session: Session) => void }) {
  const [identifier, setIdentifier] = useState("");
  const [password, setPassword] = useState("");
  const [stage, setStage] = useState<"identifier" | "password" | "otp">(
    "identifier",
  );
  const [requestID, setRequestID] = useState("");
  const [code, setCode] = useState("");
  const [testCode, setTestCode] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  async function run(action: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (e) {
      setError(e instanceof Error ? e.message : "ورود انجام نشد.");
    } finally {
      setBusy(false);
    }
  }
  async function requestPassword() {
    const normalized = normalizeIdentifier(identifier);
    if (!normalized) {
      setError("شماره موبایل یا ایمیل را وارد کنید.");
      return;
    }
    setIdentifier(normalized);
    setStage("password");
  }
  async function requestOTP() {
    await run(async () => {
      const normalized = normalizeIdentifier(identifier);
      setIdentifier(normalized);
      const result = await request<{ request_id: string; test_code?: string }>(
        "/finance/auth/request-otp",
        { method: "POST", body: JSON.stringify({ phone: normalized }) },
      );
      setRequestID(result.request_id);
      setTestCode(result.test_code ?? "");
      setStage("otp");
    });
  }
  return (
    <main className="login-shell">
      <section className="login-card">
        <p className="eyebrow">CHERRIVA / FINANCE</p>
        <h1>ورود به پنل مالی</h1>
        <p className="muted">
          این محیط برای دفتر وجوه، وصول و کنترل‌های مالی داخلی است.
        </p>
        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
        {stage === "identifier" && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void requestPassword();
            }}
          >
            <label>
              شماره موبایل یا ایمیل
              <input
                value={identifier}
                onChange={(e) => setIdentifier(e.target.value)}
                autoComplete="username"
                dir="ltr"
              />
            </label>
            <button disabled={busy} type="submit">
              ادامه با رمز عبور
            </button>
            <button
              disabled={busy || identifier.includes("@")}
              type="button"
              className="secondary"
              onClick={() => void requestOTP()}
            >
              دریافت کد یک‌بارمصرف
            </button>
          </form>
        )}
        {stage === "password" && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void run(async () =>
                onLogin(
                  await request<Session>("/finance/auth/password-login", {
                    method: "POST",
                    body: JSON.stringify({
                      phone: normalizeIdentifier(identifier),
                      password,
                    }),
                  }),
                ),
              );
            }}
          >
            <p className="identifier" dir="ltr">
              {identifier}
            </p>
            <label>
              رمز عبور
              <input
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                type="password"
                autoComplete="current-password"
                dir="ltr"
              />
            </label>
            <button disabled={busy} type="submit">
              ورود
            </button>
            <button
              disabled={busy}
              type="button"
              className="secondary"
              onClick={() => setStage("identifier")}
            >
              تغییر حساب
            </button>
          </form>
        )}
        {stage === "otp" && (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void run(async () =>
                onLogin(
                  await request<Session>("/finance/auth/verify-otp", {
                    method: "POST",
                    body: JSON.stringify({ request_id: requestID, code }),
                  }),
                ),
              );
            }}
          >
            <p className="identifier" dir="ltr">
              {identifier}
            </p>
            <label>
              کد یک‌بارمصرف
              <input
                value={code}
                onChange={(e) => setCode(e.target.value)}
                inputMode="numeric"
                dir="ltr"
              />
            </label>
            {testCode && (
              <p className="test-code">
                کد آزمون: <b dir="ltr">{testCode}</b>
              </p>
            )}
            <button disabled={busy} type="submit">
              تأیید و ورود
            </button>
            <button
              disabled={busy}
              type="button"
              className="secondary"
              onClick={() => setStage("identifier")}
            >
              تغییر حساب
            </button>
          </form>
        )}
      </section>
    </main>
  );
}

function Dashboard({
  session,
  onLogout,
}: {
  session: Session;
  onLogout: () => void;
}) {
  const [workspace, setWorkspace] = useState<Workspace>({});
  const [book, setBook] = useState<FinanceBook>({});
  const [receivables, setReceivables] = useState<GatewayReceivable[]>([]);
  const [statementRows, setStatementRows] = useState<FinanceStatementRow[]>([]);
  const [reconciliation, setReconciliation] = useState<ReconciliationView>({});
  const [statementFile, setStatementFile] = useState<File | null>(null);
  const [statementSource, setStatementSource] = useState("bank");
  const [statementAccount, setStatementAccount] = useState("");
  const [statementCurrency, setStatementCurrency] = useState("IRR");
  const [bookBusy, setBookBusy] = useState(false);
  const [accountForm, setAccountForm] = useState({
    name: "",
    kind: "bank",
    currency: "IRR",
    party_id: "",
    bank_name: "",
    bank_ref: "",
  });
  const [entryForm, setEntryForm] = useState({
    entry_type: "",
    amount: "",
    currency: "IRR",
    from_account_id: "",
    to_account_id: "",
    bank_reference: "",
    description: "",
  });
  const [error, setError] = useState("");
  const transfers = workspace.transfers ?? [];
  const pending = transfers.filter((item) => item.status === "pending").length;
  const unknown = transfers.filter((item) => item.status === "unknown").length;
  const debt = transfers
    .filter((item) => item.kind === "debt")
    .reduce((sum, item) => sum + item.amount, 0);
  const operations = workspace.finance_operations ?? [];
  const canResolve =
    session.user.Role === "finance" ||
    session.user.Role === "super-admin" ||
    session.user.Permissions?.includes("finance.approve") === true;
  const headers = useMemo(
    () => ({ Authorization: `Bearer ${session.token}` }),
    [session.token],
  );
  useEffect(() => {
    void Promise.all([
      request<Workspace>("/finance/workspace", { headers }),
      request<FinanceBook>("/finance/books", { headers }),
      request<{ receivables: GatewayReceivable[] }>("/finance/receivables", {
        headers,
      }),
      request<FinanceStatements>("/finance/statements", { headers }),
      request<ReconciliationView>("/finance/reconciliation", { headers }),
    ])
      .then(
        ([
          nextWorkspace,
          nextBook,
          nextReceivables,
          nextStatements,
          nextReconciliation,
        ]) => {
          setWorkspace(nextWorkspace);
          setBook(nextBook);
          setReceivables(nextReceivables.receivables);
          setStatementRows(nextStatements.rows ?? []);
          setReconciliation(nextReconciliation);
        },
      )
      .catch((e) =>
        setError(e instanceof Error ? e.message : "دریافت اطلاعات انجام نشد."),
      );
  }, [headers]);
  async function resolve(item: Transfer, value: string) {
    setError("");
    try {
      await request<void>("/finance/commands", {
        method: "POST",
        headers: {
          ...headers,
          "Idempotency-Key": `finance-${item.id}-${value}`,
        },
        body: JSON.stringify({
          action: "transfer.resolve",
          target: item.id,
          version: item.version,
          value,
          reason: "ثبت نتیجه در پنل مالی",
          idempotency_key: `finance-${item.id}-${value}`,
        }),
      });
      setWorkspace(await request<Workspace>("/finance/workspace", { headers }));
      setBook(await request<FinanceBook>("/finance/books", { headers }));
      setReceivables(
        (
          await request<{ receivables: GatewayReceivable[] }>(
            "/finance/receivables",
            { headers },
          )
        ).receivables,
      );
    } catch (e) {
      setError(e instanceof Error ? e.message : "ثبت نتیجه انجام نشد.");
    }
  }
  async function createAccount(event: FormEvent) {
    event.preventDefault();
    setBookBusy(true);
    try {
      await request<FinanceAccount>("/finance/books/accounts", {
        method: "POST",
        headers,
        body: JSON.stringify(accountForm),
      });
      setBook(await request<FinanceBook>("/finance/books", { headers }));
      setAccountForm({
        name: "",
        kind: "bank",
        currency: "IRR",
        party_id: "",
        bank_name: "",
        bank_ref: "",
      });
    } catch (e) {
      setError(e instanceof Error ? e.message : "ثبت حساب انجام نشد.");
    } finally {
      setBookBusy(false);
    }
  }
  async function createEntry(event: FormEvent) {
    event.preventDefault();
    setBookBusy(true);
    try {
      await request<FinanceBookEntry>("/finance/books/entries", {
        method: "POST",
        headers,
        body: JSON.stringify({
          ...entryForm,
          amount: Number(entryForm.amount),
          idempotency_key: `book-${Date.now()}`,
        }),
      });
      setBook(await request<FinanceBook>("/finance/books", { headers }));
      setEntryForm({
        entry_type: "",
        amount: "",
        currency: "IRR",
        from_account_id: "",
        to_account_id: "",
        bank_reference: "",
        description: "",
      });
    } catch (e) {
      setError(e instanceof Error ? e.message : "ثبت سند انجام نشد.");
    } finally {
      setBookBusy(false);
    }
  }
  async function postEntry(entry: FinanceBookEntry) {
    setBookBusy(true);
    try {
      await request<FinanceBookEntry>(
        `/finance/books/entries/${encodeURIComponent(entry.id)}/post`,
        {
          method: "POST",
          headers,
          body: JSON.stringify({
            version: entry.version ?? 1,
            idempotency_key: `post-${entry.id}`,
          }),
        },
      );
      setBook(await request<FinanceBook>("/finance/books", { headers }));
    } catch (e) {
      setError(e instanceof Error ? e.message : "ثبت قطعی انجام نشد.");
    } finally {
      setBookBusy(false);
    }
  }
  async function uploadStatement(preview: boolean) {
    if (!statementFile) {
      setError("فایل صورت‌حساب را انتخاب کنید.");
      return;
    }
    setBookBusy(true);
    try {
      const body = new FormData();
      body.set("file", statementFile);
      body.set("source_type", statementSource);
      body.set("account_id", statementAccount);
      body.set("currency", statementCurrency);
      const response = await fetch(
        `/finance/statements/${preview ? "preview" : "import"}`,
        { method: "POST", headers, body },
      );
      if (!response.ok) throw new Error("ورود صورت‌حساب انجام نشد.");
      const result = (await response.json()) as {
        rows?: FinanceStatementRow[];
      };
      setStatementRows(result.rows ?? []);
      if (!preview) {
        const nextStatements = await request<FinanceStatements>(
          "/finance/statements",
          { headers },
        );
        setStatementRows(nextStatements.rows ?? []);
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "ورود صورت‌حساب انجام نشد.");
    } finally {
      setBookBusy(false);
    }
  }
  return (
    <main className="dashboard-shell">
      <header className="topbar">
        <div>
          <p className="eyebrow">CHERRIVA / FINANCE</p>
          <h1>پنل مالی</h1>
        </div>
        <div className="account">
          <span>{session.user.Name}</span>
          <small>
            {session.user.Role === "super-admin" ? "ادمین ارشد" : "مالی"}
          </small>
          <button className="link-button" onClick={onLogout}>
            خروج
          </button>
        </div>
      </header>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <section className="metrics">
        <article>
          <span>در انتظار بررسی</span>
          <strong>{pending.toLocaleString("fa-IR")}</strong>
        </article>
        <article>
          <span>وضعیت نامشخص</span>
          <strong>{unknown.toLocaleString("fa-IR")}</strong>
        </article>
        <article>
          <span>بدهی فروشگاه‌ها</span>
          <strong>{money(debt)}</strong>
        </article>
      </section>
      <section className="panel">
        <div className="panel-heading">
          <div>
            <h2>مغایرت‌گیری مطالبات و وصول</h2>
            <p className="muted">
              تخصیص وصول تجمیعی یا چندمرحله‌ای با سابقهٔ جداگانه نمایش داده
              می‌شود.
            </p>
          </div>
          <span className="badge">
            {(reconciliation.receivables ?? []).length.toLocaleString("fa-IR")}{" "}
            مطالبه
          </span>
        </div>
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>درگاه</th>
                <th>مطالبه</th>
                <th>وصول تخصیصی</th>
                <th>مانده</th>
                <th>وضعیت</th>
              </tr>
            </thead>
            <tbody>
              {(reconciliation.receivables ?? []).map((item) => (
                <tr key={item.receivable?.id}>
                  <td dir="ltr">
                    {item.receivable?.gateway_id}
                    <small>{item.receivable?.sub_gateway_id || "—"}</small>
                  </td>
                  <td>{money(item.receivable?.net_amount ?? 0)}</td>
                  <td>{money(item.allocated)}</td>
                  <td>{money(item.remaining)}</td>
                  <td>
                    <span className={`status status-${item.status}`}>
                      {item.status}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
      <section className="panel">
        <div className="panel-heading">
          <div>
            <h2>صورت‌حساب‌های واردشده</h2>
            <p className="muted">
              ورود فایل فقط batch و سطر مبدأ را ذخیره می‌کند و posting مالی
              نمی‌سازد.
            </p>
          </div>
          <span className="badge">
            {statementRows.length.toLocaleString("fa-IR")} سطر
          </span>
        </div>
        <div className="book-actions">
          <form>
            <h3>ورود صورت‌حساب</h3>
            <input
              type="file"
              accept=".csv,text/csv"
              onChange={(event) =>
                setStatementFile(event.target.files?.[0] ?? null)
              }
            />
            <select
              value={statementSource}
              onChange={(event) => setStatementSource(event.target.value)}
            >
              <option value="bank">صورت‌حساب بانک</option>
              <option value="provider">تسویهٔ ارائه‌دهنده</option>
            </select>
            <select
              value={statementAccount}
              onChange={(event) => setStatementAccount(event.target.value)}
            >
              <option value="">حساب بانکی</option>
              {(book.accounts ?? []).map((account) => (
                <option key={account.id} value={account.id}>
                  {account.name}
                </option>
              ))}
            </select>
            <input
              value={statementCurrency}
              onChange={(event) => setStatementCurrency(event.target.value)}
              placeholder="واحد"
            />
            <div className="actions">
              <button
                disabled={bookBusy}
                type="button"
                className="secondary"
                onClick={() => void uploadStatement(true)}
              >
                پیش‌نمایش
              </button>
              <button
                disabled={bookBusy}
                type="button"
                onClick={() => void uploadStatement(false)}
              >
                ورود batch
              </button>
            </div>
          </form>
        </div>
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>تاریخ</th>
                <th>مبلغ</th>
                <th>مرجع</th>
                <th>جهت</th>
                <th>وضعیت</th>
              </tr>
            </thead>
            <tbody>
              {statementRows.map((row) => (
                <tr key={row.id}>
                  <td dir="ltr">{row.effective_at}</td>
                  <td>{money(row.amount)}</td>
                  <td dir="ltr">{row.reference}</td>
                  <td>{row.direction}</td>
                  <td>
                    <span className={`status status-${row.status}`}>
                      {row.status}
                    </span>
                    <small>{row.error_code || "—"}</small>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
      <section className="panel">
        <div className="panel-heading">
          <div>
            <h2>مطالبات برآوردی درگاه</h2>
            <p className="muted">
              مبلغ هر تلاش پرداخت جداست و نرخ قرارداد همان درگاه/زیردرگاه روی
              snapshot ثابت می‌ماند.
            </p>
          </div>
          <span className="badge">
            {receivables.length.toLocaleString("fa-IR")} مطالبه
          </span>
        </div>
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>درگاه/زیردرگاه</th>
                <th>ناخالص</th>
                <th>کارمزد</th>
                <th>کسورات</th>
                <th>خالص مطالبه</th>
                <th>وضعیت/موعد</th>
              </tr>
            </thead>
            <tbody>
              {receivables.map((item) => (
                <tr key={item.id}>
                  <td dir="ltr">
                    {item.gateway_id}
                    <small>{item.sub_gateway_id || "—"}</small>
                  </td>
                  <td>{money(item.gross_amount)}</td>
                  <td>{money(item.gateway_fee + item.financing_fee)}</td>
                  <td>{money(item.other_deduction)}</td>
                  <td>{money(item.net_amount)}</td>
                  <td>
                    <span className={`status status-${item.status}`}>
                      {item.status}
                    </span>
                    <small>
                      {item.exception_code || item.expected_at || "—"}
                    </small>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
      <section className="panel">
        <div className="panel-heading">
          <div>
            <h2>حساب‌ها و گردش دفتر</h2>
            <p className="muted">
              پیش‌نویس‌ها در مانده اثر ندارند و اصلاحات با سند ارجاع‌دار ثبت
              می‌شوند.
            </p>
          </div>
          <span className="badge">
            {(book.balances ?? []).length.toLocaleString("fa-IR")} حساب
          </span>
        </div>
        <div className="book-actions">
          <form onSubmit={(event) => void createAccount(event)}>
            <h3>حساب جدید</h3>
            <input
              required
              placeholder="نام حساب"
              value={accountForm.name}
              onChange={(event) =>
                setAccountForm({ ...accountForm, name: event.target.value })
              }
            />
            <select
              value={accountForm.kind}
              onChange={(event) =>
                setAccountForm({ ...accountForm, kind: event.target.value })
              }
            >
              <option value="bank">بانک</option>
              <option value="cash">صندوق</option>
              <option value="partner">شریک</option>
            </select>
            {accountForm.kind === "partner" && (
              <input
                required
                placeholder="شناسه شریک"
                value={accountForm.party_id}
                onChange={(event) =>
                  setAccountForm({
                    ...accountForm,
                    party_id: event.target.value,
                  })
                }
              />
            )}
            {accountForm.kind === "bank" && (
              <input
                placeholder="مرجع بانکی ساختگی"
                value={accountForm.bank_ref}
                onChange={(event) =>
                  setAccountForm({
                    ...accountForm,
                    bank_ref: event.target.value,
                  })
                }
              />
            )}
            <button disabled={bookBusy} type="submit">
              ثبت حساب
            </button>
          </form>
          <form onSubmit={(event) => void createEntry(event)}>
            <h3>پیش‌نویس سند</h3>
            <input
              required
              placeholder="نوع سند"
              value={entryForm.entry_type}
              onChange={(event) =>
                setEntryForm({ ...entryForm, entry_type: event.target.value })
              }
            />
            <input
              required
              min="1"
              type="number"
              placeholder="مبلغ ریالی"
              value={entryForm.amount}
              onChange={(event) =>
                setEntryForm({ ...entryForm, amount: event.target.value })
              }
            />
            <select
              required
              value={entryForm.from_account_id}
              onChange={(event) =>
                setEntryForm({
                  ...entryForm,
                  from_account_id: event.target.value,
                })
              }
            >
              <option value="">حساب مبدأ</option>
              {(book.accounts ?? []).map((account) => (
                <option key={account.id} value={account.id}>
                  {account.name}
                </option>
              ))}
            </select>
            <select
              required
              value={entryForm.to_account_id}
              onChange={(event) =>
                setEntryForm({
                  ...entryForm,
                  to_account_id: event.target.value,
                })
              }
            >
              <option value="">حساب مقصد</option>
              {(book.accounts ?? []).map((account) => (
                <option key={account.id} value={account.id}>
                  {account.name}
                </option>
              ))}
            </select>
            <input
              placeholder="مرجع بانکی"
              value={entryForm.bank_reference}
              onChange={(event) =>
                setEntryForm({
                  ...entryForm,
                  bank_reference: event.target.value,
                })
              }
            />
            <button
              disabled={bookBusy || !(book.accounts ?? []).length}
              type="submit"
            >
              ثبت پیش‌نویس
            </button>
          </form>
        </div>
        <div className="metrics">
          {(book.balances ?? []).map((item) => (
            <article key={item.account.id}>
              <span>{item.account.name}</span>
              <strong>{money(item.balance)}</strong>
              <small>{item.account.kind}</small>
            </article>
          ))}
        </div>
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>نوع سند</th>
                <th>وضعیت</th>
                <th>مبلغ</th>
                <th>مرجع بانکی</th>
                <th>ارجاع اصلاح</th>
                <th>عملیات</th>
              </tr>
            </thead>
            <tbody>
              {(book.entries ?? []).map((entry) => (
                <tr key={entry.id}>
                  <td>{entry.entry_type}</td>
                  <td>{entry.status}</td>
                  <td>{money(entry.amount)}</td>
                  <td dir="ltr">{entry.bank_reference || "—"}</td>
                  <td dir="ltr">
                    {entry.reverses_entry_id || entry.adjusts_entry_id || "—"}
                  </td>
                  <td>
                    {entry.status === "draft" && canResolve && (
                      <button
                        disabled={bookBusy}
                        onClick={() => void postEntry(entry)}
                      >
                        ثبت قطعی
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
      <section className="panel">
        <div className="panel-heading">
          <div>
            <h2>گردش انتقال‌ها</h2>
            <p className="muted">
              داده‌های آزمون از سرویس چریوا خوانده می‌شوند و هیچ انتقال بانکی
              واقعی انجام نمی‌شود.
            </p>
          </div>
          <span className="badge">دسترسی سروری فعال</span>
        </div>
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>مرجع</th>
                <th>نوع</th>
                <th>مبلغ</th>
                <th>منشأ</th>
                <th>وضعیت</th>
                <th>عملیات</th>
              </tr>
            </thead>
            <tbody>
              {transfers.map((item) => (
                <tr key={item.id}>
                  <td dir="ltr">
                    {item.id}
                    <small>{item.order_id || "کیف پول"}</small>
                  </td>
                  <td>{kindNames[item.kind] ?? item.kind}</td>
                  <td>{money(item.amount)}</td>
                  <td dir="ltr">{item.source}</td>
                  <td>
                    <span className={`status status-${item.status}`}>
                      {item.status}
                    </span>
                    {item.reserved && <small>رزرو شده</small>}
                  </td>
                  <td>
                    {canResolve &&
                    ["pending", "unknown"].includes(item.status) ? (
                      <div className="actions">
                        <button onClick={() => void resolve(item, "success")}>
                          موفق
                        </button>
                        <button
                          className="danger"
                          onClick={() => void resolve(item, "failure")}
                        >
                          شکست
                        </button>
                        <button
                          className="secondary"
                          onClick={() => void resolve(item, "unknown")}
                        >
                          نامشخص
                        </button>
                      </div>
                    ) : (
                      <span className="muted">فقط مشاهده</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
      <section className="panel">
        <div className="panel-heading">
          <div>
            <h2>دفتر ثبت نتایج قطعی</h2>
            <p className="muted">
              هر نتیجه با شناسهٔ عملیات و زمان ثبت قابل پیگیری است.
            </p>
          </div>
        </div>
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>انتقال</th>
                <th>نوع</th>
                <th>مبلغ</th>
                <th>منشأ</th>
              </tr>
            </thead>
            <tbody>
              {(workspace.ledger ?? []).map((entry, index) => (
                <tr key={`${entry.transfer_id}-${index}`}>
                  <td dir="ltr">{entry.transfer_id}</td>
                  <td>{kindNames[entry.kind] ?? entry.kind}</td>
                  <td>{money(entry.amount)}</td>
                  <td dir="ltr">{entry.source}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
      <section className="panel">
        <div className="panel-heading">
          <div>
            <h2>ورودی عملیات چریوا</h2>
            <p className="muted">
              رویدادهای نسخه‌دار سفارش و پرداخت با وضعیت پردازش و استثنای قابل
              پیگیری.
            </p>
          </div>
          <span className="badge">
            {operations.length.toLocaleString("fa-IR")} رویداد
          </span>
        </div>
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>رویداد</th>
                <th>نوع</th>
                <th>مرجع سفارش/قلم</th>
                <th>وضعیت</th>
                <th>دریافت</th>
              </tr>
            </thead>
            <tbody>
              {operations.map((operation) => (
                <tr key={operation.id}>
                  <td dir="ltr">{operation.event_id}</td>
                  <td>{operation.event_type}</td>
                  <td dir="ltr">
                    {operation.order_id || "—"}
                    <small>{operation.item_id || "بدون قلم"}</small>
                  </td>
                  <td>
                    <span className={`status status-${operation.status}`}>
                      {operation.status}
                    </span>
                    {operation.exception_code && (
                      <small>{operation.exception_code}</small>
                    )}
                  </td>
                  <td dir="ltr">{operation.received_at}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </main>
  );
}

function App() {
  const [session, setSession] = useState<Session | null>(null);
  const [restoring, setRestoring] = useState(true);
  useEffect(() => {
    let active = true;
    void request<Session>("/finance/auth/session", { cache: "no-store" })
      .then((next) => {
        if (active) setSession(next);
      })
      .catch(() => undefined)
      .finally(() => {
        if (active) setRestoring(false);
      });
    return () => {
      active = false;
    };
  }, []);
  function login(value: Session) {
    setSession(value);
  }
  async function logout() {
    if (session)
      await request<void>("/finance/auth/logout", {
        method: "POST",
        headers: { Authorization: `Bearer ${session.token}` },
      }).catch(() => undefined);
    setSession(null);
  }
  if (restoring) return <main className="login-shell"><p role="status">در حال بررسی نشست…</p></main>;
  return session ? (
    <Dashboard session={session} onLogout={() => void logout()} />
  ) : (
    <Login onLogin={login} />
  );
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
