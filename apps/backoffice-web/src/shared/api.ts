import type {
  CustomerCreditWallet,
  WalletCreditInput,
  WalletCreditResult,
} from "../../../../packages/commerce-client/types";
import type {
  Command,
  Session,
  Workspace,
  ProductWorkspace,
  VariantResolution,
  ProductQAPage,
  ProductQAMutation,
  AdminProductReview,
  ProductReviewStatus,
  ReviewAction,
} from "./types";
import type { RecoveryChallenge } from "../../../../packages/identity-client/password-forms";
export type ProfileUpdate = { name: string; email: string; current_password?: string } | { password: string; current_password?: string };
const base = import.meta.env.VITE_API_BASE_URL ?? "";
export const showTestOTP = import.meta.env.DEV || import.meta.env.VITE_BACKOFFICE_REVIEW_LABELS === "true";
const messages: Record<number, string> = {
  400: "اطلاعات واردشده معتبر نیست.",
  401: "نشست منقضی شده؛ دوباره وارد شوید.",
  403: "مجوز انجام این عملیات را ندارید.",
  404: "مورد درخواستی پیدا نشد.",
  409: "وضعیت رکورد تغییر کرده یا عملیات مجاز نیست؛ داده را تازه کنید.",
  413: "حجم تصویر از حد مجاز بیشتر است.",
  429: "تعداد تلاش‌ها بیش از حد مجاز است. کمی بعد دوباره تلاش کنید.",
};
export class ApiError extends Error {
  get sessionExpired() {
    return this.status === 401 && this.code === "unauthorized";
  }

