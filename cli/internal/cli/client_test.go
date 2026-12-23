package cli

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	"github.com/datapointchris/life/cli/internal/api"
)

func TestHandleAPIError_NotLoggedInPointsAtLogin(t *testing.T) {
	got := handleAPIError(fmt.Errorf("wrapped: %w", errNeedsLogin))
	if !strings.Contains(got.Error(), "life auth login") {
		t.Errorf("got %q, want the login hint", got)
	}
}

// A revoked or expired grant fails at the token endpoint, so it reaches the
// command as the transport error of whichever request triggered the refresh.
// Without this mapping the terminal gets the request URL and the raw OAuth
// error description instead of the one thing worth doing about it.
func TestHandleAPIError_RefusedRefreshPointsAtLogin(t *testing.T) {
	retrieveErr := &oauth2.RetrieveError{
		Response:  &http.Response{StatusCode: http.StatusBadRequest},
		Body:      []byte(`{"error":"invalid_grant"}`),
		ErrorCode: "invalid_grant",
	}
	// The shape the API client actually produces: an *url.Error from the HTTP
	// round trip, wrapped again with the base URL.
	wrapped := fmt.Errorf("reach life API at %s: %w", "https://life.example.com",
		&url.Error{Op: "Get", URL: "https://life.example.com/api/v1/tasks", Err: retrieveErr})

	got := handleAPIError(wrapped)
	if !strings.Contains(got.Error(), "life auth login") {
		t.Errorf("got %q, want the login hint", got)
	}
	if strings.Contains(got.Error(), "invalid_grant") {
		t.Errorf("got %q, want the raw OAuth error kept out of the message", got)
	}
}

func TestHandleAPIError_UnauthorizedPointsAtLogin(t *testing.T) {
	got := handleAPIError(&api.APIError{StatusCode: http.StatusUnauthorized, Status: "401 Unauthorized"})
	if !strings.Contains(got.Error(), "life auth login") {
		t.Errorf("got %q, want the login hint", got)
	}
}

func TestHandleAPIError_AConflictIsTheAPIsSentence(t *testing.T) {
	conflict := &api.APIError{StatusCode: http.StatusConflict, Status: "409 Conflict", Message: "#906 is claimed by session-one"}
	got := handleAPIError(conflict)
	if got.Error() != conflict.Message {
		t.Errorf("got %q, want the API's sentence alone", got)
	}
	var apiErr *api.APIError
	if !errors.As(got, &apiErr) || apiErr.StatusCode != http.StatusConflict {
		t.Errorf("got %#v, want the status still reachable", got)
	}
}

// Exit 4 tells a script that the same command run later can work, so it is
// spent only where a rerun cannot make a change twice.
func TestExitFourIsNoAnswerThatIsSafeToRunAgain(t *testing.T) {
	idp := serviceIDP(t).URL
	const down = "http://127.0.0.1:9"
	serve := func(answer http.HandlerFunc) string {
		srv := httptest.NewServer(answer)
		t.Cleanup(srv.Close)
		return srv.URL
	}
	status := func(code int) string {
		return serve(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) })
	}
	hangsUp := serve(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
	cutShort := serve(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte(`[`))
	})
	untrusted := httptest.NewTLSServer(http.NotFoundHandler())
	untrusted.Config.ErrorLog = log.New(io.Discard, "", 0)
	t.Cleanup(untrusted.Close)

	read := []string{"tasks", "list"}
	write := []string{"tasks", "complete", "1"}
	for _, c := range []struct {
		name string
		idp  string
		api  string
		args []string
		want int
	}{
		{"a read that reached nothing", idp, down, read, 4},
		{"a write that reached nothing", idp, down, write, 4},
		{"a write with the login provider down", down, down, write, 4},
		{"a read that was hung up on", idp, hangsUp, read, 4},
		{"a write that was hung up on", idp, hangsUp, write, 1},
		{"a read cut short", idp, cutShort, read, 4},
		{"a read answered 503", idp, status(http.StatusServiceUnavailable), read, 4},
		{"a write answered 503", idp, status(http.StatusServiceUnavailable), write, 1},
		{"a write answered 429", idp, status(http.StatusTooManyRequests), write, 4},
		{"a read answered with an empty body", idp, status(http.StatusOK), read, 1},
		{"a read answered 400", idp, status(http.StatusBadRequest), read, 1},
		{"a certificate that does not verify", idp, untrusted.URL, read, 1},
		{"every overview read reaching nothing", idp, down, []string{"overview"}, 4},
	} {
		asService(t, c.idp, c.api, serviceSecret)
		if _, err := runService(t, c.args...); exitCodeFor(err) != c.want {
			t.Errorf("%s exits %d, want %d: %v", c.name, exitCodeFor(err), c.want, err)
		}
	}
}

func TestHandleAPIError_PassesOtherErrorsThrough(t *testing.T) {
	original := errors.New("the network is on fire")
	if got := handleAPIError(original); !errors.Is(got, original) {
		t.Errorf("got %q, want the original error preserved", got)
	}
}
