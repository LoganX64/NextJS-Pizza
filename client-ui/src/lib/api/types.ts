/**
 * Hand-written TypeScript mirrors of the Pizzaiolo OpenAPI schemas
 * (`backend/docs/openapi.yaml`). Keep in sync with the contract when endpoints
 * are wired into the storefront (see `backend/docs/frontend-wiring.md`).
 */

export type Currency = 'INR';

export type ProductCategoryType = 'pizza' | 'beverage' | 'side' | 'dessert';

export type OrderStatus =
  | 'pending_payment'
  | 'placed'
  | 'confirmed'
  | 'preparing'
  | 'out_for_delivery'
  | 'delivered'
  | 'cancelled';

export type PaymentStatus =
  | 'pending'
  | 'authorized'
  | 'paid'
  | 'failed'
  | 'refunded'
  | 'partially_refunded';

export type Gender = 'male' | 'female' | 'other';

export type Language = 'english' | 'hindi' | 'marathi';

export type UserRole = 'customer' | 'admin';

export type ContactSubject =
  | 'General enquiry'
  | 'Order support'
  | 'Catering & events'
  | 'Feedback'
  | 'Partnership';

// ---------------------------------------------------------------------------
// Envelopes and errors
// ---------------------------------------------------------------------------

export interface ApiEnvelope<T> {
  data: T;
}

export interface CountMeta {
  count?: number;
}

export interface PageMeta {
  page: number;
  limit: number;
  total: number;
  totalPages: number;
}

export interface ListEnvelope<T> {
  data: T[];
  meta?: CountMeta;
}

export interface PagedEnvelope<T> {
  data: T[];
  meta: PageMeta;
}

export interface ApiErrorDetail {
  field?: string;
  issue?: string;
}

export interface ApiErrorBody {
  code: string;
  message: string;
  details?: ApiErrorDetail[];
  requestId?: string;
}

export interface ApiErrorEnvelope {
  error: ApiErrorBody;
}

// ---------------------------------------------------------------------------
// Site config
// ---------------------------------------------------------------------------

export interface RestaurantInfo {
  name: string;
  tagline?: string;
  description?: string;
  phone: string;
  email: string;
  addressLine1?: string;
  addressLine2?: string | null;
  city?: string;
  state?: string;
  postalCode?: string;
  country?: string;
  latitude?: number | null;
  longitude?: number | null;
  currency: Currency;
  timezone: string;
}

export interface OpeningHour {
  dayOfWeek: number;
  dayLabel?: string;
  opensAt?: string | null;
  closesAt?: string | null;
  isClosed: boolean;
}

export interface SiteConfig {
  restaurant: RestaurantInfo;
  openingHours: OpeningHour[];
  currency: Currency;
  deliveryFeePaise: number;
  freeDeliveryThresholdPaise?: number | null;
  minOrderPaise: number;
  estimatedDeliveryMinutes: number;
  isAcceptingOrders: boolean;
  isOpenNow: boolean;
  socialLinks?: Record<string, string>;
}

export type SiteConfigResponse = ApiEnvelope<SiteConfig>;

// ---------------------------------------------------------------------------
// Users, auth and sessions
// ---------------------------------------------------------------------------

export interface User {
  id: string;
  fullName: string;
  email: string;
  phone?: string | null;
  gender?: Gender | null;
  avatarKey: string;
  role: UserRole;
  emailVerified: boolean;
  language: Language;
  notificationsEnabled: boolean;
  createdAt: string;
}

export type UserResponse = ApiEnvelope<User>;

export interface AuthSession {
  user: User;
  accessToken: string;
  /** Only returned for non-browser clients sending `X-Client-Type: native`. */
  refreshToken?: string;
  tokenType: 'Bearer';
  expiresIn: number;
}

export type AuthResponse = ApiEnvelope<AuthSession>;

export interface RegisterRequest {
  fullName: string;
  email: string;
  password: string;
  phone?: string | null;
  gender?: Gender | null;
  avatarKey?: string;
}