  constructor(
    public status: number,
    public code?: string,
    detail?: string,
  ) {
    super(
      code?.startsWith("gold_") && detail ? detail :
      code === "vitrine_domain_taken" ? "این آدرس قبلاً برای ویترین دیگری ثبت شده است." :
      code === "vitrine_dns_unverified" ? "رکورد TXT تأیید دامنه هنوز پیدا نشد یا مقدار آن با تنظیمات هم‌خوانی ندارد." :
      code === "invalid_purchase_cost" ? "اگر قیمت خرید وارد می‌شود باید مثبت و معتبر باشد." :
      code === "sales_restricted"
        ? "امکان خرید برای این مشتری موقتاً محدود است؛ تنظیم کنترل فروش را بررسی کنید."
        : code === "invalid_credentials"
        ? "شماره موبایل، ایمیل یا رمز عبور درست نیست."
        : code === "duplicate_user_contact"
          ? "شماره موبایل یا ایمیل قبلاً برای حساب دیگری ثبت شده است."
          : code === "last_administrator"
            ? "آخرین ادمین فعال را نمی‌توان غیرفعال کرد."
            : code === "invalid_reauthentication"
              ? "کد تأیید معتبر نیست یا منقضی شده است."
              : (messages[status] ??
                "ارتباط با سرور برقرار نشد. دوباره تلاش کنید."),
    );
  }
}
async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch(base + path, {
    ...init,
    credentials: "same-origin",
    headers: {
      ...(init.body instanceof FormData
        ? {}
        : { "Content-Type": "application/json" }),
      ...init.headers,
    },
  });
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new ApiError(response.status, body?.code, body?.message);
  }
  if (response.status === 204) return undefined as T;
  return response.json();
}
export function apiRequest<T>(path:string, token:string, body?:unknown, key?:string, method = body === undefined ? "GET" : "POST") {
  return request<T>(path,{method,cache:"no-store",body:body===undefined?undefined:JSON.stringify(body),headers:{Authorization:`Bearer ${token}`,...(key?{"Idempotency-Key":key}:{})}});
}
export function apiUpload<T>(path: string, token: string, body: FormData) {
  return request<T>(path, { method: "POST", body, headers: { Authorization: "Bearer " + token } });
}
export async function apiDownload(path: string, token: string) {
  const response = await fetch(base + path, { cache: "no-store", headers: { Authorization: "Bearer " + token } });
  if (!response.ok) throw new ApiError(response.status);
  return response.blob();
}
export async function loadVitrineAsset(path: string, token: string, id: string) {
  const response = await fetch(base + path + "/assets/" + encodeURIComponent(id), { headers: { Authorization: "Bearer " + token }, cache: "no-store" });
  if (!response.ok) throw new ApiError(response.status);
  return response.blob();
}
export function uploadVitrineAsset(path: string, token: string, file: File, version: number) {
  const body = new FormData();
  body.set("file", file);
  body.set("version", String(version));
  return request<{ asset_id: string; version: number }>(path, { method: "POST", body, headers: { Authorization: "Bearer " + token } });
}
export const api = {
  resolveStaffLogin: (phone: string, surface: "backoffice" | "seller") =>
    request<{ surface: "backoffice" | "seller" }>("/backoffice/auth/resolve-login", {
      method: "POST", cache: "no-store", body: JSON.stringify({ phone, surface }),
    }),
  resumeSession: (token: string, surface: "backoffice" | "seller") =>
    request<Session>(`/${surface}/auth/session`, { cache: "no-store", headers: token ? { Authorization: `Bearer ${token}` } : {} }),
  readCustomerWallet: (token: string, user: string, key: string) =>
    request<CustomerCreditWallet>(
      "/backoffice/commerce/wallet/credits?" +
        new URLSearchParams({ user_id: user }),
      {
        cache: "no-store",
        headers: { Authorization: `Bearer ${token}`, "Idempotency-Key": key },
      },
    ),
  creditCustomerWallet: (
    token: string,
    input: WalletCreditInput,
    key: string,
  ) =>
    request<WalletCreditResult>("/backoffice/commerce/wallet/credits", {
      method: "POST",
      cache: "no-store",
      headers: { Authorization: `Bearer ${token}`, "Idempotency-Key": key },
      body: JSON.stringify(input),
    }),
  productReviews: (
    token: string,
    status: ProductReviewStatus,
    cursor: string,
    filters?: { q: string; category: string },
  ) =>
    request<{ reviews: AdminProductReview[]; next_cursor?: string }>(
      "/backoffice/product-reviews?" + new URLSearchParams({ status, cursor, ...filters }),
      { headers: { Authorization: `Bearer ${token}` } },
    ),
  decideProductReview: (
    token: string,
    id: string,
    decision: {
      action: ReviewAction;
      text: string;
      version: number;
      idempotency_key: string;
    },
  ) =>
    request<void>(
      `/backoffice/product-reviews/${encodeURIComponent(id)}/decisions`,
      {
        method: "POST",
        headers: { Authorization: `Bearer ${token}` },
        body: JSON.stringify(decision),
      },
    ),
  profile: (token: string, surface = "backoffice") =>
    request<{ name: string; email?: string; password_available: boolean }>(
      `/${surface}/account/profile`,
      { headers: { Authorization: `Bearer ${token}` } },
    ),
  updateProfile: (
    token: string,
    input: ProfileUpdate,
    surface = "backoffice",
  ) =>
    request<void>(`/${surface}/account/profile`, {
      method: "PATCH",
      headers: { Authorization: `Bearer ${token}` },
      body: JSON.stringify(input),
    }),
  catalogMedia: async (token: string, id: string, surface = "backoffice") => {
    const response = await fetch(
      base + `/${surface}/catalog/media/${encodeURIComponent(id)}`,
      { headers: { Authorization: `Bearer ${token}` } },
    );
    if (!response.ok) throw new ApiError(response.status);
    return response.blob();
  },
  bannerAsset: async (token: string, id: string) => {
    const response = await fetch(
      base + `/backoffice/banner-media/${encodeURIComponent(id)}`,
      { headers: { Authorization: `Bearer ${token}` } },
    );
    if (!response.ok) throw new ApiError(response.status);
    return response.blob();
  },
  uploadHomeSectionImage: (
    token: string,
    input: {
      id: string;
      slot: `desktop-${number}` | `mobile-${number}` | `circle-${number}`;
      version: number;
      key: string;
      file: File;
    },
  ) => {
    const body = new FormData();
    body.set("file", input.file);
    body.set("version", String(input.version));
    body.set("idempotency_key", input.key);
    return request<{ asset_id: string; version: number }>(
      `/backoffice/home-sections/${encodeURIComponent(input.id)}/media/${input.slot}`,
      { method: "POST", body, headers: { Authorization: `Bearer ${token}` } },
    );
  },
  orderOperations: (token: string, id: string, surface = "backoffice") =>
    request<import("../../../../packages/commerce-client/types").OrderOperations>(`/${surface}/orders/${encodeURIComponent(id)}/operations`, {
      cache: "no-store", headers: { Authorization: `Bearer ${token}` },
    }),
  transitionOrder: (token: string, id: string, surface: string, input: import("../../../../packages/commerce-client/types").OrderOperationInput, key: string) =>
    request<import("../../../../packages/commerce-client/types").OrderOperations>(`/${surface}/orders/${encodeURIComponent(id)}/operations`, {
      method: "POST", body: JSON.stringify(input), headers: { Authorization: `Bearer ${token}`, "Idempotency-Key": key },
    }),
  productQuestions: (token: string, product: string, status: string, after: number, filters?: { q: string; category: string }) => {
    const query = new URLSearchParams({ product, status, ...filters });
    if (after) query.set("after", String(after));
    return request<ProductQAPage>(`/backoffice/product-questions?${query}`, {
      cache: "no-store", headers: { Authorization: `Bearer ${token}` },
    });
  },
  productQA: (token: string, id: string, after: number) =>
    request<ProductQAPage>(
      `/backoffice/products/${encodeURIComponent(id)}/questions${after ? `?after=${after}` : ""}`,
      { cache: "no-store", headers: { Authorization: `Bearer ${token}` } },
    ),
  changeProductQA: (
    token: string,
    id: string,
    question: string,
    mutation: ProductQAMutation,
    key: string,
  ) =>
    request<void>(
      `/backoffice/products/${encodeURIComponent(id)}/questions/${encodeURIComponent(question)}`,
      {
        method: "POST",
        body: JSON.stringify(mutation),
        headers: { Authorization: `Bearer ${token}`, "Idempotency-Key": key },
      },
    ),
  productWorkspace: (token: string, id: string, surface = "backoffice") =>
    request<ProductWorkspace>(
      `/${surface}/products/${encodeURIComponent(id)}/workspace`,
      { headers: { Authorization: `Bearer ${token}` } },
    ),
  resolveVariant: (
    token: string,
    id: string,
    values: { attribute_id: string; value: string }[],
    surface = "backoffice",
  ) => {
    const params = new URLSearchParams(
      values.map((v) => [`attr.${v.attribute_id}`, v.value]),
    );
    return request<VariantResolution>(
      `/${surface}/products/${encodeURIComponent(id)}/resolve?${params}`,
      { headers: { Authorization: `Bearer ${token}` } },
    );
  },
  iconUrl: (id: string) => base + "/catalog/icons/" + encodeURIComponent(id),
  uploadIcon: (
    token: string,
    input: {
      kind: "category" | "brand" | "product" | "product-gallery";
      target: string;
      version: number;
      key: string;
      file: File;
      surface?: string;
    },
  ) => {
    const body = new FormData();
    body.set("file", input.file);
    body.set("version", String(input.version));
    body.set("idempotency_key", input.key);
    return request<void>(
      `/${input.surface ?? "backoffice"}/catalog/${input.kind}/${encodeURIComponent(input.target)}/icon`,
      {
        method: "POST",
        body,
        headers: { Authorization: `Bearer ${token}` },
      },
    );
  },
  logout: (token: string, surface = "backoffice") =>
    request<void>(`/${surface}/auth/logout`, {
      method: "POST",
      headers: { Authorization: `Bearer ${token}` },
    }),
  requestCode: (phone: string, surface = "backoffice") =>
    request<{
      request_id: string;
      test_code?: string;
      password_available?: boolean;
    }>(`/${surface}/auth/request-otp`, {
      method: "POST",
      body: JSON.stringify({ phone }),
    }),
  passwordLogin: (phone: string, password: string, surface = "backoffice") =>
    request<Session>(`/${surface}/auth/password-login`, {
      method: "POST",
      body: JSON.stringify({ phone, password }),
    }),
  requestPasswordRecovery: (phone: string, surface: "backoffice" | "seller") =>
    request<RecoveryChallenge>(`/${surface}/auth/password-recovery/request-otp`, {
      method: "POST",
      cache: "no-store",
      body: JSON.stringify({ phone }),
    }),
  recoverPassword: (input: { request_id: string; code: string; password: string }, surface: "backoffice" | "seller") =>
    request<void>(`/${surface}/auth/password-recovery/reset`, {
      method: "POST",
      cache: "no-store",
      body: JSON.stringify(input),
    }),
  verify: (request_id: string, code: string, surface = "backoffice") =>
    request<Session>(`/${surface}/auth/verify-otp`, {
      method: "POST",
      body: JSON.stringify({ request_id, code }),
    }),
  requestAdminCode: (token: string) =>
    request<{ request_id: string; test_code?: string }>(
      "/backoffice/auth/request-admin-otp",
      { method: "POST", headers: { Authorization: `Bearer ${token}` } },
    ),
  workspace: (token: string, surface = "backoffice", view = "full", signal?: AbortSignal) =>
    request<Workspace>(
      `/${surface}/workspace${surface === "backoffice" ? "?user_directory=separate&view=" + view : ""}`,
      {
        headers: { Authorization: `Bearer ${token}` },
        signal,
      },
    ),
  execute: (token: string, command: Command, surface = "backoffice") =>
    request<void>(`/${surface}/commands`, {
      method: "POST",
      headers: { Authorization: `Bearer ${token}` },
      body: JSON.stringify({
        ...command,
        idempotency_key: command.idempotency_key ?? crypto.randomUUID(),
      }),
    }),
};
