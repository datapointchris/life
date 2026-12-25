package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// CoffeeShop is one shop visited. DateVisited is a day, kept as a YYYY-MM-DD string.
type CoffeeShop struct {
	ID            int       `json:"id"`
	Name          string    `json:"name"`
	Address       *string   `json:"address"`
	City          *string   `json:"city"`
	State         *string   `json:"state"`
	Country       *string   `json:"country"`
	GoogleMapsURL *string   `json:"google_maps_url"`
	Website       *string   `json:"website"`
	Rating        *float64  `json:"rating"`
	Notes         *string   `json:"notes"`
	Review        *string   `json:"review"`
	DateVisited   *string   `json:"date_visited"`
	CreatedAt     time.Time `json:"created_at"`
}

// CoffeeShopInput is the body for creating a shop, and a partial update for editing one.
type CoffeeShopInput struct {
	Name          *string  `json:"name,omitempty"`
	Address       *string  `json:"address,omitempty"`
	City          *string  `json:"city,omitempty"`
	State         *string  `json:"state,omitempty"`
	Country       *string  `json:"country,omitempty"`
	GoogleMapsURL *string  `json:"google_maps_url,omitempty"`
	Website       *string  `json:"website,omitempty"`
	Rating        *float64 `json:"rating,omitempty"`
	Notes         *string  `json:"notes,omitempty"`
	Review        *string  `json:"review,omitempty"`
	DateVisited   *string  `json:"date_visited,omitempty"`
}

// CoffeeBean is one bag of beans. PurchaseDate is a day, kept as a YYYY-MM-DD string.
type CoffeeBean struct {
	ID             int       `json:"id"`
	Name           string    `json:"name"`
	Roaster        *string   `json:"roaster"`
	Origin         *string   `json:"origin"`
	Process        *string   `json:"process"`
	RoastLevel     *string   `json:"roast_level"`
	BrewMethod     *string   `json:"brew_method"`
	FlavorNotes    *string   `json:"flavor_notes"`
	Rating         *float64  `json:"rating"`
	Review         *string   `json:"review"`
	Notes          *string   `json:"notes"`
	Price          *float64  `json:"price"`
	PurchaseDate   *string   `json:"purchase_date"`
	CoffeeShopID   *int      `json:"coffee_shop_id"`
	PurchaseSource *string   `json:"purchase_source"`
	PurchaseURL    *string   `json:"purchase_url"`
	CreatedAt      time.Time `json:"created_at"`
}

// CoffeeBeanInput is the body for creating a bean, and a partial update for editing one.
type CoffeeBeanInput struct {
	Name           *string  `json:"name,omitempty"`
	Roaster        *string  `json:"roaster,omitempty"`
	Origin         *string  `json:"origin,omitempty"`
	Process        *string  `json:"process,omitempty"`
	RoastLevel     *string  `json:"roast_level,omitempty"`
	BrewMethod     *string  `json:"brew_method,omitempty"`
	FlavorNotes    *string  `json:"flavor_notes,omitempty"`
	Rating         *float64 `json:"rating,omitempty"`
	Review         *string  `json:"review,omitempty"`
	Notes          *string  `json:"notes,omitempty"`
	Price          *float64 `json:"price,omitempty"`
	PurchaseDate   *string  `json:"purchase_date,omitempty"`
	CoffeeShopID   *int     `json:"coffee_shop_id,omitempty"`
	PurchaseSource *string  `json:"purchase_source,omitempty"`
	PurchaseURL    *string  `json:"purchase_url,omitempty"`
}

// CoffeeBeanFilter narrows the bean list. An empty field leaves it unfiltered.
type CoffeeBeanFilter struct {
	RoastLevel   string
	BrewMethod   string
	CoffeeShopID *int
}

// CoffeeBeanVocabulary is every value a bean's roast level and brew method accept.
type CoffeeBeanVocabulary struct {
	RoastLevel []string `json:"roast_level"`
	BrewMethod []string `json:"brew_method"`
}

// ListCoffeeShops returns shops by name (GET /coffee/shops). An empty city reads every city.
func (c *Client) ListCoffeeShops(ctx context.Context, city string) ([]CoffeeShop, error) {
	params := url.Values{}
	if city != "" {
		params.Set("city", city)
	}
	var shops []CoffeeShop
	if err := c.get(ctx, withQuery("/coffee/shops", params), &shops); err != nil {
		return nil, err
	}
	return shops, nil
}

