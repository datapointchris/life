package api

import (
	"context"
	"fmt"
	"net/http"
)

// MoneyWasted is one purchase that went to waste. Both dates are days, kept as YYYY-MM-DD strings.
type MoneyWasted struct {
	ID            int     `json:"id"`
	Item          string  `json:"item"`
	Amount        float64 `json:"amount"`
	DatePurchased *string `json:"date_purchased"`
	DateWasted    string  `json:"date_wasted"`
	Notes         *string `json:"notes"`
}

// MoneyWastedCreateInput is the body for POST /money-wasted.
type MoneyWastedCreateInput struct {
	Item          string  `json:"item"`
	Amount        float64 `json:"amount"`
	DatePurchased *string `json:"date_purchased,omitempty"`
	DateWasted    string  `json:"date_wasted"`
	Notes         *string `json:"notes,omitempty"`
}

// MoneyWastedUpdateInput is a partial update (PATCH /money-wasted/{id}).
type MoneyWastedUpdateInput struct {
	Item          *string  `json:"item,omitempty"`
	Amount        *float64 `json:"amount,omitempty"`
	DatePurchased *string  `json:"date_purchased,omitempty"`
	DateWasted    *string  `json:"date_wasted,omitempty"`
	Notes         *string  `json:"notes,omitempty"`
}

// ListMoneyWasted returns every entry (GET /money-wasted).
func (c *Client) ListMoneyWasted(ctx context.Context) ([]MoneyWasted, error) {
	var entries []MoneyWasted
	if err := c.get(ctx, "/money-wasted", &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// GetMoneyWasted returns one entry (GET /money-wasted/{id}). Missing is 404.
func (c *Client) GetMoneyWasted(ctx context.Context, id int) (MoneyWasted, error) {
	var entry MoneyWasted
	if err := c.get(ctx, fmt.Sprintf("/money-wasted/%d", id), &entry); err != nil {
		return MoneyWasted{}, err
	}
	return entry, nil
}

// CreateMoneyWasted records an entry (POST /money-wasted).
func (c *Client) CreateMoneyWasted(ctx context.Context, in MoneyWastedCreateInput) (MoneyWasted, error) {
	var entry MoneyWasted
	if err := c.send(ctx, http.MethodPost, "/money-wasted", in, &entry); err != nil {
		return MoneyWasted{}, err
	}
	return entry, nil
}

// UpdateMoneyWasted applies a partial update, sending each field in clear as null.
func (c *Client) UpdateMoneyWasted(ctx context.Context, id int, in MoneyWastedUpdateInput, clear []string) (MoneyWasted, error) {
	body, err := mergeClearNulls(in, clear)
	if err != nil {
		return MoneyWasted{}, err
	}
	var entry MoneyWasted
	if err := c.send(ctx, http.MethodPatch, fmt.Sprintf("/money-wasted/%d", id), body, &entry); err != nil {
		return MoneyWasted{}, err
	}
	return entry, nil
}

// DeleteMoneyWasted removes an entry (DELETE /money-wasted/{id} → 204).
func (c *Client) DeleteMoneyWasted(ctx context.Context, id int) error {
	return c.send(ctx, http.MethodDelete, fmt.Sprintf("/money-wasted/%d", id), nil, nil)
}
