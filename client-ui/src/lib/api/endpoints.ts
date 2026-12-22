import { api, type ApiClient } from './client';
import { apiPath } from './config';
import type {
  Address,
  AddressInput,
  AddressListResponse,
  AddressUpdateRequest,
  AuthSession,
  CancelOrderRequest,
  Cart,
  CartAddRequest,
  CartUpdateRequest,
  Category,
  ChangePasswordRequest,
  ContactCreateResponse,
  ContactRequest,
  CreatePaymentRequest,
  DeleteAccountRequest,
  ForgotPasswordRequest,
  ListEnvelope,
  LoginRequest,
  MessageResponse,
  Order,
  OrderListQuery,
  OrderListResponse,
  OrderPaymentData,
  OrderRequest,
  PaymentIntent,
  PaymentListResponse,
  PaymentVerifyRequest,
  PopularItem,
  PreferencesRequest,
  PricingOptions,
  ProductCollectionResponse,
  ProductDetail,
  ProductListQuery,
  ProductListResponse,
  Quote,
  QuoteRequest,
  RegisterRequest,
  RegisterResponse,
  ResendVerificationRequest,
  ResetPasswordRequest,
  SessionListResponse,
  SiteConfig,
  Topping,
  Tracking,
  UpdateUserRequest,
  User,
  VerifyEmailRequest,
} from './types';

/**
 * Typed endpoint helpers built on {@link ApiClient}. Public/customer storefront
 * surface only; admin endpoints are intentionally left for a later admin UI.
 * Single-resource endpoints unwrap `{ data }`; list endpoints return the full
 * envelope so pagination/count `meta` stays available.
 */
