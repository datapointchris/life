// Package api is the life CLI's typed client for the life FastAPI. It
// depends on the wire contract (the JSON shapes the API returns), not the
// server's internal Python models, so the two can evolve independently as long
// as the JSON is stable. Every request carries the access token supplied by the
// injected *http.Client (built from auth.TokenSource), which the API verifies
// against Authelia's JWKS.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"strings"
	"time"
)

// prefix is where the API serves every resource route on its host; a path
// passed to get or send is below it.
const prefix = "/api/v1"

// Every request carries a deadline, because an API that accepts a connection
// and never answers would otherwise hold the command until it is killed. Both
// values match what the web app allows the same API.
const (
	// requestTimeout bounds a request whose caller set no deadline of its own.
	requestTimeout = 30 * time.Second

	// slowRequestTimeout bounds a route that waits on something outside the
	// API before it answers: a model's reply, or a page read from its own site.
	slowRequestTimeout = 180 * time.Second
)

// Client talks to the life API at baseURL. The http.Client is expected to
// inject the Authorization: Bearer header itself (via an oauth2 token-source
// transport), so the api package never handles tokens directly.
type Client struct {
	baseURL string
	http    *http.Client
}

// New builds a client for baseURL. Trailing slashes are trimmed so path joining
// is unambiguous (the API's own routes carry their own trailing slashes).
func New(baseURL string, httpClient *http.Client) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    httpClient,
	}
}

// APIError is a non-2xx response, carrying the HTTP status and the API's decoded
// error message so callers can branch on StatusCode (401 → re-login, 404 → not
// found) and surface the server's message.
type APIError struct {
	Method     string
	StatusCode int
	Status     string
	Message    string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("API request failed (%s): %s", e.Status, e.Message)
	}
	return fmt.Sprintf("API request failed (%s)", e.Status)
}

// Unauthorized reports whether the error is a 401 — the CLI translates this into
// a "run `life auth login`" hint rather than a raw API error.
func (e *APIError) Unauthorized() bool { return e.StatusCode == http.StatusUnauthorized }

// Forbidden reports whether the error is a 403.
func (e *APIError) Forbidden() bool { return e.StatusCode == http.StatusForbidden }

// NotFound reports whether the error is a 404.
func (e *APIError) NotFound() bool { return e.StatusCode == http.StatusNotFound }

// get issues a GET to path (e.g. "/tasks") and decodes a 2xx JSON body into
// out. A non-2xx response becomes an *APIError.
func (c *Client) get(ctx context.Context, path string, out any) error {
	return c.send(ctx, http.MethodGet, path, nil, out)
}

// send issues an HTTP request to path with an optional JSON body, and decodes a
// 2xx JSON body into out. A nil body sends no payload; a nil out discards the
// response body (for 204 No Content and similar). A non-2xx response becomes an
// *APIError regardless of out, and an answer that never came whole an
// *Unanswered. A ctx with no deadline gets requestTimeout, which covers reading
// the body too.
func (c *Client) send(ctx context.Context, method, path string, body, out any) error {
	if _, bounded := ctx.Deadline(); !bounded {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, requestTimeout)
		defer cancel()
	}

	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request body: %w", err)
		}
		reader = bytes.NewReader(encoded)
	}

	// The transport fetches a token before it asks for a connection, so a failure
	// with asked unset came from the login provider and never reached the API.
	var asked, connected bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GetConn: func(string) { asked = true },
		GotConn: func(httptrace.GotConnInfo) { connected = true },
	})
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+prefix+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	switch {
	case err != nil && !asked:
		return fmt.Errorf("get a token for the life API: %w", err)
	case err != nil && NeverAnswered(err):
		return &Unanswered{BaseURL: c.baseURL, Method: method, Sent: connected, Err: err}
	case err != nil:
		return fmt.Errorf("reach life API at %s: %w", c.baseURL, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return decodeAPIError(method, resp)
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	// Read whole before decoding, because the decoder reports a connection cut
	// partway and a body that is not whole JSON as the same error.
	answer, err := io.ReadAll(resp.Body)
	if err != nil {
		return &Unanswered{BaseURL: c.baseURL, Method: method, Sent: true, Err: fmt.Errorf("reading the answer: %w", err)}
	}
	if err := json.NewDecoder(bytes.NewReader(answer)).Decode(out); err != nil {
		// Not wrapped, because the decoder's io.EOF for an empty body would read as
		// a connection that was cut, and this answer came whole.
		return fmt.Errorf("decode API response: %v", err)
	}
	return nil
}

// decodeAPIError builds an *APIError from a non-2xx response to method,
// best-effort decoding the error envelope. method is the one the command sent,
// because a redirect can turn a write's last hop into a GET. The API writes errors as
// {"error": "<status phrase>", "message": "<reason>"}, and the reason is always
// a string; a body that is not that shape (a proxy error page, an Authelia
// redirect) still yields a usable status-only error.
func decodeAPIError(method string, resp *http.Response) error {
	apiErr := &APIError{Method: method, StatusCode: resp.StatusCode, Status: resp.Status}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))

	var envelope struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &envelope) == nil {
		switch {
		case envelope.Message != "":
			apiErr.Message = envelope.Message
		case envelope.Error != "":
			apiErr.Message = envelope.Error
		}
	}
	return apiErr
}
