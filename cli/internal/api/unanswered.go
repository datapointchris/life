package api

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
)

// Unanswered is a request that the API gave no whole answer to.
type Unanswered struct {
	BaseURL string
	Method  string
	// Sent is whether a connection to the API was open, so a write may have been
	// carried out.
	Sent bool
	Err  error
}

func (u *Unanswered) Error() string {
	return fmt.Sprintf("no answer from the life API at %s: %v", u.BaseURL, u.Err)
}

func (u *Unanswered) Unwrap() error { return u.Err }

// MayHaveLanded is whether the API could have carried out a write that it never
// answered, so running it again could do it twice.
func (u *Unanswered) MayHaveLanded() bool { return u.Sent && u.Method != http.MethodGet }

// NoAnswer is whether the API was too busy or too broken to judge the request:
// a 429 or a 5xx.
func (e *APIError) NoAnswer() bool {
	return e.StatusCode == http.StatusTooManyRequests || e.StatusCode >= http.StatusInternalServerError
}

// MayHaveLanded is whether the API could have carried out a write before it
// answered with a 5xx. A 429 is answered before the write runs.
func (e *APIError) MayHaveLanded() bool {
	return e.StatusCode >= http.StatusInternalServerError && e.Method != http.MethodGet
}

// NeverAnswered is whether err is a server that was never reached, went silent
// or hung up, which a later try can outlast. The causes are a closed list: a
// certificate that does not verify, or a server that does not speak HTTP, fails
// the same way every time. A *url.Error is unwrapped first, because it reports
// itself as a network error whatever it holds.
func NeverAnswered(err error) bool {
	var request *url.Error
	for errors.As(err, &request) {
		err = request.Err
	}
	var lookup *net.DNSError
	if errors.As(err, &lookup) {
		return true
	}
	var op *net.OpError
	if errors.As(err, &op) && (op.Op == "dial" || op.Op == "read" || op.Op == "write") {
		return true
	}
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		return true
	}
	return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}