// GetCoffeeShop returns one shop (GET /coffee/shops/{id}). Missing is 404.
func (c *Client) GetCoffeeShop(ctx context.Context, id int) (CoffeeShop, error) {
	var shop CoffeeShop
	if err := c.get(ctx, fmt.Sprintf("/coffee/shops/%d", id), &shop); err != nil {
		return CoffeeShop{}, err
	}
	return shop, nil
}

// CreateCoffeeShop records a shop (POST /coffee/shops).
func (c *Client) CreateCoffeeShop(ctx context.Context, in CoffeeShopInput) (CoffeeShop, error) {
	var shop CoffeeShop
	if err := c.send(ctx, http.MethodPost, "/coffee/shops", in, &shop); err != nil {
		return CoffeeShop{}, err
	}
	return shop, nil
}

// UpdateCoffeeShop applies a partial update, sending each field in clear as null.
func (c *Client) UpdateCoffeeShop(ctx context.Context, id int, in CoffeeShopInput, clear []string) (CoffeeShop, error) {
	body, err := mergeClearNulls(in, clear)
	if err != nil {
		return CoffeeShop{}, err
	}
	var shop CoffeeShop
	if err := c.send(ctx, http.MethodPatch, fmt.Sprintf("/coffee/shops/%d", id), body, &shop); err != nil {
		return CoffeeShop{}, err
	}
	return shop, nil
}

// DeleteCoffeeShop removes a shop (DELETE /coffee/shops/{id} → 204). Its beans keep their rows with no shop.
func (c *Client) DeleteCoffeeShop(ctx context.Context, id int) error {
	return c.send(ctx, http.MethodDelete, fmt.Sprintf("/coffee/shops/%d", id), nil, nil)
}

// ListCoffeeBeans returns beans by name (GET /coffee/beans).
func (c *Client) ListCoffeeBeans(ctx context.Context, filter CoffeeBeanFilter) ([]CoffeeBean, error) {
	params := url.Values{}
	if filter.RoastLevel != "" {
		params.Set("roast_level", filter.RoastLevel)
	}
	if filter.BrewMethod != "" {
		params.Set("brew_method", filter.BrewMethod)
	}
	if filter.CoffeeShopID != nil {
		params.Set("coffee_shop_id", strconv.Itoa(*filter.CoffeeShopID))
	}
	var beans []CoffeeBean
	if err := c.get(ctx, withQuery("/coffee/beans", params), &beans); err != nil {
		return nil, err
	}
	return beans, nil
}

// GetCoffeeBean returns one bean (GET /coffee/beans/{id}). Missing is 404.
func (c *Client) GetCoffeeBean(ctx context.Context, id int) (CoffeeBean, error) {
	var bean CoffeeBean
	if err := c.get(ctx, fmt.Sprintf("/coffee/beans/%d", id), &bean); err != nil {
		return CoffeeBean{}, err
	}
	return bean, nil
}

// CreateCoffeeBean records a bean (POST /coffee/beans).
func (c *Client) CreateCoffeeBean(ctx context.Context, in CoffeeBeanInput) (CoffeeBean, error) {
	var bean CoffeeBean
	if err := c.send(ctx, http.MethodPost, "/coffee/beans", in, &bean); err != nil {
		return CoffeeBean{}, err
	}
	return bean, nil
}

// UpdateCoffeeBean applies a partial update, sending each field in clear as null.
func (c *Client) UpdateCoffeeBean(ctx context.Context, id int, in CoffeeBeanInput, clear []string) (CoffeeBean, error) {
	body, err := mergeClearNulls(in, clear)
	if err != nil {
		return CoffeeBean{}, err
	}
	var bean CoffeeBean
	if err := c.send(ctx, http.MethodPatch, fmt.Sprintf("/coffee/beans/%d", id), body, &bean); err != nil {
		return CoffeeBean{}, err
	}
	return bean, nil
}

// DeleteCoffeeBean removes a bean (DELETE /coffee/beans/{id} → 204).
func (c *Client) DeleteCoffeeBean(ctx context.Context, id int) error {
	return c.send(ctx, http.MethodDelete, fmt.Sprintf("/coffee/beans/%d", id), nil, nil)
}

// GetCoffeeBeanVocabulary returns the roast levels and brew methods (GET /coffee/beans/vocabulary).
func (c *Client) GetCoffeeBeanVocabulary(ctx context.Context) (CoffeeBeanVocabulary, error) {
	var vocabulary CoffeeBeanVocabulary
	if err := c.get(ctx, "/coffee/beans/vocabulary", &vocabulary); err != nil {
		return CoffeeBeanVocabulary{}, err
	}
	return vocabulary, nil
}
