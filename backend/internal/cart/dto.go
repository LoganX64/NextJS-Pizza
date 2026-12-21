package cart

// Topping is one topping snapshot frozen onto a cart line.
type Topping struct {
	ID         *string `json:"id"`
	Slug       *string `json:"slug"`
	Name       string  `json:"name"`
	PricePaise int64   `json:"pricePaise"`
	IsVeg      *bool   `json:"isVeg"`
}

// ToppingDTO is an alias for Topping.
type ToppingDTO = Topping

// CartItem is one line in the authenticated user's server cart. Unavailable
// lines stay in the cart with IsAvailable=false and an UnavailableReason.
type CartItem struct {
	ID                string    `json:"id"`
	CustomizationKey  string    `json:"customizationKey"`
	ProductID         string    `json:"productId"`
	ProductSlug       string    `json:"productSlug"`
	Name              string    `json:"name"`
	ImageURL          string    `json:"imageUrl"`
	CategoryType      string    `json:"categoryType"`
	Size              *string   `json:"size"`
	Crust             *string   `json:"crust"`
	Toppings          []Topping `json:"toppings"`
	Quantity          int       `json:"quantity"`
	UnitPricePaise    int64     `json:"unitPricePaise"`
	LineTotalPaise    int64     `json:"lineTotalPaise"`
	IsAvailable       bool      `json:"isAvailable"`
	UnavailableReason *string   `json:"unavailableReason"`
}

// CartItemDTO is an alias for CartItem.
type CartItemDTO = CartItem

// CartWarning reports an unavailable line retained in the cart.
type CartWarning struct {
	Code    string `json:"code"`
	ItemID  string `json:"itemId"`
	Message string `json:"message"`
}

// CartWarningDTO is an alias for CartWarning.
type CartWarningDTO = CartWarning

// Cart is the authoritative server cart. Items and Warnings are always
// non-nil arrays. Totals are recomputed from one pricing snapshot.
type Cart struct {
	ID                         *string       `json:"id"`
	Items                      []CartItem    `json:"items"`
	ItemCount                  int           `json:"itemCount"`
	SubtotalPaise              int64         `json:"subtotalPaise"`
	DeliveryFeePaise           int64         `json:"deliveryFeePaise"`
	DiscountPaise              int64         `json:"discountPaise"`
	TaxPaise                   int64         `json:"taxPaise"`
	TotalPaise                 int64         `json:"totalPaise"`
	Currency                   string        `json:"currency"`
	FreeDeliveryThresholdPaise *int64        `json:"freeDeliveryThresholdPaise"`
	AmountToFreeDeliveryPaise  int64         `json:"amountToFreeDeliveryPaise"`
	MinOrderPaise              int64         `json:"minOrderPaise"`
	AmountToMinOrderPaise      int64         `json:"amountToMinOrderPaise"`
	Warnings                   []CartWarning `json:"warnings"`
	EstimatedDeliveryMinutes   int           `json:"estimatedDeliveryMinutes"`
	UpdatedAt                  string        `json:"updatedAt"`
}

// CartDTO is an alias for Cart.
type CartDTO = Cart

// CartAddRequest is the strict JSON body of POST /api/v1/cart/items.
type CartAddRequest struct {
	ProductID  string   `json:"productId"`
	Size       *string  `json:"size"`
	Crust      *string  `json:"crust"`
	ToppingIDs []string `json:"toppingIds"`
	Quantity   *int     `json:"quantity"`
}

// AddItemRequest is an alias for CartAddRequest.
type AddItemRequest = CartAddRequest

// CartUpdateRequest is the strict JSON body of PATCH /api/v1/cart/items/:itemId.
type CartUpdateRequest struct {
	Quantity *int `json:"quantity"`
}

// UpdateItemRequest is an alias for CartUpdateRequest.
type UpdateItemRequest = CartUpdateRequest