export interface RegisterResponse {
  data: {
    user: User;
    verificationRequired: true;
    resendAvailableInSeconds?: number;
  };
}

export interface LoginRequest {
  email: string;
  password: string;
  rememberMe?: boolean;
}

export interface RefreshRequest {
  /** Optional in browsers where the HttpOnly `refresh_token` cookie is present. */
  refreshToken?: string;
}

export interface VerifyEmailRequest {
  email: string;
  /** 6-digit code from the verification email. */
  code: string;
}

export interface ResendVerificationRequest {
  email: string;
}

export interface ForgotPasswordRequest {
  email: string;
}

export interface ResetPasswordRequest {
  token: string;
  newPassword: string;
}

export interface ChangePasswordRequest {
  currentPassword: string;
  newPassword: string;
}

export interface UpdateUserRequest {
  fullName?: string;
  phone?: string | null;
  gender?: Gender | null;
  avatarKey?: string;
}

export interface PreferencesRequest {
  notificationsEnabled?: boolean;
  language?: Language;
}

export interface DeleteAccountRequest {
  password: string;
}

export interface Session {
  id: string;
  userAgent?: string | null;
  ip?: string | null;
  current: boolean;
  createdAt: string;
  lastUsedAt?: string | null;
}

export type SessionListResponse = ListEnvelope<Session>;

export interface MessageResponse {
  data: {
    message: string;
  };
}

// ---------------------------------------------------------------------------
// Addresses
// ---------------------------------------------------------------------------

export interface AddressSnapshot {
  recipientName: string;
  phone: string;
  line1: string;
  line2?: string | null;
  city: string;
  state: string;
  postalCode: string;
  country: string;
}

