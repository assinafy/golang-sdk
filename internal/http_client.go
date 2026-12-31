// Package internal contains the low-level HTTP transport used by the SDK
// resources. It is not part of the public API and may change without notice.
package internal

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	sdkerrors "github.com/assinafy/golang-sdk/v2/errors"
)

const userAgent = "assinafy-go-sdk"

// Transport clones the standard transport, or uses standard defaults when the
// application wraps it, and requires TLS 1.2 or newer.
func Transport() *http.Transport {
	t, ok := http.DefaultTransport.(*http.Transport)
	if ok {
		t = t.Clone()
	} else {
		t = &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			ForceAttemptHTTP2: true, MaxIdleConns: 100, IdleConnTimeout: 90 * time.Second,
			TLSHandshakeTimeout: 10 * time.Second, ExpectContinueTimeout: time.Second,
		}
	}
	if t.TLSClientConfig == nil {
		t.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	} else if t.TLSClientConfig.MinVersion < tls.VersionTLS12 {
		t.TLSClientConfig.MinVersion = tls.VersionTLS12
	}
	return t
}

// IsHTTPSOrLoopbackURL reports whether u uses HTTPS or plain HTTP on a loopback
// host. Loopback HTTP keeps local fixtures usable without exposing credentials
// on a network.
func IsHTTPSOrLoopbackURL(u *url.URL) bool {
	if u == nil || u.Host == "" || u.User != nil {
		return false
	}
	if strings.EqualFold(u.Scheme, "https") {
		return true
	}
	if !strings.EqualFold(u.Scheme, "http") {
		return false
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// HTTPClient is a thin JSON/multipart client around net/http.
type HTTPClient struct {
	baseURL     string
	headers     http.Header
	tokenSource func(context.Context) (string, error)
	httpc       *http.Client
}

// NewHTTPClient builds an HTTPClient with the given credentials and timeout.
// If apiKey is set it takes precedence over token.
func NewHTTPClient(baseURL, apiKey, token string, timeout time.Duration) *HTTPClient {
	headers := http.Header{}
	headers.Set("Accept", "application/json")
	headers.Set("User-Agent", userAgent)
	switch {
	case apiKey != "":
		headers.Set("X-Api-Key", apiKey)
	case token != "":
		headers.Set("Authorization", "Bearer "+token)
	}

	return &HTTPClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		headers: headers,
		httpc: &http.Client{
			Transport: Transport(),
			Timeout:   timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return errors.New("stopped after 10 consecutive requests")
				}
				if len(via) > 0 && (req.URL.Scheme != via[0].URL.Scheme || !strings.EqualFold(req.URL.Host, via[0].URL.Host)) {
					downgrade := strings.EqualFold(via[0].URL.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https")
					if downgrade || (via[0].Method != http.MethodGet && via[0].Method != http.MethodHead) || req.Body != nil {
						return sdkerrors.ErrUnsafeRedirect
					}
					req.Header.Del("Authorization")
					req.Header.Del("X-Api-Key")
					req.Header.Del("Referer")
					query := req.URL.Query()
					query.Del(signerAccessCodeParam)
					req.URL.RawQuery = query.Encode()
				}
				return nil
			},
		},
	}
}

// NewHTTPClientWithTokenSource builds an HTTPClient that resolves a bearer
// token for every request; it carries no fixed credential. It is used
// for OAuth connections, whose access tokens expire and are renewed.
func NewHTTPClientWithTokenSource(baseURL string, tokenSource func(context.Context) (string, error), timeout time.Duration) *HTTPClient {
	c := NewHTTPClient(baseURL, "", "", timeout)
	c.tokenSource = tokenSource
	return c
}

// BaseURL returns the API base URL the client was constructed with (with any
// trailing slash trimmed). It is used to build browser-facing URLs.
func (c *HTTPClient) BaseURL() string { return c.baseURL }

