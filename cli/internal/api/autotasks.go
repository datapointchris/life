package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// AutoTask mirrors the autotasks JSON — a recurring task template the scheduler
// uses to spawn tasks. The scheduler owns the run bookkeeping
// (first_run_date/last_run_date/run_count), so no input carries it. notes is nullable.
//
// WindowDays is the window each copy gets, nil meaning the category's. Anchor is
// "completion" (the next copy counts from the later of the last close and the
// last run) or "calendar" (fixed steps from the first run).
type AutoTask struct {
	ID            int       `json:"id"`
	Name          string    `json:"name"`
	Category      string    `json:"category"`
	Notes         *string   `json:"notes"`
	Frequency     string    `json:"frequency"`
	WindowDays    *int      `json:"window_days"`
	Anchor        string    `json:"anchor"`
	MaxConcurrent int       `json:"max_concurrent"`
	FirstRunDate  time.Time `json:"first_run_date"`
	LastRunDate   time.Time `json:"last_run_date"`
	RunCount      int       `json:"run_count"`
}

// ListAutoTasks returns recurring task templates, most recently run first
// (GET /autotasks). A nil limit fetches all; a non-nil limit caps the count.
func (c *Client) ListAutoTasks(ctx context.Context, limit *int) ([]AutoTask, error) {
	params := url.Values{}
	applyLimit(params, limit)
	var autotasks []AutoTask
	if err := c.get(ctx, withQuery("/autotasks", params), &autotasks); err != nil {
		return nil, err
	}
	return autotasks, nil
}

// GetAutoTask returns a single recurring task template (GET /autotasks/{id}).
// Missing is 404.
func (c *Client) GetAutoTask(ctx context.Context, id int) (AutoTask, error) {
	var autotask AutoTask
	if err := c.get(ctx, fmt.Sprintf("/autotasks/%d", id), &autotask); err != nil {
		return AutoTask{}, err
	}
	return autotask, nil
}

// AutoTaskVocabulary holds the frequencies and anchors that a template accepts.
type AutoTaskVocabulary struct {
	Frequency []string `json:"frequency"`
	Anchor    []string `json:"anchor"`
}

// GetAutoTaskVocabulary returns the frequencies and anchors (GET /autotasks/vocabulary).
func (c *Client) GetAutoTaskVocabulary(ctx context.Context) (AutoTaskVocabulary, error) {
	var vocabulary AutoTaskVocabulary
	if err := c.get(ctx, "/autotasks/vocabulary", &vocabulary); err != nil {
		return AutoTaskVocabulary{}, err
	}
	return vocabulary, nil
}

// AutoTaskCreateInput is the body for POST /autotasks. A nil WindowDays takes the category's window.
type AutoTaskCreateInput struct {
	Name          string  `json:"name"`
	Category      string  `json:"category"`
	Frequency     string  `json:"frequency"`
	Notes         *string `json:"notes,omitempty"`
	WindowDays    *int    `json:"window_days,omitempty"`
	Anchor        *string `json:"anchor,omitempty"`
	MaxConcurrent *int    `json:"max_concurrent,omitempty"`
}

// AutoTaskUpdateInput is a partial update (PATCH /autotasks/{id}).
type AutoTaskUpdateInput struct {
	Name          *string `json:"name,omitempty"`
	Category      *string `json:"category,omitempty"`
	Frequency     *string `json:"frequency,omitempty"`
	Notes         *string `json:"notes,omitempty"`
	WindowDays    *int    `json:"window_days,omitempty"`
	Anchor        *string `json:"anchor,omitempty"`
	MaxConcurrent *int    `json:"max_concurrent,omitempty"`
}

// CreateAutoTask adds a recurring task template (POST /autotasks).
func (c *Client) CreateAutoTask(ctx context.Context, in AutoTaskCreateInput) (AutoTask, error) {
	var autotask AutoTask
	if err := c.send(ctx, http.MethodPost, "/autotasks", in, &autotask); err != nil {
		return AutoTask{}, err
	}
	return autotask, nil
}

// UpdateAutoTask applies a partial update, sending each field in clear as null.
func (c *Client) UpdateAutoTask(ctx context.Context, id int, in AutoTaskUpdateInput, clear []string) (AutoTask, error) {
	body, err := mergeClearNulls(in, clear)
	if err != nil {
		return AutoTask{}, err
	}
	var autotask AutoTask
	if err := c.send(ctx, http.MethodPatch, fmt.Sprintf("/autotasks/%d", id), body, &autotask); err != nil {
		return AutoTask{}, err
	}
	return autotask, nil
}

// DeleteAutoTask removes a template (DELETE /autotasks/{id} → 204). Tasks it already spawned stay.
func (c *Client) DeleteAutoTask(ctx context.Context, id int) error {
	return c.send(ctx, http.MethodDelete, fmt.Sprintf("/autotasks/%d", id), nil, nil)
}
