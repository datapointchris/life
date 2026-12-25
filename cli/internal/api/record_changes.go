package api

import (
	"context"
	"encoding/json"
	"net/url"
	"time"
)

// RecordChange is one write to one row, and who made it.
type RecordChange struct {
	ID        int                           `json:"id"`
	ChangedAt time.Time                     `json:"changed_at"`
	TableName string                        `json:"table_name"`
	RecordID  string                        `json:"record_id"`
	Operation string                        `json:"operation"`
	Changes   map[string]RecordChangeValues `json:"changes"`
	Actor     *string                       `json:"actor"`
	RequestID *string                       `json:"request_id"`
	JobRunID  *string                       `json:"job_run_id"`
}

// RecordChangeValues is one column's value before and after the write, null where it had none.
type RecordChangeValues struct {
	Old json.RawMessage `json:"old"`
	New json.RawMessage `json:"new"`
}

// RecordChangeFilter narrows the audit trail. An empty field leaves it unfiltered.
type RecordChangeFilter struct {
	Table  string
	Record string
	Actor  string
	Window Window
}

// ListRecordChanges returns writes newest first (GET /admin/record-changes).
func (c *Client) ListRecordChanges(ctx context.Context, filter RecordChangeFilter, limit *int) ([]RecordChange, error) {
	params := url.Values{}
	for key, value := range map[string]string{"table_name": filter.Table, "record_id": filter.Record, "actor": filter.Actor} {
		if value != "" {
			params.Set(key, value)
		}
	}
	applyWindow(params, filter.Window)
	applyLimit(params, limit)
	var changes []RecordChange
	if err := c.get(ctx, withQuery("/admin/record-changes", params), &changes); err != nil {
		return nil, err
	}
	return changes, nil
}
