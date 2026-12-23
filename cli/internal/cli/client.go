package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/datapointchris/goclikit"
	"github.com/datapointchris/goclilogin"
	"golang.org/x/oauth2"

	"github.com/datapointchris/life/cli/internal/api"
	"github.com/datapointchris/life/cli/internal/config"
)

// errNeedsLogin is returned by newAPIClient when there is no stored token. The
// resource commands print the login hint and exit 1; it is a normal state, not a
// crash, so it is kept distinct from a runtime error.
var errNeedsLogin = errors.New("not logged in")

// newAPIClient builds an authenticated API client. The oauth2 client injects
// (and refreshes) the bearer token on every request via goclilogin's token
// source, so resource commands never touch tokens directly.
//
// Each request also carries the trace and baggage the CLI was started under, so
// the API's span sits under whatever ran the command. Only this client is
// wrapped: the token source fetches through a client of its own, so the token
// endpoint never receives them.
func newAPIClient(ctx context.Context) (*api.Client, error) {
	deployment, err := config.Load(ctx, apiOverride)
	if err != nil {
		return nil, err
	}
	source, err := tokenSource(ctx, deployment)
	if errors.Is(err, errNeedsLogin) {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("prepare API client: %w", err)
	}
	httpClient := oauth2.NewClient(ctx, source)
	httpClient.Transport = goclikit.TraceForwardingTransport(httpClient.Transport)
	return api.New(deployment.API.Value, httpClient), nil
}

// tokenSource is the config file's token_command where it names one, the
// client-credentials grant when LIFE_CLIENT_SECRET is set, and otherwise the
// token this machine logged in for.
func tokenSource(ctx context.Context, d goclilogin.Deployment) (oauth2.TokenSource, error) {
	if d.HandsTokens() {
		return goclilogin.CommandTokenSource(ctx, d.TokenCommand.Argv())
	}
	if config.IsService() {
		return goclilogin.ClientCredentialsTokenSource(ctx, config.Service(d), config.ClientSecret())
	}
	login := config.Login(d)
	source, err := goclilogin.TokenSource(ctx, login, goclilogin.NewTokenStore(login))
	if errors.Is(err, goclilogin.ErrNotLoggedIn) {
		return nil, errNeedsLogin
	}
	return source, err
}

// errTokenCommandFailed names what token_command owes life and how to see what it
// printed instead, since the command is the operator's and life cannot fix it.
func errTokenCommandFailed(d goclilogin.Deployment, err error) error {
	return fmt.Errorf("token_command in %s printed no access_token; it must print an RFC 6749 § 5.1 JSON token response on stdout, so run %q yourself to see what it prints: %w", d.Path, d.TokenCommand, err)
}

