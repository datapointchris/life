package cli

import (
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/datapointchris/goclikit"
	"github.com/datapointchris/goselfupdate/autoupdate"

	"github.com/datapointchris/life/cli/internal/api"
)

// apiNotFound is the error shape the api package produces for a 404, with the
// subject the API reports.
func apiNotFound(subject string) error {
	return &api.APIError{StatusCode: http.StatusNotFound, Status: "404 Not Found", Message: subject}
}

// hintsFor reads the recovery hints the nearest annotated ancestor carries.
//
// The test's own reader rather than the library's, so a sweep asserts on the
// annotation this repo writes rather than on a function that would answer the
// same whether or not the annotation was there.
func hintsFor(cmd *cobra.Command) []string {
	for current := cmd; current != nil; current = current.Parent() {
		if joined := current.Annotations[goclikit.RecoveryHintsAnnotation]; joined != "" {
			return strings.Split(joined, "\n")
		}
	}
	return nil
}

// findCommand resolves a command path against the real assembled tree, so a
// test asserts on what `life` actually runs rather than a fixture of it.
func findCommand(t *testing.T, path ...string) *cobra.Command {
	t.Helper()
	cmd, _, err := NewRootCommand().Find(path)
	if err != nil {
		t.Fatalf("Find(%v): %v", path, err)
	}
	if strings.Join(path, " ") != strings.TrimPrefix(cmd.CommandPath(), "life ") {
		t.Fatalf("Find(%v) resolved to %q", path, cmd.CommandPath())
	}
	return cmd
}

// runWith drives the real tree with the version check suppressed, standing the
// leaf's RunE in for the API call so the failure under test is a 404 arriving
// where a 404 really arrives.
//
// The leaf is whatever cobra resolves argv to, rather than a path the test
// names separately. Any disagreement between the two would make the test
// assert against a command the tool would not have run.
func runWith(t *testing.T, failure error, argv ...string) error {
	t.Helper()

	original := os.Args
	os.Args = append([]string{"life"}, argv...)
	t.Cleanup(func() { os.Args = original })

	root := NewRootCommand()
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)

	leaf, _, err := root.Find(argv)
	if err != nil {
		t.Fatalf("Find(%v): %v", argv, err)
	}
	if leaf.RunE == nil {
		t.Fatalf("Find(%v) resolved to %q, which has no RunE", argv, leaf.CommandPath())
	}
	leaf.RunE = func(*cobra.Command, []string) error { return failure }

	return run(root, autoupdate.Config{Suppress: true})
}

// The one WithNotFound in run() is the whole feature reaching a terminal, and
// every test of the classifier alone stays green without it.
func TestA404FromTheRealTreeCarriesItsRecoveryHints(t *testing.T) {
	err := runWith(t, apiNotFound("task 999999 not found"),
		"tasks", "show", "999999")
	if err == nil {
		t.Fatal("expected the 404")
	}

	got := err.Error()
	for _, want := range []string{
		"task 999999 not found",
		"life tasks search <query>",
		"life tasks list --status all",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("error = %q, want it to name %q", got, want)
		}
	}
}

// The transport prefix reports how the answer arrived. A 404 is an answer, and
// the line is read by someone who wants the next command rather than the status
// code that produced it.
func TestA404DropsTheTransportPrefix(t *testing.T) {
	err := runWith(t, apiNotFound("task 999999 not found"),
		"tasks", "show", "999999")

	if strings.Contains(err.Error(), "API request failed") {
		t.Errorf("error = %q, want no transport prefix", err)
	}
}

func TestARuntimeFailureIsUntouched(t *testing.T) {
	boom := errors.New("connection refused")
	err := runWith(t, boom, "tasks", "show", "1")

	if !errors.Is(err, boom) {
		t.Fatalf("a non-404 was rewritten: %v", err)
	}
	if err.Error() != boom.Error() {
		t.Errorf("error = %q, want it left alone", err)
	}
}

// A 401 has a different remedy, and rewriting it would bury the one command
// that fixes it.
func TestAnotherStatusIsUntouched(t *testing.T) {
	unauthorized := &api.APIError{StatusCode: http.StatusUnauthorized, Status: "401 Unauthorized", Message: "nope"}
	err := runWith(t, unauthorized, "tasks", "show", "1")

	if err.Error() != unauthorized.Error() {
		t.Errorf("error = %q, want the 401 left alone", err)
	}
}

// A proxy error page or an Authelia redirect decodes to a status and nothing
// else, and the resource was never reached. A wrong api address and a missing
// item have different remedies.
func TestABodylessNotFoundKeepsItsStatusLine(t *testing.T) {
	bare := &api.APIError{StatusCode: http.StatusNotFound, Status: "404 Not Found"}
	err := runWith(t, bare, "tasks", "show", "1")

	if err.Error() != bare.Error() {
		t.Errorf("error = %q, want the bare status line", err)
	}
}

// Callers branch on the status code, so the rewritten error has to keep the
// original reachable rather than only rendering it.
func TestTheAPIErrorStaysReachable(t *testing.T) {
	err := runWith(t, apiNotFound("task 999999 not found"),
		"tasks", "show", "999999")

	var apiErr *api.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("errors.As no longer reaches the *api.APIError: %v", err)
	}
	if !apiErr.NotFound() {
		t.Errorf("StatusCode = %d, want 404", apiErr.StatusCode)
	}
}

// The classifier is the only half of the feature this repo owns.
func TestTheClassifierReportsOnlyABodiedNotFound(t *testing.T) {
	cases := map[string]struct {
		err     error
		subject string
		ok      bool
	}{
		"a 404 with a message": {apiNotFound("item 7 not found"), "item 7 not found", true},
		"a 404 with none":      {&api.APIError{StatusCode: 404, Status: "404 Not Found"}, "", true},
		"a 401":                {&api.APIError{StatusCode: 401, Status: "401 Unauthorized"}, "", false},
		"not an APIError":      {errors.New("connection refused"), "", false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			subject, ok := notFound(tc.err)
			if subject != tc.subject || ok != tc.ok {
				t.Errorf("notFound = (%q, %v), want (%q, %v)", subject, ok, tc.subject, tc.ok)
			}
		})
	}
}

var resourceExempt = map[string]bool{
	"auth":     true,
	"config":   true,
	"update":   true,
	"overview": true,
	"articles": true,
}

// A resource added without hints is the way this regresses: the code keeps
// working and its 404 quietly goes back to naming no next command.
func TestEveryResourceCommandCarriesNotFoundHints(t *testing.T) {
	root := NewRootCommand()
	for _, group := range root.Commands() {
		if resourceExempt[group.Name()] {
			continue
		}
		walkCommands(group, func(cmd *cobra.Command) {
			hints := hintsFor(cmd)
			if len(hints) == 0 {
				t.Errorf("%s has no not-found hints", cmd.CommandPath())
				return
			}
			for _, hint := range hints {
				_, command, found := strings.Cut(hint, ": ")
				if !found || !strings.HasPrefix(command, "life ") {
					t.Errorf("%s hint %q is not a sentence, a colon, and a life command",
						cmd.CommandPath(), hint)
				}
			}
		})
	}
}

func walkCommands(cmd *cobra.Command, visit func(*cobra.Command)) {
	visit(cmd)
	for _, sub := range cmd.Commands() {
		walkCommands(sub, visit)
	}
}