// authorize resolves the per-request bearer token, if the client has a token
// source, and sets it on req. Requests that opted out of authentication are
// left alone.
func (c *HTTPClient) authorize(ctx context.Context, req *http.Request, noAuth bool) error {
	if c.tokenSource == nil || noAuth {
		return nil
	}
	token, err := c.tokenSource(ctx)
	if err != nil {
		return fmt.Errorf("assinafy: resolve access token: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return nil
}

// Request is a fluent builder for outgoing API requests.
type Request struct {
	client   *HTTPClient
	method   string
	path     string
	query    url.Values
	headers  http.Header
	noAuth   bool
	noReplay bool
	body     any
	rawBody  []byte
	err      error
}

// NewRequest creates a Request bound to this client. Path must start with "/".
func (c *HTTPClient) NewRequest(method, path string) *Request {
	return &Request{
		client:  c,
		method:  method,
		path:    path,
		query:   url.Values{},
		headers: http.Header{},
	}
}

// SetAcceptLanguage selects the message language during client construction.
func (c *HTTPClient) SetAcceptLanguage(language string) {
	if language != "" {
		c.headers.Set("Accept-Language", language)
	}
}

// WithQueryValue sends a query parameter even when its value is empty.
func (r *Request) WithQueryValue(key, value string) *Request {
	r.query.Set(key, value)
	return r
}

// WithQuery sets a single query parameter, dropping it if value is empty.
func (r *Request) WithQuery(key, value string) *Request {
	if value != "" {
		return r.WithQueryValue(key, value)
	}
	return r
}

// WithHeader sets a request-specific header (overrides client defaults).
func (r *Request) WithHeader(key, value string) *Request {
	r.headers.Set(key, value)
	return r
}

// WithoutAuth omits the client's API-key and bearer-token headers. It is used
// for public and signer-access-code operations.
func (r *Request) WithoutAuth() *Request {
	r.noAuth = true
	return r
}

// WithoutReplay prevents HTTP transport retries from replaying a single-use body.
func (r *Request) WithoutReplay() *Request {
	r.noReplay = true
	return r
}

// signerAccessCodeParam is the query parameter that carries a signer access code.
const signerAccessCodeParam = "signer-access-code"

// WithSignerAccessCode authenticates the request with a signer access code
// only: the code travels as the signer-access-code query parameter and the
// client's API key or bearer token is never sent. An empty code fails the
// request locally with errors.ErrInvalidInput rather than falling back to the
// workspace credential.
func (r *Request) WithSignerAccessCode(code string) *Request {
	r.noAuth = true
	if err := ValidateSignerAccessCode(code); err != nil {
		r.err = err
		return r
	}
	r.query.Set(signerAccessCodeParam, code)
	return r
}

// ValidateSignerAccessCode rejects an empty or blank signer access code.
func ValidateSignerAccessCode(code string) error {
	if strings.TrimSpace(code) == "" {
		return fmt.Errorf("%w: signer access code is empty", sdkerrors.ErrInvalidInput)
	}
	return nil
}

// WithBody sets a JSON-encoded body.
func (r *Request) WithBody(body any) *Request {
	r.body = body
	r.rawBody = nil
	return r
}

// WithRawBody sets a raw byte body. Caller must also call WithHeader for Content-Type.
func (r *Request) WithRawBody(body []byte) *Request {
	r.rawBody = body
	r.body = nil
	return r
}

// Response carries the parsed result and surrounding HTTP metadata.
type Response struct {
	// StatusCode is the HTTP status, independent of the JSON envelope status.
	StatusCode int
	// Headers include pagination and rate-limit metadata.
	Headers http.Header
}

// Execute runs the request and decodes the response data envelope into result.
func (r *Request) Execute(ctx context.Context, result any) (*Response, error) {
	return r.client.do(ctx, r, result)
}

func (c *HTTPClient) do(ctx context.Context, r *Request, result any) (*Response, error) {
	if r.err != nil {
		return nil, r.err
	}
	if err := validatePath(r.path); err != nil {
		return nil, err
	}
	target := c.baseURL + r.path
	if len(r.query) > 0 {
		target += "?" + r.query.Encode()
	}

	var body io.Reader
	contentType := ""
	switch {
	case r.rawBody != nil:
		body = bytes.NewReader(r.rawBody)
	case r.body != nil:
		buf, err := json.Marshal(r.body)
		if err != nil {
			return nil, fmt.Errorf("assinafy: marshal request body: %w", err)
		}
		body = bytes.NewReader(buf)
		contentType = "application/json"
	}

	req, err := c.newRequest(ctx, r.method, target, body, r.noAuth)
	if err != nil {
		return nil, err
	}
	if r.noReplay {
		req.GetBody = nil
	}
	if contentType != "" && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, vs := range r.headers {
		req.Header[k] = vs
	}

	resp, err := c.httpc.Do(req)
	if err != nil {
		return nil, newNetworkError(err)
	}
	defer func() { _ = resp.Body.Close() }()

	return parseResponse(resp, result)
}

// newRequest builds a request carrying the client's default headers and
// credential. noAuth leaves out the API key and bearer token.
func (c *HTTPClient) newRequest(ctx context.Context, method, target string, body io.Reader, noAuth bool) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, fmt.Errorf("assinafy: build request: %w", RedactTransportError(err))
	}
	for k, vs := range c.headers {
		if noAuth && (k == "Authorization" || k == "X-Api-Key") {
			continue
		}
		req.Header[k] = append(req.Header[k], vs...)
	}
	if err := c.authorize(ctx, req, noAuth); err != nil {
		return nil, err
	}
	return req, nil
}

