import type { CancellationSnapshot } from "../../../../packages/commerce-client/cancellation";
export type { CancellationSnapshot } from "../../../../packages/commerce-client/cancellation";
export type Role =
  | "super-admin"
  | "operations"
  | "support"
  | "finance"
  | "viewer"
  | "";
export type RoleScope = "global" | "store";
export interface CustomRole {
  id: string;
  name: string;
  scope: RoleScope;
  permissions: string[];
  version: number;
}
interface StoreMembership {
  user_id: string;
  store_id: string;
}
interface RoleGrant {
  user_id: string;
  role_id: string;
  store_id?: string;
}
export interface User {
  id: string;
  name: string;
  role: Role;
  active: boolean;
}
export interface StoreProfile {
  description?: string;
  email?: string;
  province?: string;
  address?: string;
  postal_code?: string;
  phone?: string;
  mobile?: string;
  image_id?: string;
}
export interface StoreEligibility {
  version: number;
  category_mode: "all" | "selected";
  allowed_categories: string[];
  denied_categories: string[];
  methods: { method_id: string; display_name?: string }[];
}
export interface StoreSaleMethodChoice {
  id: string;
  name: string;
  active: boolean;
}
export interface Store {
  slug?: string;
  eligibility?: StoreEligibility;
  version?: number;
  profile?: StoreProfile;
  content_policy?: "review" | "direct";
  content_policy_version?: number;
  id: string;
  name: string;
  owner: string;
  city: string;
  model: string;
  active: boolean;
  preparation?: { day_basis: "working" | "calendar"; };
  lead_days: number;
  lead_day_basis?: string;
}
export interface CategorySEO {
  meta_title: string;
  meta_keywords: string;
  meta_description: string;
}
export interface ProductSEOTemplate {
  title: string;
  description: string;
  include_subcategories: boolean;
}
export interface Category {
  product_seo_template?: ProductSEOTemplate;
	withdrawal_blocked?: boolean;
  display_priority?: number;
  slug?: string;
  seo?: CategorySEO;
  english_name?: string;
  description?: string;
  published: boolean;
  id: string;
  name: string;
  parent_id?: string;
  bindings: AttributeBinding[];
  archived: boolean;
  icon_id?: string;
  version: number;
}
export interface Brand {
  slug?: string;
  english_name?: string;
  description?: string;
  id: string;
  name: string;
  active: boolean;
  icon_id?: string;
  version: number;
}
export interface IconPolicy {
  max_bytes: number;
  max_dimension: number;
  content_types: string[];
}
export interface ProductContent {
  short_description: string;
  full_description: string;
  advantages: string[];
  disadvantages: string[];
  reviews_enabled: boolean;
  qa_enabled: boolean;
  shipping: {
    weight?: number;
    length?: number;
    width?: number;
    height?: number;
    weight_unit: string;
    dimension_unit: string;
  };
  seo: CategorySEO;
  noindex: boolean;
  nofollow: boolean;
}
export interface ProductContentRevision {
  id: string;
  state: string;
  base_fingerprint: string;
  submitted_by: string;
  submitted_at: string;
  reviewed_by?: string;
  reviewed_at?: string;
  reason?: string;
  name: string;
  english_name: string;
  description: string;
  brand_id: string;
  content?: ProductContent;
  attributes: { attribute_id: string; value: string }[];
}
export interface Product {
	withdrawal_blocked?: boolean;
 request_store_id?: string;
 linked_product_id?: string;
  active?: boolean;
  public_code?: string;
  content_revision?: ProductContentRevision;
  content?: ProductContent;
  gallery_ids?: string[];
  english_name?: string;
  description?: string;
  brand_id?: string;
  image_id?: string;
  id: string;
  name: string;
  category_id: string;
  model: string;
  status: string;
  version: number;
  attributes?: { attribute_id: string; value: string }[];
  owner_store_id?: string;
  variant_version: number;
}
export interface AttributeGroup { id: string; name: string; values: string[]; active: boolean; }
export interface WarrantyRequest { id: string; product_id: string; store_id?: string; attribute_id: string; name: string; state: string; version: number; reason?: string; }
export interface AttributeDefinition {
  groups?: AttributeGroup[];
  is_warranty?: boolean;
  id: string;
  code: string;
  name: string;
  kind: "enum" | "text" | "number";
  unit?: string;
  options: string[];
  version: number;
}
export interface AttributeBinding {
    axis_position?: number;
    card_position?: number;
    filter_position?: number;
  attribute_id: string;
  axis: boolean;
  card: boolean;
  filter: boolean;
  position: number;
}
export type GoldOfferSpec = { profile_id?: string; profile_version?: number; weight_mg?: number; fineness?: number; coin?: string };
export type GoldPrice = GoldOfferSpec & { rate_key: string; rate_version: number; rate_amount_rial: number; base_rial: number; total_rial: number; parts: { label: string; basis: string; amount_rial: number }[] };
export interface Offer {
  gold?: GoldOfferSpec;
  regular_price?: number;
  id: string;
  product_id: string;
  store_id: string;
  price: number;
  stock: number;
  variant_id: string;
  reserved: number;
  version: number;
}
export interface Variant {
	withdrawal_blocked?: boolean;
  image_id?: string;
  id: string;
  product_id: string;
  sku: string;
  values: { attribute_id: string; value: string }[];
  version: number;
}
export interface OfferCostChange { previous?:number; current:number; store_id:string; offer_version:number; actor:string; approver?:string; at:string }
export interface OfferView extends Offer {
  gold_pricing?: GoldPrice;
  gold_unavailable?: boolean;
  purchase_cost_rial?: number;
  purchase_cost_history?: OfferCostChange[];
  sale_restricted?: boolean;
  available: number;
  lead_days: number;
  lead_day_basis?: string;
  store_active: boolean;
}
export interface VariantRequest { id:string; product_id:string; store_id:string; state:string; values:{attribute_id:string;value:string}[]; variant_id?:string; version:number; reason?:string; }
export interface ProductWorkspace {
	cancellation: Record<string,CancellationSnapshot>;
  seller_offer_controls: SellerOfferControls;
  offer_revisions?: OfferRevision[];
 warranty_requests?: WarrantyRequest[];
 variant_requests?: VariantRequest[];
  record_numbers?: Record<string, number>;
  product: Product;
  axes: AttributeDefinition[];
  variants: Variant[];
  offers: OfferView[];
  stores: Store[];
  permissions: {
    request_stores?: string[];
    edit_content: boolean;
    review_content: boolean;
    create_variant: boolean;
    create_offer_stores: string[];
    price_stores: string[];
    stock_stores: string[];
  };
}

