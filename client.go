// Copyright 2026 The k8shell Authors.
// SPDX-License-Identifier: Apache-2.0

package k8shell

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

// ErrDryRun is returned by request methods instead of performing the HTTP
// call when the client was constructed with [WithCurl]: the equivalent curl
// command has already been printed and the request is intentionally not
// sent, so no response data is available. Callers should propagate this
// error rather than act on zero-value results.
var ErrDryRun = errors.New("dry run: request not sent (--curl)")

// Client is an authenticated HTTP client for the k8shell API.
type Client struct {
	server       string
	token        string
	debug        bool
	curl         bool
	curlVerbose  bool
	curlLocation bool
	insecure     bool
	debugw       io.Writer
	http         *http.Client
}

// Option configures a Client.
type Option func(*Client)

// WithDebug enables request/response header logging.
func WithDebug() Option {
	return func(c *Client) { c.debug = true }
}

// WithDebugWriter sets the writer used for debug output and implies [WithDebug].
func WithDebugWriter(w io.Writer) Option {
	return func(c *Client) {
		c.debug = true
		c.debugw = w
	}
}

// WithCurl enables printing an equivalent curl command — including the
// unmasked bearer token — for every request instead of debug header output.
// Callers are responsible for not combining this with [WithDebug].
func WithCurl() Option {
	return func(c *Client) { c.curl = true }
}

// WithCurlVerbose adds curl's own -v flag to the command printed by
// [WithCurl], so curl prints its own verbose connection/handshake details
// when the command is run. Has no effect unless [WithCurl] is also set.
func WithCurlVerbose() Option {
	return func(c *Client) { c.curlVerbose = true }
}

// WithCurlLocation adds curl's own -L flag to the command printed by
// [WithCurl], so curl follows redirects the same way c.http does by
// default. Has no effect unless [WithCurl] is also set.
func WithCurlLocation() Option {
	return func(c *Client) { c.curlLocation = true }
}

// WithInsecure disables TLS certificate verification.
func WithInsecure() Option {
	return func(c *Client) {
		c.insecure = true
		c.http.Transport = &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
		}
	}
}

// WithRootCAs makes the client verify the server's certificate against pool
// instead of the system's certificate authorities: for an installation
// whose certificates come from a private CA, pass the system pool with that
// CA added. Options apply in order: a later [WithInsecure] replaces it.
func WithRootCAs(pool *x509.CertPool) Option {
	return func(c *Client) {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
		c.http.Transport = t
	}
}

// New creates an authenticated Client for the given server URL and PAT token.
func New(server, token string, opts ...Option) *Client {
	c := &Client{
		server: strings.TrimSuffix(strings.TrimRight(server, "/"), "/api/v1"),
		token:  token,
		http:   &http.Client{},
		debugw: os.Stderr,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// NewAnonymous creates an unauthenticated Client, useful for the browser login flow.
func NewAnonymous(server string, opts ...Option) *Client {
	return New(server, "", opts...)
}

// APIError is returned for non-2xx responses and carries the HTTP status code
// and, from the response body, an optional message and an optional code that
// programs can check, such as "limit_reached".
type APIError struct {
	StatusCode int
	Message    string
	Code       string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	switch e.StatusCode {
	case http.StatusUnauthorized:
		return "unauthorized — verify your PAT token"
	case http.StatusForbidden:
		return "access denied"
	case http.StatusNotFound:
		return "not found"
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable:
		return fmt.Sprintf("server error (%d)", e.StatusCode)
	default:
		return fmt.Sprintf("request failed (%d)", e.StatusCode)
	}
}

// newAPIError builds an APIError from a non-2xx response, extracting the message
// from the response body when one is present.
func newAPIError(resp *http.Response) *APIError {
	apiErr := &APIError{StatusCode: resp.StatusCode}
	body, err := io.ReadAll(resp.Body)
	if err != nil || len(body) == 0 {
		return apiErr
	}
	var eb ErrorResponse
	if json.Unmarshal(body, &eb) == nil && eb.Msg != "" {
		apiErr.Message = eb.Msg
		apiErr.Code = eb.Code
	} else {
		apiErr.Message = strings.TrimSpace(string(body))
	}
	return apiErr
}

func (c *Client) maskToken() string {
	if len(c.token) <= 6 {
		return "***"
	}
	return c.token[:6] + "***"
}

func (c *Client) debugRequest(req *http.Request) {
	_, _ = fmt.Fprintf(c.debugw, "> %s %s\n", req.Method, req.URL)
	keys := make([]string, 0, len(req.Header))
	for k := range req.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := req.Header.Get(k)
		if k == "Authorization" {
			v = "Bearer " + c.maskToken()
		}
		_, _ = fmt.Fprintf(c.debugw, "> %s: %s\n", k, v)
	}
	_, _ = fmt.Fprintln(c.debugw, ">")
}

// printCurl writes a curl command reproducing req, including the unmasked
// bearer token, so the request can be replayed outside the CLI. Unlike debug
// output, this is written to stdout (not c.debugw) so it can be piped
// directly into a shell, e.g. `k8shell ... --curl | bash`.
func (c *Client) printCurl(req *http.Request, body []byte) {
	var b strings.Builder
	b.WriteString("curl")
	if c.curlVerbose {
		b.WriteString(" -v")
	}
	if c.curlLocation {
		b.WriteString(" -L")
	}
	fmt.Fprintf(&b, " -X %s", req.Method)
	if c.insecure {
		b.WriteString(" -k")
	}
	fmt.Fprintf(&b, " %s", shellQuote(req.URL.String()))
	keys := make([]string, 0, len(req.Header))
	for k := range req.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, " \\\n  -H %s", shellQuote(k+": "+req.Header.Get(k)))
	}
	if len(body) > 0 {
		fmt.Fprintf(&b, " \\\n  -d %s", shellQuote(string(body)))
	}
	_, _ = fmt.Fprintln(os.Stdout, b.String())
}