// handleAPIError maps an error from a resource command to a message and exit
// code: not-logged-in, a token endpoint that refused the refresh, and 401 all
// point at `life auth login` (exit 1); no answer from the API is worded by
// unansweredError (exit 4, or 1 for a write that may have landed); everything
// else is a runtime error (exit 1 via Execute). A service client is never
// pointed at a login, because none exists for it. Returns the error to return
// from RunE.
func handleAPIError(err error) error {
	if errors.Is(err, errNeedsLogin) {
		return fmt.Errorf("not logged in — run `life auth login`")
	}
	var apiErr *api.APIError
	// The file is read without --api, so reporting an error sends nothing.
	d, _ := config.Load(context.Background(), "")
	// A handed token's remedy is whatever handed it, so it names the command.
	if d.HandsTokens() {
		var failed *goclilogin.TokenCommandError
		switch {
		case errors.As(err, &failed):
			return errTokenCommandFailed(d, failed)
		case errors.As(err, &apiErr) && apiErr.Unauthorized():
			return fmt.Errorf("the API rejected the token that %q printed; it expects an unexpired access token from the issuer it trusts, so run %q yourself and check the access_token it prints", d.TokenCommand, d.TokenCommand)
		case errors.As(err, &apiErr) && apiErr.Forbidden() && apiErr.Message != "":
			return fmt.Errorf("the token that %q printed was refused: %s; grant the client that minted it a scope listing this route", d.TokenCommand, apiErr.Message)
		}
	}
	// A service has no login to renew, so it is pointed at its id and secret.
	if config.IsService() {
		switch {
		case goclilogin.IsSessionRejected(err):
			return fmt.Errorf("%s refused service client %s — check client_id in %s, and %s", d.Issuer.Value, d.ClientID.Value, d.Path, config.ClientSecretEnv)
		case errors.As(err, &apiErr) && apiErr.Unauthorized():
			return fmt.Errorf("the API rejected the token issued to service client %s", d.ClientID.Value)
		case errors.As(err, &apiErr) && apiErr.Forbidden() && apiErr.Message != "":
			return fmt.Errorf("service client %s: %s", d.ClientID.Value, apiErr.Message)
		}
	}
	// A refusal at the token endpoint arrives as the transport error of the
	// request that triggered the refresh, so the URL and the raw OAuth error
	// description are what reach the terminal unless they are named here.
	if goclilogin.IsSessionRejected(err) {
		return fmt.Errorf("session expired — run `life auth login`")
	}
	if errors.As(err, &apiErr) && apiErr.Unauthorized() {
		return fmt.Errorf("session rejected by the API — run `life auth login` to re-authenticate")
	}
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusConflict && apiErr.Message != "" {
		return refusal{apiErr}
	}
	return unansweredError(err, d)
}

// noAnswerError is a failure that the same command run later can outlast
// without doing anything twice. It exits 4.
type noAnswerError struct{ error }

func (n noAnswerError) Unwrap() error { return n.error }

// unansweredError words err where the API gave no answer, naming its address
// and what chose that address, and returns any other err as it came. A write
// that may have landed stays exit 1, so nothing that retries on 4 repeats it.
func unansweredError(err error, d goclilogin.Deployment) error {
	address, chosenBy := d.API.Value, "api in "+d.Path
	if apiOverride != "" {
		address, chosenBy = apiOverride, "--api"
	}
	var worded error
	var method string
	var mayHaveLanded bool
	var lost *api.Unanswered
	var broken *api.APIError
	switch {
	case errors.As(err, &lost):
		cause := lost.Err
		// A *url.Error repeats the address in front of the cause.
		var request *url.Error
		if errors.As(cause, &request) {
			cause = request.Err
		}
		worded = fmt.Errorf("no answer from the life API at %s (%s): %w", address, chosenBy, cause)
		method, mayHaveLanded = lost.Method, lost.MayHaveLanded()
	case errors.As(err, &broken) && broken.NoAnswer():
		worded = fmt.Errorf("the life API at %s (%s) could not answer: %w", address, chosenBy, broken)
		method, mayHaveLanded = broken.Method, broken.MayHaveLanded()
	case api.NeverAnswered(err):
		// The login provider, or the API's own metadata, went silent before any
		// request was sent. The error names which one.
		return noAnswerError{err}
	default:
		return err
	}
	if mayHaveLanded {
		return fmt.Errorf("%w; the %s was sent, so it may have been carried out — check before running it again", worded, method)
	}
	return noAnswerError{worded}
}

// refusal is a 409 the API explained. Its sentence is the whole error, printed
// without the "API request failed (409 Conflict):" prefix APIError adds.
type refusal struct{ *api.APIError }

func (r refusal) Error() string { return r.Message }

func (r refusal) Unwrap() error { return r.APIError }

// handleArgumentAPIError is handleAPIError for a resource whose arguments the
// API validates, so its 422 is a usage error.
//
// The API refuses an unknown vocabulary value with a 422 naming the values that
// would have worked. Left as a generic failure it exits 1, and a caller that
// retries on 1 and fixes its arguments on 2 retries a typo forever.
func handleArgumentAPIError(err error) error {
	var apiErr *api.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusUnprocessableEntity && apiErr.Message != "" {
		return goclikit.UsageError(errors.New(apiErr.Message))
	}
	return handleAPIError(err)
}
