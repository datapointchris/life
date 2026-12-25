package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// RecurringJob is one kind the scheduler queues on a schedule, read in the person's zone.
type RecurringJob struct {
	Kind        string     `json:"kind"`
	Schedule    string     `json:"schedule"`
	Zone        string     `json:"zone"`
	NextDueAt   time.Time  `json:"next_due_at"`
	Paused      bool       `json:"paused"`
	PausedUntil *time.Time `json:"paused_until"`
	LastRun     *JobRun    `json:"last_run"`
}

// JobRun is one row of a recurring kind in the queue: due, running or finished.
type JobRun struct {
	ID         int        `json:"id"`
	Kind       string     `json:"kind"`
	Occurrence *string    `json:"occurrence"`
	Status     string     `json:"status"`
	DueAt      time.Time  `json:"due_at"`
	ClaimedAt  *time.Time `json:"claimed_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Failures   int        `json:"failures"`
	Error      *string    `json:"error"`
	Actor      *string    `json:"actor"`
}

type jobKindPause struct {
	Until *time.Time `json:"until,omitempty"`
}

// ListRecurringJobs returns every recurring kind (GET /admin/scheduler/jobs).
func (c *Client) ListRecurringJobs(ctx context.Context) ([]RecurringJob, error) {
	var jobs []RecurringJob
	if err := c.get(ctx, "/admin/scheduler/jobs", &jobs); err != nil {
		return nil, err
	}
	return jobs, nil
}

// PauseRecurringJob stops the scheduler queueing kind, until until or until it is resumed.
func (c *Client) PauseRecurringJob(ctx context.Context, kind string, until *time.Time) (RecurringJob, error) {
	return c.actOnRecurringJob(ctx, kind, "pause", jobKindPause{Until: until})
}

// ResumeRecurringJob ends a pause, and runs at once any occurrence that the pause held back.
func (c *Client) ResumeRecurringJob(ctx context.Context, kind string) (RecurringJob, error) {
	return c.actOnRecurringJob(ctx, kind, "resume", nil)
}

// RunRecurringJobNow queues one run of kind now, apart from its schedule and any pause.
func (c *Client) RunRecurringJobNow(ctx context.Context, kind string) (RecurringJob, error) {
	return c.actOnRecurringJob(ctx, kind, "run", nil)
}

func (c *Client) actOnRecurringJob(ctx context.Context, kind, action string, body any) (RecurringJob, error) {
	var job RecurringJob
	path := fmt.Sprintf("/admin/scheduler/jobs/%s/%s", url.PathEscape(kind), action)
	if err := c.send(ctx, http.MethodPost, path, body, &job); err != nil {
		return RecurringJob{}, err
	}
	return job, nil
}

// ListJobRuns returns finished runs newest first (GET /admin/scheduler/history). An empty kind reads every kind.
func (c *Client) ListJobRuns(ctx context.Context, kind string, limit *int) ([]JobRun, error) {
	params := url.Values{}
	if kind != "" {
		params.Set("kind", kind)
	}
	applyLimit(params, limit)
	var runs []JobRun
	if err := c.get(ctx, withQuery("/admin/scheduler/history", params), &runs); err != nil {
		return nil, err
	}
	return runs, nil
}