// shellQuote wraps s in single quotes, escaping any embedded single quotes
// so the result is safe to paste into a POSIX shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func (c *Client) debugResponse(resp *http.Response) {
	_, _ = fmt.Fprintf(c.debugw, "< %s\n", resp.Status)
	keys := make([]string, 0, len(resp.Header))
	for k := range resp.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		_, _ = fmt.Fprintf(c.debugw, "< %s: %s\n", k, resp.Header.Get(k))
	}
	_, _ = fmt.Fprintln(c.debugw, "<")
}

// call is one request to the API.
type call struct {
	method string
	path   string // below /api/v1
	query  url.Values
	body   any // sent as JSON, or as it is when it is a []byte
	accept string
	agent  bool // answered by the workspace's agent
}

// A workspace that has just started can be Running a moment before its agent
// takes connections: requests that didn't reach the agent are repeated.
var (
	agentStartTimeout  = 15 * time.Second
	agentRetryInterval = 250 * time.Millisecond
)

// agentUnreachable tells whether the API server could not connect to the
// workspace's agent, so that nothing has run.
func agentUnreachable(err error) bool {
	var e *APIError
	return errors.As(err, &e) &&
		(e.StatusCode == http.StatusServiceUnavailable && strings.Contains(e.Message, "connection refused") ||
			e.StatusCode == http.StatusInternalServerError && e.Message == "failed to create sftp client")
}

// send sends a request; the caller closes the response's body. A response
// that isn't a success is returned as an *APIError.
func (c *Client) send(ctx context.Context, in call) (*http.Response, error) {
	until := time.Now().Add(agentStartTimeout)
	for {
		resp, err := c.sendOnce(ctx, in)
		if !in.agent || !agentUnreachable(err) || time.Now().After(until) {
			return resp, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(agentRetryInterval):
		}
	}
}

func (c *Client) sendOnce(ctx context.Context, in call) (*http.Response, error) {
	target := c.server + "/api/v1" + in.path
	if len(in.query) > 0 {
		target += "?" + in.query.Encode()
	}
	var (
		body        []byte
		contentType string
	)
	switch b := in.body.(type) {
	case nil:
	case []byte:
		body, contentType = b, "application/octet-stream"
	default:
		var err error
		if body, err = json.Marshal(b); err != nil {
			return nil, err
		}
		contentType = "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, in.method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", cmp.Or(in.accept, "application/json"))
	return c.sendRequest(req, body)
}

// sendRequest adds the token and sends the request; see send.
func (c *Client) sendRequest(req *http.Request, body []byte) (*http.Response, error) {
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if c.debug {
		c.debugRequest(req)
	}
	if c.curl {
		c.printCurl(req, body)
		return nil, ErrDryRun
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if c.debug {
		c.debugResponse(resp)
	}
	if resp.StatusCode >= 300 {
		defer func() { _ = resp.Body.Close() }()
		return nil, newAPIError(resp)
	}
	return resp, nil
}

// do sends a request and reads the JSON of the answer into out, if not nil.
func (c *Client) do(ctx context.Context, in call, out any) error {
	resp, err := c.send(ctx, in)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// Request calls any endpoint of the API, for those without a method of their
// own. path is relative to /api/v1 and may have a query, for example
// "/blueprints/base?org=acme". body is sent as JSON unless it is nil, and the
// JSON of the answer is read into out unless that is nil.
func (c *Client) Request(ctx context.Context, method, path string, body, out any) error {
	return c.do(ctx, call{method: method, path: path, body: body}, out)
}

func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	return c.do(ctx, call{method: http.MethodGet, path: path, query: query}, out)
}

func (c *Client) post(ctx context.Context, path string, body, out any) error {
	return c.do(ctx, call{method: http.MethodPost, path: path, body: body}, out)
}

func (c *Client) patch(ctx context.Context, path string, body, out any) error {
	return c.do(ctx, call{method: http.MethodPatch, path: path, body: body}, out)
}

func (c *Client) put(ctx context.Context, path string, body, out any) error {
	return c.do(ctx, call{method: http.MethodPut, path: path, body: body}, out)
}

func (c *Client) delete(ctx context.Context, path string, query url.Values, body any) error {
	return c.do(ctx, call{method: http.MethodDelete, path: path, query: query, body: body}, nil)
}

// raw returns the body of the answer as it is.
func (c *Client) raw(ctx context.Context, in call) ([]byte, error) {
	resp, err := c.send(ctx, in)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	return io.ReadAll(resp.Body)
}

// pageSize is the most the API returns at once.
const pageSize = 100

// allPages calls fetch for page after page, until one isn't full.
func allPages[T any](fetch func(limit, offset int64) ([]T, error)) ([]T, error) {
	var all []T
	for {
		page, err := fetch(pageSize, int64(len(all)))
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) < pageSize {
			return all, nil
		}
	}
}

// userPath returns the path of a user, below /api/v1. An empty username is
// the token's own user.
func userPath(username string) string {
	if username == "" {
		return "/me"
	}
	return "/users/" + url.PathEscape(username)
}