export function createEndpoints(client: ApiClient) {
  const path = (endpoint: string) => apiPath(endpoint);

  return {
    auth: {
      async register(body: RegisterRequest): Promise<RegisterResponse['data']> {
        return client.requestData<RegisterResponse['data']>(path('/auth/register'), {
          method: 'POST',
          body,
          auth: false,
        });
      },
      async login(body: LoginRequest): Promise<AuthSession> {
        const session = await client.requestData<AuthSession>(path('/auth/login'), {
          method: 'POST',
          body,
          auth: false,
        });
        client.setAccessToken(session.accessToken);
        return session;
      },
      async refresh(): Promise<AuthSession | null> {
        return client.refreshSession();
      },
      async logout(): Promise<void> {
        try {
          await client.request<void>(path('/auth/logout'), { method: 'POST' });
        } finally {
          client.setAccessToken(null);
        }
      },
      async me(): Promise<User> {
        return client.requestData<User>(path('/auth/me'));
      },
      async verifyEmail(body: VerifyEmailRequest): Promise<AuthSession> {
        const session = await client.requestData<AuthSession>(path('/auth/verify-email'), {
          method: 'POST',
          body,
          auth: false,
        });
        client.setAccessToken(session.accessToken);
        return session;
      },
      async resendVerification(body: ResendVerificationRequest): Promise<MessageResponse['data']> {
        return client.requestData<MessageResponse['data']>(path('/auth/resend-verification'), {
          method: 'POST',
          body,
          auth: false,
        });
      },
      async forgotPassword(body: ForgotPasswordRequest): Promise<MessageResponse['data']> {
        return client.requestData<MessageResponse['data']>(path('/auth/forgot-password'), {
          method: 'POST',
          body,
          auth: false,
        });
      },
      async resetPassword(body: ResetPasswordRequest): Promise<void> {
        return client.request<void>(path('/auth/reset-password'), {
          method: 'POST',
          body,
          auth: false,
        });
      },
      async changePassword(body: ChangePasswordRequest): Promise<void> {
        return client.request<void>(path('/auth/change-password'), { method: 'POST', body });
      },
      async listSessions(): Promise<SessionListResponse> {
        return client.request<SessionListResponse>(path('/auth/sessions'));
      },
      async revokeSession(sessionId: string): Promise<void> {
        return client.request<void>(path(`/auth/sessions/${encodeURIComponent(sessionId)}`), {
          method: 'DELETE',
        });
      },
    },

    users: {
      async me(): Promise<User> {
        return client.requestData<User>(path('/users/me'));
      },
      async updateMe(body: UpdateUserRequest): Promise<User> {
        return client.requestData<User>(path('/users/me'), { method: 'PATCH', body });
      },
      async updatePreferences(body: PreferencesRequest): Promise<User> {
        return client.requestData<User>(path('/users/me/preferences'), { method: 'PATCH', body });
      },
      async deleteMe(body: DeleteAccountRequest): Promise<void> {
        try {
          await client.request<void>(path('/users/me'), { method: 'DELETE', body });
        } finally {
          client.setAccessToken(null);
        }
      },
    },

    addresses: {
      async list(): Promise<AddressListResponse> {
        return client.request<AddressListResponse>(path('/addresses'));
      },
      async create(body: AddressInput): Promise<Address> {
        return client.requestData<Address>(path('/addresses'), { method: 'POST', body });
      },
      async get(id: string): Promise<Address> {
        return client.requestData<Address>(path(`/addresses/${encodeURIComponent(id)}`));
      },
      async update(id: string, body: AddressUpdateRequest): Promise<Address> {
        return client.requestData<Address>(path(`/addresses/${encodeURIComponent(id)}`), {
          method: 'PATCH',
          body,
        });
      },
      async remove(id: string): Promise<void> {
        return client.request<void>(path(`/addresses/${encodeURIComponent(id)}`), {
          method: 'DELETE',
        });
      },
      async setDefault(id: string): Promise<Address> {
        return client.requestData<Address>(
          path(`/addresses/${encodeURIComponent(id)}/default`),
          { method: 'PUT' },
        );
      },
    },

    catalog: {
      async getSiteConfig(): Promise<SiteConfig> {
        return client.requestData<SiteConfig>(path('/site/config'), { auth: false });
      },
      async listCategories(): Promise<ListEnvelope<Category>> {
        return client.request<ListEnvelope<Category>>(path('/menu/categories'), { auth: false });
      },
      async listProducts(query: ProductListQuery = {}): Promise<ProductListResponse> {
        return client.request<ProductListResponse>(path('/menu/products'), {
          auth: false,
          query: {
            category: query.category,
            diet: query.diet,
            q: query.q,
            sort: query.sort,
            availableOnly: query.availableOnly,
            page: query.page,
            limit: query.limit,
          },
        });
      },
      async getProduct(slug: string): Promise<ProductDetail> {
        return client.requestData<ProductDetail>(
          path(`/menu/products/${encodeURIComponent(slug)}`),
          { auth: false },
        );
      },
      async listPopular(diet: 'all' | 'veg' | 'non-veg' = 'all'): Promise<ListEnvelope<PopularItem>> {
        return client.request<ListEnvelope<PopularItem>>(path('/menu/popular'), {
          auth: false,
          query: { diet },
        });
      },
      async listRecommendations(
        query: { exclude?: string | string[]; limit?: number } = {},
      ): Promise<ProductCollectionResponse> {
        return client.request<ProductCollectionResponse>(path('/menu/recommendations'), {
          auth: false,
          query: { exclude: query.exclude, limit: query.limit },
        });
      },
      async listToppings(): Promise<ListEnvelope<Topping>> {
        return client.request<ListEnvelope<Topping>>(path('/menu/toppings'), { auth: false });
      },
      async listOptions(): Promise<PricingOptions> {
        return client.requestData<PricingOptions>(path('/menu/options'), { auth: false });
      },
    },

    pricing: {
      async quote(body: QuoteRequest): Promise<Quote> {
        return client.requestData<Quote>(path('/pricing/quote'), {
          method: 'POST',
          body,
          auth: false,
        });
      },
    },

    cart: {
      async get(): Promise<Cart> {
        return client.requestData<Cart>(path('/cart'));
      },
      async clear(): Promise<void> {
        return client.request<void>(path('/cart'), { method: 'DELETE' });
      },
      async addItem(body: CartAddRequest): Promise<Cart> {
        return client.requestData<Cart>(path('/cart/items'), { method: 'POST', body });
      },
      async updateItem(itemId: string, body: CartUpdateRequest): Promise<Cart> {
        return client.requestData<Cart>(path(`/cart/items/${encodeURIComponent(itemId)}`), {
          method: 'PATCH',
          body,
        });
      },
      async removeItem(itemId: string): Promise<Cart> {
        return client.requestData<Cart>(path(`/cart/items/${encodeURIComponent(itemId)}`), {
          method: 'DELETE',
        });
      },
    },

    orders: {
      async checkout(body: OrderRequest, idempotencyKey?: string): Promise<OrderPaymentData> {
        return client.requestData<OrderPaymentData>(path('/orders'), {
          method: 'POST',
          body,
          idempotencyKey,
        });
      },
      async list(query: OrderListQuery = {}): Promise<OrderListResponse> {
        return client.request<OrderListResponse>(path('/orders'), {
          query: { status: query.status, page: query.page, limit: query.limit },
        });
      },
      async active(): Promise<Order | null> {
        return client.requestData<Order | null>(path('/orders/active'));
      },
      async get(idOrNumber: string): Promise<Order> {
        return client.requestData<Order>(path(`/orders/${encodeURIComponent(idOrNumber)}`));
      },
      async tracking(idOrNumber: string): Promise<Tracking> {
        return client.requestData<Tracking>(
          path(`/orders/${encodeURIComponent(idOrNumber)}/tracking`),
        );
      },
      async cancel(idOrNumber: string, body: CancelOrderRequest = {}): Promise<Order> {
        return client.requestData<Order>(
          path(`/orders/${encodeURIComponent(idOrNumber)}/cancel`),
          { method: 'POST', body },
        );
      },
      async reorder(idOrNumber: string): Promise<Cart> {
        return client.requestData<Cart>(
          path(`/orders/${encodeURIComponent(idOrNumber)}/reorder`),
          { method: 'POST' },
        );
      },
      async listPayments(idOrNumber: string): Promise<PaymentListResponse> {
        return client.request<PaymentListResponse>(
          path(`/orders/${encodeURIComponent(idOrNumber)}/payments`),
        );
      },
      async createPaymentIntent(
        idOrNumber: string,
        body: CreatePaymentRequest = { provider: 'mock' },
        idempotencyKey?: string,
      ): Promise<PaymentIntent> {
        return client.requestData<PaymentIntent>(
          path(`/orders/${encodeURIComponent(idOrNumber)}/payments`),
          { method: 'POST', body, idempotencyKey },
        );
      },
      async verifyPayment(
        idOrNumber: string,
        body: PaymentVerifyRequest,
      ): Promise<OrderPaymentData> {
        return client.requestData<OrderPaymentData>(
          path(`/orders/${encodeURIComponent(idOrNumber)}/payments/verify`),
          { method: 'POST', body },
        );
      },
    },

    contact: {
      async submit(body: ContactRequest): Promise<ContactCreateResponse['data']> {
        return client.requestData<ContactCreateResponse['data']>(path('/contact'), {
          method: 'POST',
          body,
          auth: false,
        });
      },
    },
  };
}

/** Shared typed endpoint helpers bound to the default `api` client. */
export const endpoints = createEndpoints(api);