export interface SellerOfferControls {
  version: number;
  price_tolerance_bps: number;
  discount_tolerance_bps: number;
}
export interface OfferEvaluation {
  controls: SellerOfferControls;
  reference_sum: string;
  reference_count: number;
  price_review: boolean;
  discount_review: boolean;
  fingerprint: string;
}
export interface OfferRevision {
  purchase_cost_rial?: number;
  submitted_by: string; reviewed_by?: string;
  stale?: boolean;
  id: string; offer_id: string; product_id: string; store_id: string;
  state: string; version: number; base_offer_version: number;
  price: number; regular_price: number;
  previous_price: number; previous_regular_price: number;
  evaluation: OfferEvaluation; current_evaluation?: OfferEvaluation;
  approved_evaluation?: OfferEvaluation;
  submitted_at: string; reviewed_at?: string; reason?: string;
}
export interface VariantResolution {
  variant: Variant;
  offers: OfferView[];
}
export interface OrderItem {
  id: string;
  product_id: string;
  quantity: number;
  unit_price: number;
  status: string;
}
export interface Order {
  checkout_id?: string;
  order_status?: string;
  delivery?: import("../../../../packages/commerce-client/types").DeliveryPlan;
  shipping_terms?: {collection_mode?:string;fee:number;name:string;version?:number;store_revision?:number};
  shipping_method?: string;
  delivery_from?: string;
  delivery_to?: string;
  store_display_name?: string;
  purchase_number?: string;
  id: string;
  purchase_id: string;
  store_id: string;
  city: string;
  status: string;
  payment: string;
  created_at: string;
  items: OrderItem[];
  packages: string[];
  version: number;
}
export interface Case {
  id: string;
  order_id: string;
  item_id: string;
  kind: string;
  status: string;
  assignee: string;
  reason: string;
  deadline: string;
  version: number;
}
export interface Assignment {
  id: string;
  case_id: string;
  item_id: string;
  store_id: string;
  status: string;
  contract_version: string;
}
export interface Transfer {
  reserved: boolean;
  id: string;
  kind: string;
  order_id: string;
  item_id: string;
  store_id: string;
  amount: number;
  status: string;
  source: string;
  reference: string;
  version: number;
}
export interface HomeSettings {
  version: number;
  rails: { key: string; category_id: string; limit: number }[];
}
export interface CatalogInput {
  product_seo_template?: ProductSEOTemplate;
  active?: boolean;
  display_priority?: number;
  clear_display_priority?: boolean;
  slug?: string;
  confirm_slug_change?: boolean;
  model?: "shared" | "independent";
  owner_store_id?: string;
  content?: ProductContent;
  seo?: CategorySEO;
  attributes?: { attribute_id: string; value: string }[];
  name: string;
  english_name: string;
  description: string;
  category_id: string;
  brand_id: string;
  parent_id: string;
  published: boolean;
  preserve_publication?: boolean;
}
export interface Workspace {
  seller_offer_controls?: SellerOfferControls;
  offer_revisions?: OfferRevision[];
 catalog_request_categories?: Record<string,string[]>;
 warranty_requests?: WarrantyRequest[];
 variant_requests?: VariantRequest[];
  record_numbers?: Record<string, number>;
  variants?: Variant[];
  home_settings: HomeSettings;
  access?: {
    roles: CustomRole[] | null;
    grants: RoleGrant[] | null;
    memberships?: StoreMembership[];
    registry: Record<RoleScope, string[]>;
  };
  users?: User[];
  stores?: Store[];
  categories?: Category[];
  attributes?: AttributeDefinition[];
  display_settings: {
    card_attribute_limit: number;
    sales_window_days?: number;
    version: number;
  };
  card_previews?: {
    product_id: string;
    features: {
      attribute_id: string;
      name: string;
      value: string;
      unit?: string;
    }[];
  }[];
  brands?: Brand[];
  icon_policy?: IconPolicy;
  products?: Product[];
  offers?: Offer[];
  orders?: Order[];
  cases?: Case[];
  assignments?: Assignment[];
  transfers?: Transfer[];
  rules?: {
    id: string;
    name: string;
    level: string;
    kind: string;
    value: number;
    active: boolean;
  }[];
  shipping?: {
    id: string;
    method: string;
    city: string;
    tariff: number;
    days: number;
  }[];
  notifications?: {
    id: string;
    event: string;
    recipient: string;
    status: string;
    retries: number;
  }[];
  audit?: {
    id: string;
    actor: string;
    action: string;
    target: string;
    reason: string;
    at: string;
  }[];
  ledger?: {
    id: string;
    transfer_id: string;
    amount: number;
    kind: string;
    source: string;
  }[];
}
export interface Session {
  token: string;
  expires_at: string;
  user: {
    Name?: string;
    ID: string;
    PasswordChangeRequired?: boolean;
    Role: Role;
    Surface: "backoffice" | "seller";
    Permissions?: string[];
  };
}
export type HomeSectionKind = "banner-single" | "banner-pair" | "banner-four-row" | "banner-four-grid" | "products" | "circles" | "slideshow" | "category-tiles" | "brand-logos" | "special-offers";
export type HomePalette = {
  tone?: "cherry"; background?: string; background_end?: string;
  text?: string; accent?: string; radius?: number;
};
export type HomeSectionConfig = {
  legacy_source?: string;
  kind: HomeSectionKind;
  title: string;
  description: string;
  banners?: { desktop_id: string; mobile_id: string; link: string; alt?: string; appearance?: HomePalette }[];
  interval_seconds?: number;
  products?: { mode: "category" | "manual" | "seller" | "special"; category_id?: string; product_ids?: string[]; limit: number; more_url: string; product_styles?: Record<string, HomePalette> };
  circles?: { title: string; asset_id: string; link: string; icon?: string; appearance?: HomePalette }[];
  appearance?: HomePalette;
  item_appearance?: HomePalette;
  hide_heading?: boolean;
  campaign?: { starts_at?: string; ends_at?: string };
};