// UploadMultipart sends a multipart/form-data POST with the file in a "file"
// part followed by formFields. A nonempty idempotencyKey is sent as the
// Idempotency-Key header without automatic replay.
func (c *HTTPClient) UploadMultipart(ctx context.Context, path, fileName string, fileContent []byte, formFields map[string]string, idempotencyKey string, result any) (*Response, error) {
	if err := validatePath(path); err != nil {
		return nil, err
	}
	if strings.TrimSpace(fileName) == "" {
		return nil, fmt.Errorf("%w: upload file name is empty", sdkerrors.ErrInvalidInput)
	}
	if len(fileContent) == 0 {
		return nil, fmt.Errorf("%w: upload file is empty", sdkerrors.ErrInvalidInput)
	}

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)

	part, err := w.CreateFormFile("file", fileName)
	if err != nil {
		return nil, fmt.Errorf("assinafy: create form file: %w", err)
	}
	if _, err := part.Write(fileContent); err != nil {
		return nil, fmt.Errorf("assinafy: write form file: %w", err)
	}
	for k, v := range formFields {
		if err := w.WriteField(k, v); err != nil {
			return nil, fmt.Errorf("assinafy: write form field %q: %w", k, err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("assinafy: close multipart writer: %w", err)
	}

	req, err := c.newRequest(ctx, http.MethodPost, c.baseURL+path, &buf, false)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
		req.GetBody = nil
	}

	resp, err := c.httpc.Do(req)
	if err != nil {
		return nil, newNetworkError(err)
	}
	defer func() { _ = resp.Body.Close() }()

	return parseResponse(resp, result)
}

// Download fetches a path as raw bytes (used for artifact/page/thumbnail downloads).
func (c *HTTPClient) Download(ctx context.Context, path string, query map[string]string) ([]byte, error) {
	return c.download(ctx, path, query, false)
}

// DownloadUnauthenticatedNoRedirect retains redirect statuses for token downloads.
func (c *HTTPClient) DownloadUnauthenticatedNoRedirect(ctx context.Context, path string) ([]byte, error) {
	client := *c
	httpClient := *c.httpc
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client.httpc = &httpClient
	body, err := client.download(ctx, path, nil, true)
	var apiErr *sdkerrors.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode >= 300 && apiErr.StatusCode < 400 {
		// Expired-link redirects carry the bearer token in their HTML and Location.
		apiErr.Message = http.StatusText(apiErr.StatusCode)
		apiErr.Headers.Del("Location")
	}
	return body, err
}

