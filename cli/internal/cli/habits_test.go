package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/datapointchris/goclikit"

	"github.com/datapointchris/life/cli/internal/api"
)

func intPtr(n int) *int { return &n }

// The zone is pinned rather than taken from the runner. At 21:30 in New York it
// is already the next day in UTC, and a runner in UTC would not see the two
// calendars disagree.
func newYork(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("loading zone: %v", err)
	}
	return loc
}

func evening(t *testing.T) time.Time {
	return time.Date(2026, 8, 23, 21, 30, 0, 0, newYork(t))
}

func TestHabitCompleteDate_NoFlagIsTodayOnTheLocalCalendar(t *testing.T) {
	got, err := habitCompleteDate("", evening(t))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "2026-08-23" {
		t.Errorf("want 2026-08-23, the New York day rather than the UTC one, got %s", got)
	}
}

func TestHabitCompleteDate_TodayIsAccepted(t *testing.T) {
	got, err := habitCompleteDate("2026-08-23", evening(t))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "2026-08-23" {
		t.Errorf("want 2026-08-23, got %s", got)
	}
}

func TestHabitCompleteDate_AnEarlierDayIsThatDay(t *testing.T) {
	got, err := habitCompleteDate("2026-08-21", evening(t))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "2026-08-21" {
		t.Errorf("want 2026-08-21, got %s", got)
	}
}

func TestHabitCompleteDate_ADayThatDoesNotExistIsAFormatRefusal(t *testing.T) {
	_, err := habitCompleteDate("2026-02-31", evening(t))
	if !errors.Is(err, errDateFormat) {
		t.Fatalf("want errDateFormat, got %v", err)
	}
}

func TestHabitCompleteDate_TomorrowIsRefused(t *testing.T) {
	_, err := habitCompleteDate("2026-08-24", evening(t))
	if !errors.Is(err, errDateInFuture) {
		t.Fatalf("want errDateInFuture, got %v", err)
	}
	if errors.Is(err, errDateFormat) {
		t.Error("a future date is not a format error")
	}
}

func TestHabitCompleteDate_AMalformedDateIsAFormatRefusal(t *testing.T) {
	_, err := habitCompleteDate("21-08-2026", evening(t))
	if !errors.Is(err, errDateFormat) {
		t.Fatalf("want errDateFormat, got %v", err)
	}
	if errors.Is(err, errDateInFuture) {
		t.Error("a malformed date is not a future-date error")
	}
}

func TestHabitCompleteDate_ARefusalIsAUsageError(t *testing.T) {
	// Exit code 2 rather than 1 depends on this.
	_, err := habitCompleteDate("2026-08-24", evening(t))
	if !errors.Is(err, goclikit.ErrUsage) {
		t.Fatalf("want a usage error, got %T", err)
	}
}

// The server sends both halves in habit-id order. Merging them on that id is
// what keeps a finished habit in its row rather than moving it to a trailing
// block, which would reshuffle the board every time one is ticked off.
func TestHabitsDayRows_InterleavesDoneByID(t *testing.T) {
	board := api.HabitsDay{
		Due: []api.Habit{
			{ID: 3, Name: "Floss", CategoryID: 2, Category: api.HabitCategory{ID: 2, Name: "Health"}},
			{ID: 4, Name: "Read", CategoryID: 5, Category: api.HabitCategory{ID: 5, Name: "Mind"}},
		},
		Completed: []api.HabitCompleted{
			{ID: 10, HabitID: intPtr(1), Name: "Brush", CategoryID: 2, Category: api.HabitCategory{ID: 2, Name: "Health"}},
		},
		CurrentTotal: 3,
	}

	rows := habitsDayRows(board)

	var got []int
	for _, row := range rows {
		got = append(got, row.ID)
	}
	if want := []int{1, 3, 4}; !slices.Equal(got, want) {
		t.Errorf("row order = %v, want %v", got, want)
	}
	if !rows[0].Done || rows[1].Done {
		t.Errorf("rows = %+v — habit 1 is the completed one", rows)
	}
}

// An orphan completion has no habit id to place it by, so it goes last rather
// than ahead of habit id 1.
func TestHabitsDayRows_AnOrphanCompletionSortsLast(t *testing.T) {
	board := api.HabitsDay{
		Due: []api.Habit{
			{ID: 1, Name: "Floss", CategoryID: 2, Category: api.HabitCategory{ID: 2, Name: "Health"}},
		},
		Completed: []api.HabitCompleted{
			{ID: 10, Name: "Deleted habit", CategoryID: 2, Category: api.HabitCategory{ID: 2, Name: "Health"}},
		},
		CurrentTotal: 1,
	}

	rows := habitsDayRows(board)

	if len(rows) != 2 || rows[1].Name != "Deleted habit" {
		t.Fatalf("rows = %+v, want the orphan last", rows)
	}
	if rows[1].ID != 0 {
		t.Errorf("id = %d, want 0 — the completion's own id is not a habit id", rows[1].ID)
	}
}