export interface Command {
  product_seo?: { overwrite: boolean; digest: string };
  warranty_attribute_id?: string;
	policy_level?: "category"|"product"|"variant";
  seller_offer_controls?: SellerOfferControls;
  user_version?: number;
  role_version?: number;
  product_media?: {
    gallery_ids: string[];
    variant_images: Record<string, string>;
  };
  catalog?: CatalogInput;
  home?: HomeSettings;
  home_section?: HomeSectionConfig;
  home_order?: string[];
  banner?: BannerConfig;
  action: string;
  target?: string;
  name?: string;
  phone?: string;
  value?: string;
  reason?: string;
  amount?: number;
  version?: number;
  idempotency_key?: string;
  attribute?: AttributeDefinition;
  bindings?: AttributeBinding[];
  variant?: {
    product_id: string;
    sku: string;
    values: { attribute_id: string; value: string }[];
  };
  offer?: {
    gold?: GoldOfferSpec;
    purchase_cost_rial?: number;
    product_id?: string;
    variant_id?: string;
    store_id?: string;
    price?: number;
    regular_price?: number;
    stock?: number;
  };
  reauthentication?: { request_id: string; code: string };
  scope?: RoleScope;
  permissions?: string[];
  store_id?: string;
}

export interface BannerConfig {
  catalog_category_id?: string;
  placement?: "hero" | "promo";
  desktop_id: string;
  mobile_id: string;
  alt: string;
  link: string;
  enabled: boolean;
}
export interface Banner {
  id: string;
  name: string;
  version: number;
  draft: BannerConfig;
  published?: { config: BannerConfig; revision: number };
}
export interface BannerList {
  banners: Banner[];
  can_edit: boolean;
  policy: {
    max_bytes: number;
    max_dimension: number;
    max_pixels: number;
    content_types: string[];
  };
}

export type ProductQAStatus = "pending" | "approved" | "rejected";

interface ProductQAContent {
  id: string;
  text: string;
  status: ProductQAStatus;
  removed_at?: string;
}

export interface ProductQAQuestion extends ProductQAContent {
  product_id?: string;
  product_name?: string;
  can_reply?: boolean;
  answers: ProductQAContent[];
  version: number;
}

export interface ProductQAPage {
  questions: ProductQAQuestion[];
  next_cursor?: number;
  can_reply: boolean;
}

export type ProductQAMutation =
  | { action: "reply"; text: string; version: number }
  | { action: "edit"; answer_id?: string; text: string; version: number }
  | { action: "remove"; answer_id?: string; version: number }
  | {
      action: "moderate";
      answer_id?: string;
      status: "approved" | "rejected";
      version: number;
    };

export type ProductReviewStatus = "pending" | "approved" | "rejected";
export type ReviewAction = "approve" | "reject" | "publish_reply";
export type AdminProductReview = {
  id: string;
  product_id: string;
  product_name: string;
  status: ProductReviewStatus;
  name?: string;
  anonymous: boolean;
  text: string;
  rating: number;
  created_at: string;
  version: number;
  rejection_reason?: string;
  can_reply?: boolean;
  reply?: string;
};