// DownloadAsSigner downloads raw bytes with optional query values, authenticated
// only by a signer access code, never by the client's API key or bearer token. An
// empty code is rejected with errors.ErrInvalidInput before any request is sent.
func (c *HTTPClient) DownloadAsSigner(ctx context.Context, path string, query map[string]string, signerAccessCode string) ([]byte, error) {
	if err := ValidateSignerAccessCode(signerAccessCode); err != nil {
		return nil, err
	}
	query = maps.Clone(query)
	if query == nil {
		query = make(map[string]string, 1)
	}
	query[signerAccessCodeParam] = signerAccessCode
	return c.download(ctx, path, query, true)
}

func (c *HTTPClient) download(ctx context.Context, path string, query map[string]string, noAuth bool) ([]byte, error) {
	if err := validatePath(path); err != nil {
		return nil, err
	}
	target := c.baseURL + path
	if len(query) > 0 {
		q := url.Values{}
		for k, v := range query {
			if v != "" {
				q.Set(k, v)
			}
		}
		if len(q) > 0 {
			target += "?" + q.Encode()
		}
	}

	req, err := c.newRequest(ctx, http.MethodGet, target, nil, noAuth)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "*/*")

	resp, err := c.httpc.Do(req)
	if err != nil {
		return nil, newNetworkError(err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		// parseResponse always returns a non-nil error outside the 2xx range.
		_, err := parseResponse(resp, nil)
		return nil, err
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, newNetworkError(fmt.Errorf("read response body: %w", err))
	}
	return body, nil
}

func newNetworkError(err error) *sdkerrors.NetworkError {
	return &sdkerrors.NetworkError{Err: RedactTransportError(err)}
}

var tokenPathPattern = regexp.MustCompile(`(/(?:embed/sessions|signers/downloads)/)[^\s"'<>?#]+`)

// RedactTransportError removes query and path credentials from transport errors
// while preserving the underlying cause for errors.Is and errors.As.
func RedactTransportError(err error) error {
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		if err != nil {
			if message := tokenPathPattern.ReplaceAllString(err.Error(), "${1}[REDACTED]"); message != err.Error() {
				return &redactedError{cause: err, message: message}
			}
		}
		return err
	}
	clean := *urlErr
	clean.URL = tokenPathPattern.ReplaceAllString(clean.URL, "${1}[REDACTED]")
	if parsed, err := url.Parse(clean.URL); err == nil {
		parsed.RawQuery = ""
		parsed.User = nil
		clean.URL = parsed.String()
	} else if before, _, found := strings.Cut(clean.URL, "?"); found {
		clean.URL = before
	}
	if clean.Err != nil {
		message := tokenPathPattern.ReplaceAllString(clean.Err.Error(), "${1}[REDACTED]")
		// net/http includes the raw Location in errors raised before CheckRedirect.
		if before, _, found := strings.Cut(message, "?"); found {
			message = before + "?[REDACTED]"
		}
		if message != clean.Err.Error() {
			clean.Err = &redactedError{cause: clean.Err, message: message}
		}
	}
	return &clean
}

type redactedError struct {
	cause   error
	message string
}

// Error returns a message with credential-bearing URL components removed.
func (e *redactedError) Error() string { return e.message }

// Unwrap preserves the cause for errors.Is and errors.As.
func (e *redactedError) Unwrap() error { return e.cause }

func validatePath(path string) error {
	if path == "/" {
		return nil
	}
	if !strings.HasPrefix(path, "/") {
		return fmt.Errorf("%w: request path must start with a slash", sdkerrors.ErrInvalidInput)
	}
	for _, segment := range strings.Split(path[1:], "/") {
		decoded, err := url.PathUnescape(segment)
		if err != nil {
			return fmt.Errorf("%w: request path contains an invalid parameter", sdkerrors.ErrInvalidInput)
		}
		for _, part := range strings.Split(strings.ReplaceAll(decoded, "\\", "/"), "/") {
			if strings.TrimSpace(part) == "" || part == "." || part == ".." {
				return fmt.Errorf("%w: request path contains an invalid parameter", sdkerrors.ErrInvalidInput)
			}
		}
	}
	return nil
}

