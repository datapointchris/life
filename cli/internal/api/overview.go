package api

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// OverviewSchemaVersion is the newest version of the overview's schema that
// this build can read. A consumer reads fields defensively, so a new field
// needs no bump.
const OverviewSchemaVersion = 5

// Overview is GET /overview: what is outstanding right now across the apps,
// composed by the API.
type Overview struct {
	SchemaVersion int               `json:"schema_version"`
	GeneratedAt   time.Time         `json:"generated_at"`
	Tasks         TaskSection       `json:"tasks"`
	Habits        HabitSection      `json:"habits"`
	Books         BookSection       `json:"books"`
	Articles      ArticleSection    `json:"articles"`
	Countdowns    CountdownSection  `json:"countdowns"`
	Events        EventSection      `json:"events"`
	Warnings      []OverviewWarning `json:"warnings"`
}

type TaskSection struct {
	Items []Task `json:"items"`
	Total int    `json:"total"`
}

// HabitSection is the day's whole board, uncapped.
type HabitSection struct {
	DueToday       []Habit          `json:"due_today"`
	CompletedToday []HabitCompleted `json:"completed_today"`
	CurrentTotal   int              `json:"current_total"`
	Checklists     []HabitChecklist `json:"checklists"`
}

type BookSection struct {
	Reading     []Book `json:"reading"`
	NextUp      []Book `json:"next_up"`
	NextUpTotal int    `json:"next_up_total"`
}

// ArticleSection is the reading list: Current is the one being read, Unread the
// queue behind it, oldest saved first. LastReadAt is null when nothing has been read.
type ArticleSection struct {
	Current        *Article   `json:"current"`
	Unread         []Article  `json:"unread"`
	UnreadTotal    int        `json:"unread_total"`
	LastReadAt     *time.Time `json:"last_read_at"`
	ReadLast30Days int        `json:"read_last_30_days"`
}

type CountdownSection struct {
	Items []Countdown `json:"items"`
	Total int         `json:"total"`
}

type EventSection struct {
	Items []Event `json:"items"`
	Total int     `json:"total"`
}

// OverviewWarning names the section that degraded and why.
type OverviewWarning struct {
	Section string `json:"section"`
	Message string `json:"message"`
}

// SchemaSkewError is an answer newer than this build reads. Half-read, it would
// print a payload whose meaning moved as if nothing had.
type SchemaSkewError struct {
	Payload string
	Served  int
	Reads   int
}

func (e *SchemaSkewError) Error() string {
	return fmt.Sprintf("the API serves %s schema v%d and this CLI reads up to v%d — update life", e.Payload, e.Served, e.Reads)
}

// GetOverview reads the overview in one request, each section capped at limit
// but the habit board. zone is the IANA zone today is read in.
func (c *Client) GetOverview(ctx context.Context, limit int, zone string) (Overview, error) {
	params := url.Values{"limit": {strconv.Itoa(limit)}}
	if zone != "" {
		params.Set("timezone", zone)
	}
	var overview Overview
	if err := c.get(ctx, "/overview?"+params.Encode(), &overview); err != nil {
		return Overview{}, err
	}
	if overview.SchemaVersion > OverviewSchemaVersion {
		return Overview{}, &SchemaSkewError{Payload: "overview", Served: overview.SchemaVersion, Reads: OverviewSchemaVersion}
	}
	return overview, nil
}
