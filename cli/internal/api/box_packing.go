package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// Box is one packed box. Essential, Warm and Liquid follow its items: any item carrying one sets it.
type Box struct {
	ID        int       `json:"id"`
	Number    *int      `json:"number"`
	Name      string    `json:"name"`
	Size      string    `json:"size"`
	Essential bool      `json:"essential"`
	Warm      bool      `json:"warm"`
	Liquid    bool      `json:"liquid"`
	Items     []BoxItem `json:"items"`
}

// BoxItem is one thing packed. BoxID is nil for an item in no box.
type BoxItem struct {
	ID        int    `json:"id"`
	BoxID     *int   `json:"box_id"`
	Name      string `json:"name"`
	Essential bool   `json:"essential"`
	Warm      bool   `json:"warm"`
	Liquid    bool   `json:"liquid"`
}

// BoxInput is the body for creating a box, and a partial update for editing one.
type BoxInput struct {
	Name      *string `json:"name,omitempty"`
	Number    *int    `json:"number,omitempty"`
	Size      *string `json:"size,omitempty"`
	Essential *bool   `json:"essential,omitempty"`
	Warm      *bool   `json:"warm,omitempty"`
	Liquid    *bool   `json:"liquid,omitempty"`
}

// BoxItemInput is the body for creating an item, and a partial update for editing one.
type BoxItemInput struct {
	BoxID     *int    `json:"box_id,omitempty"`
	Name      *string `json:"name,omitempty"`
	Essential *bool   `json:"essential,omitempty"`
	Warm      *bool   `json:"warm,omitempty"`
	Liquid    *bool   `json:"liquid,omitempty"`
}

// BoxItemMatch is one item a search found, with the box that holds it.
type BoxItemMatch struct {
	Box  Box     `json:"box"`
	Item BoxItem `json:"item"`
}

// UnmarshalJSON reads the API's [box, item] pair.
func (m *BoxItemMatch) UnmarshalJSON(data []byte) error {
	var pair [2]json.RawMessage
	if err := json.Unmarshal(data, &pair); err != nil {
		return err
	}
	if err := json.Unmarshal(pair[0], &m.Box); err != nil {
		return err
	}
	return json.Unmarshal(pair[1], &m.Item)
}

// BoxVocabulary holds the sizes that a box accepts.
type BoxVocabulary struct {
	Size []string `json:"size"`
}

// SearchBoxItems returns each boxed item whose name holds q, with its box (GET /box-packing/search).
func (c *Client) SearchBoxItems(ctx context.Context, q string) ([]BoxItemMatch, error) {
	var matches []BoxItemMatch
	if err := c.get(ctx, withQuery("/box-packing/search", url.Values{"q": {q}}), &matches); err != nil {
		return nil, err
	}
	return matches, nil
}

// GetBoxVocabulary returns the box sizes (GET /box-packing/vocabulary).
func (c *Client) GetBoxVocabulary(ctx context.Context) (BoxVocabulary, error) {
	var vocabulary BoxVocabulary
	if err := c.get(ctx, "/box-packing/vocabulary", &vocabulary); err != nil {
		return BoxVocabulary{}, err
	}
	return vocabulary, nil
}

// ListBoxes returns boxes by number (GET /box-packing/boxes). A nil limit fetches all.
func (c *Client) ListBoxes(ctx context.Context, limit *int) ([]Box, error) {
	params := url.Values{}
	applyLimit(params, limit)
	var boxes []Box
	if err := c.get(ctx, withQuery("/box-packing/boxes", params), &boxes); err != nil {
		return nil, err
	}
	return boxes, nil
}

// GetBox returns one box with its items (GET /box-packing/boxes/{id}). Missing is 404.
func (c *Client) GetBox(ctx context.Context, id int) (Box, error) {
	var box Box
	if err := c.get(ctx, fmt.Sprintf("/box-packing/boxes/%d", id), &box); err != nil {
		return Box{}, err
	}
	return box, nil
}

// CreateBox records a box (POST /box-packing/boxes).
func (c *Client) CreateBox(ctx context.Context, in BoxInput) (Box, error) {
	var box Box
	if err := c.send(ctx, http.MethodPost, "/box-packing/boxes", in, &box); err != nil {
		return Box{}, err
	}
	return box, nil
}

// UpdateBox applies a partial update (PATCH /box-packing/boxes/{id}).
func (c *Client) UpdateBox(ctx context.Context, id int, in BoxInput) (Box, error) {
	var box Box
	if err := c.send(ctx, http.MethodPatch, fmt.Sprintf("/box-packing/boxes/%d", id), in, &box); err != nil {
		return Box{}, err
	}
	return box, nil
}

// DeleteBox removes a box (DELETE /box-packing/boxes/{id} → 204). Its items stay, in no box.
func (c *Client) DeleteBox(ctx context.Context, id int) error {
	return c.send(ctx, http.MethodDelete, fmt.Sprintf("/box-packing/boxes/%d", id), nil, nil)
}

// ListBoxItems returns items by name (GET /box-packing/items). A nil limit fetches all.
func (c *Client) ListBoxItems(ctx context.Context, limit *int) ([]BoxItem, error) {
	params := url.Values{}
	applyLimit(params, limit)
	var items []BoxItem
	if err := c.get(ctx, withQuery("/box-packing/items", params), &items); err != nil {
		return nil, err
	}
	return items, nil
}

// ListOrphanBoxItems returns the items in no box (GET /box-packing/items/orphans).
func (c *Client) ListOrphanBoxItems(ctx context.Context) ([]BoxItem, error) {
	var items []BoxItem
	if err := c.get(ctx, "/box-packing/items/orphans", &items); err != nil {
		return nil, err
	}
	return items, nil
}

// GetBoxItem returns one item (GET /box-packing/items/{id}). Missing is 404.
func (c *Client) GetBoxItem(ctx context.Context, id int) (BoxItem, error) {
	var item BoxItem
	if err := c.get(ctx, fmt.Sprintf("/box-packing/items/%d", id), &item); err != nil {
		return BoxItem{}, err
	}
	return item, nil
}

// CreateBoxItem packs an item into a box (POST /box-packing/items).
func (c *Client) CreateBoxItem(ctx context.Context, in BoxItemInput) (BoxItem, error) {
	var item BoxItem
	if err := c.send(ctx, http.MethodPost, "/box-packing/items", in, &item); err != nil {
		return BoxItem{}, err
	}
	return item, nil
}

// UpdateBoxItem applies a partial update. A new BoxID moves the item.
func (c *Client) UpdateBoxItem(ctx context.Context, id int, in BoxItemInput) (BoxItem, error) {
	var item BoxItem
	if err := c.send(ctx, http.MethodPatch, fmt.Sprintf("/box-packing/items/%d", id), in, &item); err != nil {
		return BoxItem{}, err
	}
	return item, nil
}

// DeleteBoxItem removes an item (DELETE /box-packing/items/{id} → 204).
func (c *Client) DeleteBoxItem(ctx context.Context, id int) error {
	return c.send(ctx, http.MethodDelete, fmt.Sprintf("/box-packing/items/%d", id), nil, nil)
}