// A habit completed twice on one day loses only its newest completion, and
// another habit's completion or an orphan is never the one picked.
func TestLatestCompletion_PicksTheNewestOfTheHabitsOwn(t *testing.T) {
	board := api.HabitsDay{
		Completed: []api.HabitCompleted{
			{ID: 12, HabitID: intPtr(1), Name: "Brush"},
			{ID: 10, HabitID: intPtr(1), Name: "Brush"},
			{ID: 14, HabitID: intPtr(2), Name: "Floss"},
			{ID: 15, Name: "Deleted habit"},
		},
	}

	completion, found := latestCompletion(board, 1)
	if !found || completion.ID != 12 {
		t.Errorf("completion = %+v, found = %t, want id 12", completion, found)
	}
	if _, found := latestCompletion(board, 3); found {
		t.Error("habit 3 has no completion on the board, and one was found")
	}
}

// Nothing due means nothing to type, so the command hint is left off rather than
// pointing at a board with no outstanding row on it.
func TestPrintHabitsDay_DropsTheHintWhenEverythingIsDone(t *testing.T) {
	board := api.HabitsDay{
		Timezone: "UTC",
		Completed: []api.HabitCompleted{
			{ID: 10, HabitID: intPtr(1), Name: "Brush", CategoryID: 2, Category: api.HabitCategory{ID: 2, Name: "Health"}},
		},
		CurrentTotal: 1,
	}

	var out strings.Builder
	printHabitsDay(&out, board)

	if strings.Contains(out.String(), "life habits complete") {
		t.Errorf("output offers a completion with nothing due:\n%s", out.String())
	}
}

// --category takes the name `life habits categories` prints, and the API takes
// that category's id, so the name is resolved before anything is written.
func TestHabitsCreate_ResolvesTheCategoryNameToItsID(t *testing.T) {
	cases := []struct {
		name     string
		category string
		wantID   float64
		wantExit int
	}{
		{"a name in any case sends its id", "health", 2, 0},
		{"an unknown name writes nothing", "Gardening", 0, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var created map[string]any
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet {
					_, _ = w.Write([]byte(`[{"id":1,"name":"Home","is_current":true},{"id":2,"name":"Health","is_current":true}]`))
					return
				}
				body, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(body, &created)
				_, _ = w.Write([]byte(`{"id":9,"name":"Stretch","category_id":2,"category":{"id":2,"name":"Health","is_current":true},"is_current":true}`))
			}))
			t.Cleanup(api.Close)
			asService(t, serviceIDP(t).URL, api.URL, serviceSecret)

			if got := runTree(t, "habits", "create", "--name", "Stretch", "--category", c.category); got != c.wantExit {
				t.Fatalf("exit = %d, want %d", got, c.wantExit)
			}
			if c.wantExit != 0 {
				if created != nil {
					t.Errorf("created %v, want no write", created)
				}
				return
			}
			if created["category_id"] != c.wantID {
				t.Errorf("category_id = %v, want %v", created["category_id"], c.wantID)
			}
		})
	}
}

// doit prices each habit from `life habits list --json`, so a habit with no
// minutes prints null rather than dropping the key.
func TestHabitsListJSON_PrintsMinutesOrNull(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[` +
			`{"id":1,"name":"Meditate","category_id":2,"category":{"id":2,"name":"Health","is_current":true},"is_current":true,"minutes":20},` +
			`{"id":2,"name":"Floss","category_id":2,"category":{"id":2,"name":"Health","is_current":true},"is_current":true,"minutes":null}]`))
	}))
	t.Cleanup(api.Close)
	asService(t, serviceIDP(t).URL, api.URL, serviceSecret)

	root := NewRootCommand()
	var stdout bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"habits", "list", "--json"})
	if err := root.Execute(); err != nil {
		t.Fatalf("run: %v", err)
	}

	var printed []map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &printed); err != nil {
		t.Fatalf("decoding %q: %v", stdout.String(), err)
	}
	if got := printed[0]["minutes"]; got != float64(20) {
		t.Errorf("Meditate minutes = %v, want 20", got)
	}
	if got, present := printed[1]["minutes"]; !present || got != nil {
		t.Errorf("Floss minutes = %v (present %v), want null", got, present)
	}
}
