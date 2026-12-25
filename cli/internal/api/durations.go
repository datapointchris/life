package api

import (
	"context"
	"fmt"
	"net/http"
)

// Duration is a named span of days, open while EndDate is nil. Days are YYYY-MM-DD strings.
type Duration struct {
	ID            int            `json:"id"`
	Name          string         `json:"name"`
	StartDate     string         `json:"start_date"`
	EndDate       *string        `json:"end_date"`
	Notes         *string        `json:"notes"`
	Color         *string        `json:"color"`
	DurationNotes []DurationNote `json:"duration_notes"`
}

// DurationNote is one dated note on a duration.
type DurationNote struct {
	ID         int    `json:"id"`
	DurationID int    `json:"duration_id"`
	Date       string `json:"date"`
	Content    string `json:"content"`
}

// DurationCreateInput is the body for POST /durations.
type DurationCreateInput struct {
	Name      string  `json:"name"`
	StartDate string  `json:"start_date"`
	EndDate   *string `json:"end_date,omitempty"`
	Notes     *string `json:"notes,omitempty"`
	Color     *string `json:"color,omitempty"`
}

// DurationUpdateInput is a partial update (PATCH /durations/{id}).
type DurationUpdateInput struct {
	Name      *string `json:"name,omitempty"`
	StartDate *string `json:"start_date,omitempty"`
	EndDate   *string `json:"end_date,omitempty"`
	Notes     *string `json:"notes,omitempty"`
	Color     *string `json:"color,omitempty"`
}

// DurationNoteCreateInput is the body for POST /durations/{id}/notes.
type DurationNoteCreateInput struct {
	Date    string `json:"date"`
	Content string `json:"content"`
}

// DurationNoteUpdateInput is a partial update (PATCH /durations/{id}/notes/{note_id}).
type DurationNoteUpdateInput struct {
	Date    *string `json:"date,omitempty"`
	Content *string `json:"content,omitempty"`
}

// ListDurations returns every duration with its notes (GET /durations).
func (c *Client) ListDurations(ctx context.Context) ([]Duration, error) {
	var durations []Duration
	if err := c.get(ctx, "/durations", &durations); err != nil {
		return nil, err
	}
	return durations, nil
}

// GetDuration returns one duration with its notes (GET /durations/{id}). Missing is 404.
func (c *Client) GetDuration(ctx context.Context, id int) (Duration, error) {
	var duration Duration
	if err := c.get(ctx, fmt.Sprintf("/durations/%d", id), &duration); err != nil {
		return Duration{}, err
	}
	return duration, nil
}

// CreateDuration starts a duration (POST /durations).
func (c *Client) CreateDuration(ctx context.Context, in DurationCreateInput) (Duration, error) {
	var duration Duration
	if err := c.send(ctx, http.MethodPost, "/durations", in, &duration); err != nil {
		return Duration{}, err
	}
	return duration, nil
}

// UpdateDuration applies a partial update, sending each field in clear as null.
func (c *Client) UpdateDuration(ctx context.Context, id int, in DurationUpdateInput, clear []string) (Duration, error) {
	body, err := mergeClearNulls(in, clear)
	if err != nil {
		return Duration{}, err
	}
	var duration Duration
	if err := c.send(ctx, http.MethodPatch, fmt.Sprintf("/durations/%d", id), body, &duration); err != nil {
		return Duration{}, err
	}
	return duration, nil
}

// DeleteDuration removes a duration and its notes (DELETE /durations/{id} → 204).
func (c *Client) DeleteDuration(ctx context.Context, id int) error {
	return c.send(ctx, http.MethodDelete, fmt.Sprintf("/durations/%d", id), nil, nil)
}

// CreateDurationNote adds a note to a duration (POST /durations/{id}/notes).
func (c *Client) CreateDurationNote(ctx context.Context, durationID int, in DurationNoteCreateInput) (DurationNote, error) {
	var note DurationNote
	if err := c.send(ctx, http.MethodPost, fmt.Sprintf("/durations/%d/notes", durationID), in, &note); err != nil {
		return DurationNote{}, err
	}
	return note, nil
}

// UpdateDurationNote applies a partial update to one note.
func (c *Client) UpdateDurationNote(ctx context.Context, durationID, noteID int, in DurationNoteUpdateInput) (DurationNote, error) {
	var note DurationNote
	path := fmt.Sprintf("/durations/%d/notes/%d", durationID, noteID)
	if err := c.send(ctx, http.MethodPatch, path, in, &note); err != nil {
		return DurationNote{}, err
	}
	return note, nil
}

// DeleteDurationNote removes one note (DELETE /durations/{id}/notes/{note_id} → 204).
func (c *Client) DeleteDurationNote(ctx context.Context, durationID, noteID int) error {
	return c.send(ctx, http.MethodDelete, fmt.Sprintf("/durations/%d/notes/%d", durationID, noteID), nil, nil)
}
