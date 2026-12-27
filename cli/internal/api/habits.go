package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
)

// HabitCategory is a habit's category (a lookup row).
type HabitCategory struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	IsCurrent bool   `json:"is_current"`
}

// Habit mirrors the habits JSON. Category is the embedded category row; IsCurrent
// marks whether the habit is actively tracked. Minutes is how long one day's
// doing takes. It carries no omitempty, so --json prints null for a habit with
// none.
type Habit struct {
	ID         int           `json:"id"`
	Name       string        `json:"name"`
	CategoryID int           `json:"category_id"`
	Category   HabitCategory `json:"category"`
	IsCurrent  bool          `json:"is_current"`
	Minutes    *int          `json:"minutes"`
}

// HabitCompleted is a recorded completion of a habit on a day. CompleteDate is
// a YYYY-MM-DD string because time.Time's JSON decode requires RFC3339 and
// rejects a bare day.
type HabitCompleted struct {
	ID           int           `json:"id"`
	HabitID      *int          `json:"habit_id"`
	Name         string        `json:"name"`
	CategoryID   int           `json:"category_id"`
	Category     HabitCategory `json:"category"`
	CompleteDate string        `json:"complete_date"`
}

// HabitCreateInput is the body for creating a habit. Name and CategoryID are
// required; IsCurrent defaults to true server-side when omitted.
type HabitCreateInput struct {
	Name       string `json:"name"`
	CategoryID int    `json:"category_id"`
	IsCurrent  *bool  `json:"is_current,omitempty"`
	Minutes    *int   `json:"minutes,omitempty"`
}

// HabitUpdateInput is a partial update (PATCH /habits/{id}).
type HabitUpdateInput struct {
	Name       *string `json:"name,omitempty"`
	CategoryID *int    `json:"category_id,omitempty"`
	IsCurrent  *bool   `json:"is_current,omitempty"`
	Minutes    *int    `json:"minutes,omitempty"`
}

// HabitCompletedCreateInput records a completion (POST /habits/completed).
// CompleteDate is the YYYY-MM-DD day it was done. HabitID is optional —
// omitted, the completion is still recorded, just unlinkable to a live habit.
type HabitCompletedCreateInput struct {
	HabitID      *int   `json:"habit_id,omitempty"`
	Name         string `json:"name"`
	CategoryID   int    `json:"category_id"`
	CompleteDate string `json:"complete_date"`
}

// HabitsDay is one day's board: the habits still due, and the completions
// recorded that day. Date is a string because time.Time's JSON decode requires
// RFC3339 and rejects a bare day.
type HabitsDay struct {
	Date         string           `json:"date"`
	Timezone     string           `json:"timezone"`
	Due          []Habit          `json:"due"`
	Completed    []HabitCompleted `json:"completed"`
	CurrentTotal int              `json:"current_total"`
	Checklists   []HabitChecklist `json:"checklists"`
}

// GetHabitsDay returns one day's board (GET /habits/day). An empty day asks for
// today in the zone given. The client names the zone and the server names the
// day, so the two cannot disagree about where the day ends.
//
// zone is an IANA name. An empty one leaves the parameter off, and the server
// reads the day in the user's timezone preference.
func (c *Client) GetHabitsDay(ctx context.Context, day string, zone string) (HabitsDay, error) {
	params := url.Values{}
	if day != "" {
		params.Set("date", day)
	}
	if zone != "" {
		params.Set("timezone", zone)
	}
	path := "/habits/day"
	if encoded := params.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var board HabitsDay
	if err := c.get(ctx, path, &board); err != nil {
		return HabitsDay{}, err
	}
	return board, nil
}

// ListHabits returns habits (GET /habits). current filters to current-only
// (true) or non-current-only (false); nil returns all. limit caps the count.
func (c *Client) ListHabits(ctx context.Context, current *bool, limit *int) ([]Habit, error) {
	var habits []Habit
	if err := c.get(ctx, "/habits"+currentLimitQuery(current, limit), &habits); err != nil {
		return nil, err
	}
	return habits, nil
}

// GetHabit returns a single habit (GET /habits/{id}). Missing is 404.
func (c *Client) GetHabit(ctx context.Context, id int) (Habit, error) {
	var habit Habit
	if err := c.get(ctx, fmt.Sprintf("/habits/%d", id), &habit); err != nil {
		return Habit{}, err
	}
	return habit, nil
}