// envelope mirrors the shared response wrapper documented at
// https://api.assinafy.com.br/v1/docs.
type envelope struct {
	// Status holds the numeric API status or a resource-specific value.
	Status json.RawMessage `json:"status"`
	// Message describes the outcome in the selected language.
	Message string `json:"message"`
	// Code identifies the API error independently of language. An unmatched
	// route sends the number 0, which carries no code.
	Code any `json:"code"`
	// TotalCredits is the quoted amount on a credit ceiling refusal.
	TotalCredits *float64 `json:"total_credits"`
	// MaxTotalCredits is the submitted ceiling, including an explicit zero.
	MaxTotalCredits *float64 `json:"max_total_credits"`
	// Errors contains field-level validation failures.
	Errors []sdkerrors.FieldError `json:"errors"`
	// Data holds the operation payload for the caller’s result type.
	Data json.RawMessage `json:"data"`
	// Restrictions lists reasons a workspace cannot be deleted.
	Restrictions []sdkerrors.DeletionRestriction `json:"restrictions"`
}

func parseResponse(resp *http.Response, result any) (*Response, error) {
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, newNetworkError(fmt.Errorf("read response body: %w", err))
	}

	out := &Response{StatusCode: resp.StatusCode, Headers: resp.Header}
	body = bytes.TrimSpace(body)

	if len(body) == 0 {
		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			return out, &sdkerrors.APIError{StatusCode: resp.StatusCode, Message: http.StatusText(resp.StatusCode), Headers: resp.Header.Clone()}
		}
		return out, nil
	}

	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
			return out, &sdkerrors.APIError{StatusCode: resp.StatusCode, Message: string(body), Headers: resp.Header.Clone()}
		}
		if result == nil {
			return nil, fmt.Errorf("assinafy: parse response: %w", err)
		}
		if err := json.Unmarshal(body, result); err != nil {
			return nil, fmt.Errorf("assinafy: unmarshal response: %w", err)
		}
		return out, nil
	}

	envStatus := resp.StatusCode
	hasEnvelopeStatus := false
	if len(env.Status) > 0 {
		var s int
		if err := json.Unmarshal(env.Status, &s); err == nil {
			envStatus = s
			hasEnvelopeStatus = true
		}
	}
	isEnvelope := hasEnvelopeStatus && (len(env.Data) > 0 || env.Message != "")

	httpFailed := resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices
	envelopeFailed := isEnvelope && (envStatus < http.StatusOK || envStatus >= http.StatusMultipleChoices)
	if httpFailed || envelopeFailed {
		statusCode := resp.StatusCode
		if !httpFailed && envelopeFailed {
			statusCode = envStatus
		}
		code, _ := env.Code.(string)
		apiErr := &sdkerrors.APIError{
			StatusCode:      statusCode,
			Message:         env.Message,
			Code:            code,
			TotalCredits:    env.TotalCredits,
			MaxTotalCredits: env.MaxTotalCredits,
			Errors:          env.Errors,
			Restrictions:    env.Restrictions,
			Headers:         resp.Header.Clone(),
		}
		if apiErr.Message == "" {
			apiErr.Message = http.StatusText(statusCode)
		}
		if hasDataPayload(env.Data) {
			var data any
			if json.Unmarshal(env.Data, &data) == nil {
				apiErr.Data = data
			}
		}
		return out, apiErr
	}

	if result == nil {
		return out, nil
	}

	switch {
	case isEnvelope && hasDataPayload(env.Data):
		if err := json.Unmarshal(env.Data, result); err != nil {
			return nil, fmt.Errorf("assinafy: unmarshal response data: %w", err)
		}
	case !isEnvelope:
		if err := json.Unmarshal(body, result); err != nil {
			return nil, fmt.Errorf("assinafy: unmarshal response: %w", err)
		}
	}

	return out, nil
}

func hasDataPayload(data json.RawMessage) bool {
	data = bytes.TrimSpace(data)
	return len(data) > 0 && !bytes.Equal(data, []byte("null"))
}