export interface Address extends AddressSnapshot {
  id: string;
  label?: string | null;
  latitude?: number | null;
  longitude?: number | null;
  isDefault: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface AddressInput extends Omit<AddressSnapshot, 'country'> {
  label?: string | null;
  country?: string;
  latitude?: number | null;
  longitude?: number | null;
  isDefault?: boolean;
}

export type AddressUpdateRequest = Partial<AddressInput>;

export type AddressResponse = ApiEnvelope<Address>;
export type AddressListResponse = ListEnvelope<Address>;

// ---------------------------------------------------------------------------
// Catalog
// ---------------------------------------------------------------------------

export interface Category {
  id: string;
  slug: string;
  name: string;
  imageUrl?: string | null;
  sortOrder: number;
  kind: 'dynamic' | 'curated';
  isActive: boolean;
  productCount?: number;
}

export type CategoryListResponse = ListEnvelope<Category>;

export interface Product {
  id: string;
  slug: string;
  name: string;
  description: string;
  imageUrl: string;
  categoryType: ProductCategoryType;
  basePricePaise: number;
  isVeg?: boolean | null;
  shape?: 'round' | 'square' | null;
  isAvailable: boolean;
  isPopular: boolean;
  popularRank?: number | null;
  popularTag?: string | null;
  isRecommended: boolean;
  recommendationRank?: number | null;
  sortOrder?: number;
  categoryIds?: string[];
}

export interface SizeOption {
  id?: string | null;
  slug: string;
  label: string;
  priceDeltaPaise: number;
  sortOrder?: number;
  isActive?: boolean;
}

export interface CrustOption {
  id?: string | null;
  slug: string;
  label: string;
  priceDeltaPaise: number;
  sortOrder?: number;
  isActive?: boolean;
}

export interface Topping {
  id: string;
  slug: string;
  name: string;
  imageUrl?: string | null;
  pricePaise: number;
  isVeg?: boolean | null;
  isAvailable: boolean;
  sortOrder?: number;
}

export interface Customization {
  sizes: SizeOption[];
  crusts: CrustOption[];
  toppings: Topping[];
}

export interface ProductDetail extends Product {
  customization: Customization;
  allowedToppingIds?: string[];
}

export interface PopularItem {
  rank: number;
  tag: string;
  product: Product;
}

export interface PricingOptions {
  sizes: SizeOption[];
  crusts: CrustOption[];
}

export type ProductListResponse = PagedEnvelope<Product>;
export type ProductDetailResponse = ApiEnvelope<ProductDetail>;
export type PopularListResponse = ListEnvelope<PopularItem>;
export type ProductCollectionResponse = ListEnvelope<Product>;
export type ToppingListResponse = ListEnvelope<Topping>;
export type PricingOptionsResponse = ApiEnvelope<PricingOptions>;

export interface ProductListQuery {
  category?: string;
  diet?: 'veg' | 'non-veg';
  q?: string;
  sort?: 'popular' | 'price_asc' | 'price_desc' | 'name';
  availableOnly?: boolean;
  page?: number;
  limit?: number;
}

// ---------------------------------------------------------------------------
// Pricing and cart
// ---------------------------------------------------------------------------

export interface QuoteItemRequest {
  /** Product UUID or slug. */
  productId: string;
  /** Required for pizzas; omit/null for beverages, sides and desserts. */
  size?: string | null;
  /** Required for pizzas; omit/null for beverages, sides and desserts. */
  crust?: string | null;
  toppingIds?: string[];
  quantity: number;
}

export interface QuoteRequest {
  items: QuoteItemRequest[];
  couponCode?: string | null;
  address?: {
    postalCode?: string;
    city?: string;
  };
}

export interface ToppingSnapshot {
  id?: string | null;
  slug?: string | null;
  name: string;
  pricePaise: number;
  isVeg?: boolean | null;
}

export interface QuoteLine {
  productId: string;
  productSlug: string;
  name: string;
  imageUrl: string;
  categoryType: ProductCategoryType;
  size?: string | null;
  crust?: string | null;
  toppings: ToppingSnapshot[];
  quantity: number;
  unitPricePaise: number;
  lineTotalPaise: number;
  isAvailable: boolean;
  unavailableReason?: string | null;
}

export interface Quote {
  lines: QuoteLine[];
  subtotalPaise: number;
  deliveryFeePaise: number;
  discountPaise: number;
  taxPaise: number;
  totalPaise: number;
  currency: Currency;
  freeDeliveryThresholdPaise?: number | null;
  amountToFreeDeliveryPaise: number;
  minOrderPaise: number;
  amountToMinOrderPaise: number;
  estimatedDeliveryMinutes: number;
}

export type QuoteResponse = ApiEnvelope<Quote>;

export interface CartItem extends QuoteLine {
  id: string;
  customizationKey: string;
}

export interface CartWarning {
  code: 'PRODUCT_UNAVAILABLE' | 'TOPPING_UNAVAILABLE' | 'OPTION_UNAVAILABLE';
  itemId?: string | null;
  message: string;
}

export interface Cart {
  id?: string | null;
  items: CartItem[];
  itemCount: number;
  subtotalPaise: number;
  deliveryFeePaise: number;
  discountPaise: number;
  taxPaise: number;
  totalPaise: number;
  currency: Currency;
  freeDeliveryThresholdPaise?: number | null;
  amountToFreeDeliveryPaise: number;
  minOrderPaise: number;
  amountToMinOrderPaise: number;
  warnings: CartWarning[];
  estimatedDeliveryMinutes: number;
  updatedAt: string;
}

export type CartResponse = ApiEnvelope<Cart>;

export interface CartAddRequest {
  productId: string;
  size?: string | null;
  crust?: string | null;
  toppingIds?: string[];
  quantity?: number;
}

export interface CartUpdateRequest {
  /** 0 removes the line. */
  quantity: number;
}

// ---------------------------------------------------------------------------
// Orders and payments
// ---------------------------------------------------------------------------

export interface OrderItem {
  id: string;
  productId?: string | null;
  productSlug: string;
  name: string;
  imageUrl: string;
  categoryType: ProductCategoryType;
  isVeg?: boolean | null;
  size?: string | null;
  crust?: string | null;
  toppings: ToppingSnapshot[];
  basePricePaise: number;
  unitPricePaise: number;
  quantity: number;
  lineTotalPaise: number;
}

export interface OrderStatusHistory {
  id: string;
  fromStatus?: OrderStatus | null;
  toStatus: OrderStatus;
  note?: string | null;
  changedByUserId?: string | null;
  createdAt: string;
}

export interface TrackingStep {
  key: 'order_placed' | 'preparing' | 'on_the_way' | 'delivered';
  label: string;
  state: 'done' | 'active' | 'pending';
  completedAt?: string | null;
}

export interface Order {
  id: string;
  orderNumber: string;
  userId: string;
  status: OrderStatus;
  paymentStatus: PaymentStatus;
  paymentMethod: 'online';
  items: OrderItem[];
  address: AddressSnapshot;
  subtotalPaise: number;
  deliveryFeePaise: number;
  discountPaise: number;
  taxPaise: number;
  totalPaise: number;
  currency: Currency;
  specialInstructions?: string | null;
  placedAt?: string | null;
  confirmedAt?: string | null;
  estimatedDeliveryAt?: string | null;
  deliveredAt?: string | null;
  cancelledAt?: string | null;
  cancellationReason?: string | null;
  statusHistory?: OrderStatusHistory[];
  trackingSteps?: TrackingStep[];
  createdAt: string;
  updatedAt: string;
}

export interface OrderSummary {
  id: string;
  orderNumber: string;
  status: OrderStatus;
  paymentStatus: PaymentStatus;
  placedAt?: string | null;
  deliveredAt?: string | null;
  itemsPreview: string[];
  extraCount?: number;
  itemCount: number;
  totalPaise: number;
  currency: Currency;
  primaryImageUrl?: string | null;
  createdAt: string;
}

export interface Tracking {
  orderNumber: string;
  status: OrderStatus;
  statusLabel: string;
  estimatedDeliveryAt?: string | null;
  steps: TrackingStep[];
  history: OrderStatusHistory[];
}

export interface OrderRequest {
  items: QuoteItemRequest[];
  addressId?: string | null;
  deliveryAddress?: AddressInput | null;
  paymentMethod: 'online';
  specialInstructions?: string | null;
  couponCode?: string | null;
}

export interface CancelOrderRequest {
  reason?: string | null;
}

export interface CreatePaymentRequest {
  provider: 'mock';
}

export interface PaymentVerifyRequest {
  providerOrderId: string;
  providerPaymentId: string;
  signature: string;
}

export interface Payment {
  id: string;
  orderId: string;
  provider: 'mock';
  providerOrderId?: string | null;
  providerPaymentId?: string | null;
  amountPaise: number;
  currency: Currency;
  status: 'created' | 'authorized' | 'captured' | 'failed' | 'refunded' | 'partially_refunded';
  method?: string | null;
  failureReason?: string | null;
  createdAt: string;
}

export interface PaymentIntent {
  paymentId: string;
  provider: 'mock';
  providerOrderId: string;
  amountPaise: number;
  currency: Currency;
  publicKeyId: string;
}

export interface OrderPaymentData {
  order: Order;
  payment: Payment;
}

export type OrderPaymentResponse = ApiEnvelope<OrderPaymentData>;
export type PaymentIntentResponse = ApiEnvelope<PaymentIntent>;
export type PaymentListResponse = ListEnvelope<Payment>;
export type OrderResponse = ApiEnvelope<Order>;
export type OrderListResponse = PagedEnvelope<OrderSummary>;
export type ActiveOrderResponse = ApiEnvelope<Order | null>;
export type TrackingResponse = ApiEnvelope<Tracking>;

export interface OrderListQuery {
  status?: 'all' | 'active' | OrderStatus;
  page?: number;
  limit?: number;
}

// ---------------------------------------------------------------------------
// Contact
// ---------------------------------------------------------------------------

export interface ContactRequest {
  name: string;
  email: string;
  subject: ContactSubject;
  message: string;
}

export interface ContactCreateResponse {
  data: {
    id: string;
    status: 'new';
  };
}