// CreateHabit creates a habit (POST /habits).
func (c *Client) CreateHabit(ctx context.Context, in HabitCreateInput) (Habit, error) {
	var habit Habit
	if err := c.send(ctx, http.MethodPost, "/habits", in, &habit); err != nil {
		return Habit{}, err
	}
	return habit, nil
}

// UpdateHabit applies a partial update (PATCH /habits/{id}), sending each field
// in clear as null.
func (c *Client) UpdateHabit(ctx context.Context, id int, in HabitUpdateInput, clear []string) (Habit, error) {
	body, err := mergeClearNulls(in, clear)
	if err != nil {
		return Habit{}, err
	}
	var habit Habit
	if err := c.send(ctx, http.MethodPatch, fmt.Sprintf("/habits/%d", id), body, &habit); err != nil {
		return Habit{}, err
	}
	return habit, nil
}

// DeleteHabit removes a habit (DELETE /habits/{id} → 204).
func (c *Client) DeleteHabit(ctx context.Context, id int) error {
	return c.send(ctx, http.MethodDelete, fmt.Sprintf("/habits/%d", id), nil, nil)
}

// ListHabitCategories returns habit categories (GET /habits/categories), with
// the same current/limit filters as habits.
func (c *Client) ListHabitCategories(ctx context.Context, current *bool, limit *int) ([]HabitCategory, error) {
	var categories []HabitCategory
	if err := c.get(ctx, "/habits/categories"+currentLimitQuery(current, limit), &categories); err != nil {
		return nil, err
	}
	return categories, nil
}

// CompleteHabit records a habit completion (POST /habits/completed).
func (c *Client) CompleteHabit(ctx context.Context, in HabitCompletedCreateInput) (HabitCompleted, error) {
	var completed HabitCompleted
	if err := c.send(ctx, http.MethodPost, "/habits/completed", in, &completed); err != nil {
		return HabitCompleted{}, err
	}
	return completed, nil
}

// GetCompletedHabit returns one completion (GET /habits/completed/{id}).
// Missing is 404.
func (c *Client) GetCompletedHabit(ctx context.Context, id int) (HabitCompleted, error) {
	var completed HabitCompleted
	if err := c.get(ctx, fmt.Sprintf("/habits/completed/%d", id), &completed); err != nil {
		return HabitCompleted{}, err
	}
	return completed, nil
}

// DeleteCompletedHabit removes one completion (DELETE /habits/completed/{id} → 204).
func (c *Client) DeleteCompletedHabit(ctx context.Context, id int) error {
	return c.send(ctx, http.MethodDelete, fmt.Sprintf("/habits/completed/%d", id), nil, nil)
}

// CompletionPick chooses which habit completions a list returns.
type CompletionPick int

const (
	// AllCompletions returns every completion inside the window.
	AllCompletions CompletionPick = iota
	// FirstCompletion returns only the earliest completion, ignoring the window.
	FirstCompletion
	// LastCompletion returns only the most recent completion, ignoring the window.
	LastCompletion
)

// ListCompletedHabits returns habit completions (GET /habits/completed) whose
// day falls in window, read in zone. FirstCompletion and LastCompletion ignore
// the window and return one completion from the whole history.
func (c *Client) ListCompletedHabits(ctx context.Context, window Window, zone DayZone, pick CompletionPick) ([]HabitCompleted, error) {
	params := url.Values{}
	applyDayWindow(params, window, zone)
	switch pick {
	case FirstCompletion:
		params.Set("first", "true")
	case LastCompletion:
		params.Set("last", "true")
	case AllCompletions:
	}
	path := "/habits/completed"
	if encoded := params.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var completed []HabitCompleted
	if err := c.get(ctx, path, &completed); err != nil {
		return nil, err
	}
	return completed, nil
}

// currentLimitQuery builds the shared ?current=&limit= query string for the
// habits and categories list endpoints.
func currentLimitQuery(current *bool, limit *int) string {
	params := url.Values{}
	if current != nil {
		params.Set("current", strconv.FormatBool(*current))
	}
	if limit != nil {
		params.Set("limit", strconv.Itoa(*limit))
	}
	if encoded := params.Encode(); encoded != "" {
		return "?" + encoded
	}
	return ""
}
