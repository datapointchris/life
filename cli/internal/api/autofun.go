package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// AutoFun is one item on the fun list, which the scheduler turns into tasks. CompletedDate is set once it is done.
type AutoFun struct {
	ID            int        `json:"id"`
	Name          string     `json:"name"`
	Notes         *string    `json:"notes"`
	IsCompleted   bool       `json:"is_completed"`
	CompletedDate *time.Time `json:"completed_date"`
	AddedDate     time.Time  `json:"added_date"`
}

// AutoFunCreateInput is the body for POST /autofun.
type AutoFunCreateInput struct {
	Name  string  `json:"name"`
	Notes *string `json:"notes,omitempty"`
}

// AutoFunUpdateInput is a partial update (PATCH /autofun/{id}).
type AutoFunUpdateInput struct {
	Name  *string `json:"name,omitempty"`
	Notes *string `json:"notes,omitempty"`
}

// ListAutoFun returns the fun list (GET /autofun). A nil completed reads both done and not done.
func (c *Client) ListAutoFun(ctx context.Context, completed *bool) ([]AutoFun, error) {
	params := url.Values{}
	if completed != nil {
		params.Set("completed", strconv.FormatBool(*completed))
	}
	var items []AutoFun
	if err := c.get(ctx, withQuery("/autofun", params), &items); err != nil {
		return nil, err
	}
	return items, nil
}

// GetAutoFun returns one fun item (GET /autofun/{id}). Missing is 404.
func (c *Client) GetAutoFun(ctx context.Context, id int) (AutoFun, error) {
	var item AutoFun
	if err := c.get(ctx, fmt.Sprintf("/autofun/%d", id), &item); err != nil {
		return AutoFun{}, err
	}
	return item, nil
}

// CreateAutoFun adds a fun item (POST /autofun).
func (c *Client) CreateAutoFun(ctx context.Context, in AutoFunCreateInput) (AutoFun, error) {
	var item AutoFun
	if err := c.send(ctx, http.MethodPost, "/autofun", in, &item); err != nil {
		return AutoFun{}, err
	}
	return item, nil
}

// UpdateAutoFun applies a partial update, sending each field in clear as null.
func (c *Client) UpdateAutoFun(ctx context.Context, id int, in AutoFunUpdateInput, clear []string) (AutoFun, error) {
	body, err := mergeClearNulls(in, clear)
	if err != nil {
		return AutoFun{}, err
	}
	var item AutoFun
	if err := c.send(ctx, http.MethodPatch, fmt.Sprintf("/autofun/%d", id), body, &item); err != nil {
		return AutoFun{}, err
	}
	return item, nil
}

// DeleteAutoFun removes a fun item (DELETE /autofun/{id} → 204).
func (c *Client) DeleteAutoFun(ctx context.Context, id int) error {
	return c.send(ctx, http.MethodDelete, fmt.Sprintf("/autofun/%d", id), nil, nil)
}
