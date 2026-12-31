package internal

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	sdkerrors "github.com/assinafy/golang-sdk/v2/errors"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type failingReadCloser struct{}

func (failingReadCloser) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
func (failingReadCloser) Close() error             { return nil }

func TestIsHTTPSOrLoopbackURL(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want bool
	}{
		{"https://api.assinafy.com.br/v1", true},
		{"http://localhost:8080", true},
		{"http://127.0.0.1:8080", true},
		{"http://[::1]:8080", true},
		{"http://api.assinafy.com.br/v1", false},
		{"https:///v1", false},
		{"https://user:password@api.assinafy.com.br/v1", false},
		{"ftp://localhost", false},
	} {
		u, err := url.Parse(tc.raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := IsHTTPSOrLoopbackURL(u); got != tc.want {
			t.Errorf("IsHTTPSOrLoopbackURL(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
	if IsHTTPSOrLoopbackURL(nil) {
		t.Error("nil URL was accepted")
	}
}

func TestHTTPClientParsesWrappedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":200,"message":"","data":{"id":"doc_123"}}`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	var result struct {
		ID string `json:"id"`
	}

	_, err := client.NewRequest(http.MethodGet, "/documents/doc_123").Execute(context.Background(), &result)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.ID != "doc_123" {
		t.Fatalf("unexpected id: %s", result.ID)
	}
}

func TestHTTPClientPreservesDeletionRestrictions(t *testing.T) {
	client := NewHTTPClient("https://example.test", "key", "", time.Second)
	client.httpc.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusBadRequest,
			Header:     make(http.Header),
			Body: io.NopCloser(strings.NewReader(
				`{"status":400,"message":"blocked","restrictions":[{"code":"ActivePaidSubscription","message":"active subscription","account_ids":["account-1"]}]}`,
			)),
			Request: req,
		}, nil
	})

	_, err := client.NewRequest(http.MethodDelete, "/accounts/account-1").Execute(context.Background(), nil)
	var apiErr *sdkerrors.APIError
	if !errors.As(err, &apiErr) || len(apiErr.Restrictions) != 1 ||
		apiErr.Restrictions[0].Code != "ActivePaidSubscription" ||
		len(apiErr.Restrictions[0].AccountIDs) != 1 || apiErr.Restrictions[0].AccountIDs[0] != "account-1" {
		t.Fatalf("error = %#v", err)
	}
}

func TestHTTPClientPreservesStructuredErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"conflict", http.StatusConflict, `{"status":409,"message":"Reload the contract","code":"ContractChanged"}`},
		{"validation", http.StatusBadRequest, `{"status":400,"message":"Invalid contract","errors":[{"field":"title","code":"Required","message":"Title is required"},{"field":null,"code":"InvalidTerm","message":"Invalid term"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := &http.Response{StatusCode: tc.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(tc.body))}
			_, err := parseResponse(response, nil)
			var apiErr *sdkerrors.APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != tc.status {
				t.Fatalf("error = %v, want APIError status %d", err, tc.status)
			}
			if tc.status == http.StatusConflict {
				if apiErr.Code != "ContractChanged" {
					t.Fatalf("Code = %q", apiErr.Code)
				}
				return
			}
			if len(apiErr.Errors) != 2 || apiErr.Errors[0].Field == nil || *apiErr.Errors[0].Field != "title" ||
				apiErr.Errors[0].Code != "Required" || apiErr.Errors[0].Message != "Title is required" ||
				apiErr.Errors[1].Field != nil || apiErr.Errors[1].Code != "InvalidTerm" {
				t.Fatalf("Errors = %#v", apiErr.Errors)
			}
		})
	}
}

func TestHTTPClientBaseURL(t *testing.T) {
	if got := NewHTTPClient("https://example.com/v1/", "", "", time.Second).BaseURL(); got != "https://example.com/v1" {
		t.Fatalf("BaseURL() = %q", got)
	}
}

func TestHTTPClientRejectsInvalidPathsBeforeSending(t *testing.T) {
	client := NewHTTPClient("https://example.test", "key", "", time.Second)
	sent := 0
	client.httpc.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		sent++
		return nil, errors.New("unexpected request")
	})

	for _, path := range []string{
		"documents/id",
		"/documents/",
		"/accounts//documents",
		"/documents/%20",
		"/documents/.",
		"/documents/..",
		"/accounts/..%2Fother/documents",
		"/accounts/..%5Cother/documents",
	} {
		if _, err := client.NewRequest(http.MethodGet, path).Execute(context.Background(), nil); !errors.Is(err, sdkerrors.ErrInvalidInput) {
			t.Errorf("path %q error = %v", path, err)
		}
		if _, err := client.Download(context.Background(), path, nil); !errors.Is(err, sdkerrors.ErrInvalidInput) {
			t.Errorf("download path %q error = %v", path, err)
		}
	}
	if sent != 0 {
		t.Fatalf("sent %d invalid requests", sent)
	}
}

func TestHTTPClientRejectsInvalidMultipartInputs(t *testing.T) {
	client := NewHTTPClient("https://example.test", "key", "", time.Second)
	for _, tc := range []struct {
		name, path, fileName string
		content              []byte
	}{
		{name: "path", path: "/accounts//documents", fileName: "a.pdf", content: []byte("x")},
		{name: "file name", path: "/accounts/a/documents", fileName: " ", content: []byte("x")},
		{name: "content", path: "/accounts/a/documents", fileName: "a.pdf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := client.UploadMultipart(context.Background(), tc.path, tc.fileName, tc.content, nil, "", nil); !errors.Is(err, sdkerrors.ErrInvalidInput) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestHTTPClientEncodesHeadersQueryAndJSONBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/documents" || r.URL.Query().Get("search") != "a b" {
			t.Errorf("request = %s %s", r.Method, r.URL.String())
		}
		if r.Header.Get("Accept-Language") != "en" {
			t.Error("preferred language missing")
		}
		if _, exists := r.URL.Query()["empty"]; exists {
			t.Error("empty query value must be omitted")
		}
		if r.Header.Get("Authorization") != "Bearer token" || r.Header.Get("X-Api-Key") != "" {
			t.Errorf("authentication headers = %v", r.Header)
		}
		if r.Header.Get("Accept") != "application/json" || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("User-Agent") == "" {
			t.Errorf("content headers = %v", r.Header)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["name"] != "contract" {
			t.Errorf("body = %v, error = %v", body, err)
		}
		_, _ = w.Write([]byte(`{"status":200,"data":null}`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "", "token", time.Second)
	client.SetAcceptLanguage("en")
	_, err := client.NewRequest(http.MethodPost, "/documents").
		WithQuery("search", "a b").
		WithQuery("empty", "").
		WithBody(map[string]string{"name": "contract"}).
		Execute(context.Background(), nil)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
}

func TestHTTPClientPrefersAPIKey(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "key" || r.Header.Get("Authorization") != "" {
			t.Errorf("authentication headers = %v", r.Header)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "token", time.Second)
	if _, err := client.NewRequest(http.MethodGet, "/").Execute(context.Background(), nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}
}

func TestHTTPClientOmitsConfiguredAuth(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") != "" || r.Header.Get("Authorization") != "" {
			t.Errorf("authentication headers = %v", r.Header)
		}
		if r.URL.Path == "/download" {
			_, _ = w.Write([]byte("file"))
			return
		}
		_, _ = w.Write([]byte(`{"status":200,"data":null}`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "secret", "", time.Second)
	if _, err := client.NewRequest(http.MethodGet, "/public").WithoutAuth().Execute(context.Background(), nil); err != nil {
		t.Fatalf("WithoutAuth: %v", err)
	}
	got, err := client.DownloadUnauthenticatedNoRedirect(context.Background(), "/download")
	if err != nil || string(got) != "file" {
		t.Fatalf("DownloadUnauthenticatedNoRedirect = %q, %v", got, err)
	}
}

func TestSignerAccessCodeRequestsNeverCarryWorkspaceCredentials(t *testing.T) {
	sent := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent++
		if r.Header.Get("X-Api-Key") != "" || r.Header.Get("Authorization") != "" {
			t.Errorf("authentication headers = %v", r.Header)
		}
		if got := r.URL.Query().Get("signer-access-code"); got != "code-1" {
			t.Errorf("signer-access-code = %q", got)
		}
		if r.URL.Path == "/signature/signature" {
			_, _ = w.Write([]byte("png"))
			return
		}
		_, _ = w.Write([]byte(`{"status":200,"data":null}`))
	}))
	defer server.Close()

	for name, client := range map[string]*HTTPClient{
		"api key":      NewHTTPClient(server.URL, "secret", "", time.Second),
		"bearer":       NewHTTPClient(server.URL, "", "token", time.Second),
		"token source": NewHTTPClientWithTokenSource(server.URL, func(context.Context) (string, error) { return "oauth", nil }, time.Second),
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			if _, err := client.NewRequest(http.MethodGet, "/signers/self").WithSignerAccessCode("code-1").Execute(ctx, nil); err != nil {
				t.Fatalf("Execute: %v", err)
			}
			query := map[string]string{"artifact": "original", "signer-access-code": "wrong"}
			if got, err := client.DownloadAsSigner(ctx, "/signature/signature", query, "code-1"); err != nil || string(got) != "png" {
				t.Fatalf("DownloadAsSigner = %q, %v", got, err)
			}
			if query["signer-access-code"] != "wrong" {
				t.Errorf("DownloadAsSigner mutated query: %v", query)
			}
			for _, code := range []string{"", "  "} {
				if _, err := client.NewRequest(http.MethodGet, "/signers/self").WithSignerAccessCode(code).Execute(ctx, nil); !errors.Is(err, sdkerrors.ErrInvalidInput) {
					t.Errorf("Execute(%q) error = %v", code, err)
				}
				if _, err := client.DownloadAsSigner(ctx, "/signature/signature", nil, code); !errors.Is(err, sdkerrors.ErrInvalidInput) {
					t.Errorf("DownloadAsSigner(%q) error = %v", code, err)
				}
			}
		})
	}
	if sent != 6 {
		t.Errorf("requests sent = %d, want 6", sent)
	}
}

func TestHTTPClientRejectsTerminalRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	for _, call := range []struct {
		name string
		fn   func() error
	}{
		{"json", func() error {
			_, err := client.NewRequest(http.MethodGet, "/json").Execute(context.Background(), nil)
			return err
		}},
		{"download", func() error {
			_, err := client.Download(context.Background(), "/download", nil)
			return err
		}},
	} {
		t.Run(call.name, func(t *testing.T) {
			var apiErr *sdkerrors.APIError
			if err := call.fn(); !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusFound {
				t.Fatalf("error = %#v, want APIError status 302", err)
			}
		})
	}
}

func TestHTTPClientRedactsSignerCodeFromNetworkErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	server.Close()
	client := NewHTTPClient(server.URL, "", "", time.Second)
	const secret = "signer-secret-code"

	for _, call := range []struct {
		name string
		fn   func(context.Context) error
	}{
		{"json", func(ctx context.Context) error {
			_, err := client.NewRequest(http.MethodGet, "/sign").
				WithQuery("signer-access-code", secret).
				Execute(ctx, nil)
			return err
		}},
		{"download", func(ctx context.Context) error {
			_, err := client.DownloadAsSigner(ctx, "/signature/signature", nil, secret)
			return err
		}},
	} {
		t.Run(call.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			err := call.fn(ctx)
			var networkErr *sdkerrors.NetworkError
			if !errors.As(err, &networkErr) || !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %#v, want NetworkError wrapping context.Canceled", err)
			}
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("network error leaked signer code: %v", err)
			}
		})
	}
}

func TestHTTPClientRedactsSignerCodeFromMalformedRedirectErrors(t *testing.T) {
	const secret = "signer-secret-code"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/%?"+r.URL.RawQuery)
		w.WriteHeader(http.StatusFound)
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "", "", time.Second)
	_, err := client.NewRequest(http.MethodGet, "/signers/self").
		WithSignerAccessCode(secret).
		Execute(context.Background(), nil)
	var networkErr *sdkerrors.NetworkError
	if !errors.As(err, &networkErr) {
		t.Fatalf("error = %v, want NetworkError", err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("network error exposed signer access code: %v", err)
	}
}

func TestRedactTransportErrorPreservesTheCause(t *testing.T) {
	cause := url.EscapeError("%")
	original := &url.Error{
		Op:  "Get",
		URL: "https://example.test/signers/self?signer-access-code=secret",
		Err: fmt.Errorf("redirect /%%?signer-access-code=secret: %w", cause),
	}
	err := RedactTransportError(original)
	var escapeErr url.EscapeError
	if !errors.Is(err, cause) || !errors.As(err, &escapeErr) {
		t.Fatalf("error lost the original cause: %v", err)
	}
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("error exposed signer access code: %v", err)
	}
	if !strings.Contains(original.Error(), "secret") {
		t.Fatal("the original error was mutated")
	}
}

func TestHTTPClientClassifiesResponseBodyReadFailuresAsNetworkErrors(t *testing.T) {
	client := NewHTTPClient("https://example.test", "key", "", time.Second)
	client.httpc.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       failingReadCloser{},
			Request:    req,
		}, nil
	})

	for _, call := range []struct {
		name string
		fn   func() error
	}{
		{"json", func() error {
			_, err := client.NewRequest(http.MethodGet, "/json").Execute(context.Background(), nil)
			return err
		}},
		{"download", func() error {
			_, err := client.Download(context.Background(), "/download", nil)
			return err
		}},
	} {
		t.Run(call.name, func(t *testing.T) {
			err := call.fn()
			var networkErr *sdkerrors.NetworkError
			if !errors.As(err, &networkErr) || !errors.Is(err, io.ErrUnexpectedEOF) || !sdkerrors.IsRetryable(err) {
				t.Fatalf("error = %#v, want retryable NetworkError wrapping io.ErrUnexpectedEOF", err)
			}
		})
	}
}

func TestHTTPClientParsesBareObjectWithStatusField(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"doc_123","status":"uploaded"}`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	var result struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}

	_, err := client.NewRequest(http.MethodGet, "/documents/doc_123").Execute(context.Background(), &result)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != "uploaded" {
		t.Fatalf("unexpected status: %s", result.Status)
	}
}

func TestHTTPClientParsesBareArrayResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"doc_123"}]`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	var result []struct {
		ID string `json:"id"`
	}

	_, err := client.NewRequest(http.MethodGet, "/documents").Execute(context.Background(), &result)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result) != 1 || result[0].ID != "doc_123" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestHTTPClientParsesBareObjectWithNumericStatusField(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"job_123","status":1}`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	var result struct {
		ID     string `json:"id"`
		Status int    `json:"status"`
	}

	_, err := client.NewRequest(http.MethodGet, "/jobs/job_123").Execute(context.Background(), &result)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.ID != "job_123" || result.Status != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestUnmatchedRouteKeepsItsMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"name":"Not Found","message":"Page not found.","code":0,"status":404}`))
	}))
	defer server.Close()

	_, err := NewHTTPClient(server.URL, "key", "", time.Second).NewRequest(http.MethodGet, "/missing").Execute(context.Background(), nil)
	var apiErr *sdkerrors.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound || apiErr.Message != "Page not found." || apiErr.Code != "" {
		t.Fatalf("err = %#v", err)
	}
}

func TestHTTPClientReturnsAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"status":400,"message":"bad request","data":[]}`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	resp, err := client.NewRequest(http.MethodGet, "/bad").Execute(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error")
	}

	var apiErr *sdkerrors.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected APIError, got %T", err)
	}
	if apiErr.StatusCode != http.StatusBadRequest || apiErr.Message != "bad request" {
		t.Fatalf("unexpected APIError: %#v", apiErr)
	}
	if resp == nil || resp.StatusCode != http.StatusBadRequest || apiErr.Headers.Get("Retry-After") != "2" {
		t.Fatalf("missing error response metadata: response=%#v error=%#v", resp, apiErr)
	}
}

func TestHTTPClientKeepsHTTPErrorStatusWhenEnvelopeStatusIsSuccessful(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"status":200,"message":"upstream failure","data":null}`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	_, err := client.NewRequest(http.MethodGet, "/bad").Execute(context.Background(), nil)
	var apiErr *sdkerrors.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("error = %#v, want APIError status 500", err)
	}
}

func TestHTTPClientKeepsRetryableHTTPStatusWhenEnvelopeAlsoFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"status":400,"message":"upstream request failed","data":null}`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	_, err := client.NewRequest(http.MethodGet, "/bad").Execute(context.Background(), nil)
	var apiErr *sdkerrors.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusInternalServerError || !sdkerrors.IsRetryable(err) {
		t.Fatalf("error = %#v, want retryable APIError status 500", err)
	}
}

func TestHTTPClientUsesActualHTTPStatusText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"status":200,"message":"","data":null}`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	_, err := client.NewRequest(http.MethodGet, "/bad").Execute(context.Background(), nil)
	var apiErr *sdkerrors.APIError
	if !errors.As(err, &apiErr) || apiErr.Message != http.StatusText(http.StatusInternalServerError) {
		t.Fatalf("error = %#v, want HTTP 500 status text", err)
	}
}

func TestHTTPClientStripsCredentialsOnCrossOriginRedirect(t *testing.T) {
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Api-Key"); got != "" {
			t.Errorf("redirect leaked X-Api-Key %q", got)
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("redirect leaked Authorization %q", got)
		}
		if got := r.Header.Get("Referer"); got != "" {
			t.Errorf("redirect leaked signer code in Referer %q", got)
		}
		if got := r.URL.Query().Get("signer-access-code"); got != "" {
			t.Errorf("redirect leaked signer access code in query")
		}
		_, _ = w.Write([]byte(`{"id":"ok"}`))
	}))
	defer destination.Close()

	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL+"?"+r.URL.RawQuery, http.StatusFound)
	}))
	defer source.Close()

	client := NewHTTPClient(source.URL, "key", "", time.Second)
	var result struct {
		ID string `json:"id"`
	}
	if _, err := client.NewRequest(http.MethodGet, "/redirect").
		WithQuery("signer-access-code", "secret").
		Execute(context.Background(), &result); err != nil {
		t.Fatalf("redirect request: %v", err)
	}
	if result.ID != "ok" {
		t.Errorf("redirect result = %+v", result)
	}
}

func TestHTTPClientRefusesCrossOriginRedirectWithBody(t *testing.T) {
	received := 0
	destination := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		received++
	}))
	defer destination.Close()

	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL+"?"+r.URL.RawQuery, http.StatusTemporaryRedirect)
	}))
	defer source.Close()

	client := NewHTTPClient(source.URL, "key", "", time.Second)
	_, err := client.NewRequest(http.MethodPost, "/redirect").
		WithQuery("signer-access-code", "secret").
		WithBody(map[string]string{"password": "fixture"}).
		Execute(context.Background(), nil)
	var networkErr *sdkerrors.NetworkError
	if !errors.As(err, &networkErr) || !errors.Is(err, sdkerrors.ErrUnsafeRedirect) || sdkerrors.IsRetryable(err) {
		t.Fatalf("error = %#v", err)
	}
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("error exposed signer access code")
	}
	if received != 0 {
		t.Fatalf("destination received %d requests", received)
	}
}

func TestHTTPClientRefusesCrossOriginRedirectForMutation(t *testing.T) {
	received := 0
	destination := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		received++
	}))
	defer destination.Close()

	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusFound)
	}))
	defer source.Close()

	client := NewHTTPClient(source.URL, "key", "", time.Second)
	_, err := client.NewRequest(http.MethodPost, "/redirect").Execute(context.Background(), nil)
	if !errors.Is(err, sdkerrors.ErrUnsafeRedirect) || sdkerrors.IsRetryable(err) {
		t.Fatalf("error = %#v", err)
	}
	if received != 0 {
		t.Fatalf("destination received %d requests", received)
	}
}

func TestHTTPClientRefusesHTTPSDowngrade(t *testing.T) {
	received := 0
	destination := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		received++
	}))
	defer destination.Close()

	source := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusFound)
	}))
	defer source.Close()

	client := NewHTTPClient(source.URL, "key", "", time.Second)
	client.httpc.Transport = source.Client().Transport
	_, err := client.NewRequest(http.MethodGet, "/redirect").Execute(context.Background(), nil)
	if !errors.Is(err, sdkerrors.ErrUnsafeRedirect) || sdkerrors.IsRetryable(err) {
		t.Fatalf("error = %#v", err)
	}
	if received != 0 {
		t.Fatalf("destination received %d requests", received)
	}
}

func TestHTTPClientLimitsRedirects(t *testing.T) {
	requests := 0
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		http.Redirect(w, r, server.URL+"/loop", http.StatusFound)
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	_, err := client.NewRequest(http.MethodGet, "/loop").Execute(context.Background(), nil)
	var networkErr *sdkerrors.NetworkError
	if !errors.As(err, &networkErr) || !strings.Contains(err.Error(), "stopped after 10 consecutive requests") {
		t.Fatalf("error = %#v, want redirect-limit NetworkError", err)
	}
	if requests != 10 {
		t.Fatalf("requests = %d, want 10", requests)
	}
}

func TestRequestWithRawBody(t *testing.T) {
	body := []byte{0x01, 0x02, 0x03}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("failed to read request body: %v", err)
			http.Error(w, "failed to read request body", http.StatusBadRequest)
			return
		}
		if string(got) != string(body) {
			t.Errorf("unexpected body: %v", got)
			http.Error(w, "unexpected body", http.StatusBadRequest)
			return
		}
		if r.Header.Get("Content-Type") != "image/png" {
			t.Errorf("unexpected content type: %s", r.Header.Get("Content-Type"))
			http.Error(w, "unexpected content type", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":200,"message":"","data":[]}`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	req := client.NewRequest(http.MethodPost, "/signature")
	req.WithHeader("Content-Type", "image/png")
	req.WithRawBody(body)

	if _, err := req.Execute(context.Background(), nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestHTTPClientUploadMultipart(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/accounts/a/documents" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("ParseMultipartForm: %v", err)
			http.Error(w, "invalid multipart form", http.StatusBadRequest)
			return
		}
		if got := r.FormValue("name"); got != "contract.pdf" {
			t.Errorf("name = %q", got)
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("FormFile: %v", err)
			http.Error(w, "missing file", http.StatusBadRequest)
			return
		}
		defer func() { _ = file.Close() }()
		contents, _ := io.ReadAll(file)
		if header.Filename != "contract.pdf" || string(contents) != "PDF" {
			t.Errorf("file = %q %q", header.Filename, contents)
		}
		_, _ = w.Write([]byte(`{"status":200,"data":{"id":"doc1"}}`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	var result struct {
		ID string `json:"id"`
	}
	_, err := client.UploadMultipart(context.Background(), "/accounts/a/documents", "contract.pdf", []byte("PDF"), map[string]string{"name": "contract.pdf"}, "", &result)
	if err != nil || result.ID != "doc1" {
		t.Fatalf("UploadMultipart result = %+v, error = %v", result, err)
	}
}

func TestHTTPClientDownload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/artifact" || r.URL.Query().Get("kind") != "original" {
			t.Errorf("URL = %s", r.URL.String())
		}
		if got := r.Header.Get("Accept"); got != "*/*" {
			t.Errorf("Accept = %q", got)
		}
		if _, exists := r.URL.Query()["empty"]; exists {
			t.Error("empty query value must be omitted")
		}
		_, _ = w.Write([]byte("PDF"))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	data, err := client.Download(context.Background(), "/artifact", map[string]string{"kind": "original", "empty": ""})
	if err != nil || string(data) != "PDF" {
		t.Fatalf("Download = %q, error = %v", data, err)
	}
}

func TestHTTPClientDownloadReturnsAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"status":404,"message":"missing","data":null}`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	_, err := client.Download(context.Background(), "/missing", nil)
	var apiErr *sdkerrors.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		t.Fatalf("Download error = %#v", err)
	}
}

func TestHTTPClientRejectsUnencodableBody(t *testing.T) {
	client := NewHTTPClient("https://example.com", "key", "", time.Second)
	_, err := client.NewRequest(http.MethodPost, "/bad").WithBody(make(chan int)).Execute(context.Background(), nil)
	if err == nil {
		t.Fatal("expected JSON marshal error")
	}
}

func TestHTTPClientReturnsApplicationLevelAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Request-ID", "request-1")
		_, _ = w.Write([]byte(`{"status":429,"message":"slow down","data":{"limit":1}}`))
	}))
	defer server.Close()

	client := NewHTTPClient(server.URL, "key", "", time.Second)
	resp, err := client.NewRequest(http.MethodGet, "/limited").Execute(context.Background(), nil)
	var apiErr *sdkerrors.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusTooManyRequests || apiErr.Headers.Get("X-Request-ID") != "request-1" {
		t.Fatalf("response = %#v, error = %#v", resp, err)
	}
	if apiErr.Data == nil {
		t.Fatal("expected API error data")
	}
}

func TestTokenSourceAuthenticatesEveryRequestShape(t *testing.T) {
	var calls int
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization"))
		if key := r.Header.Get("X-Api-Key"); key != "" {
			t.Errorf("token-source client sent an API key: %q", key)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":200,"data":{}}`)
	}))
	defer srv.Close()

	client := NewHTTPClientWithTokenSource(srv.URL, func(context.Context) (string, error) {
		calls++
		return fmt.Sprintf("token-%d", calls), nil
	}, time.Second)

	ctx := context.Background()
	if _, err := client.NewRequest(http.MethodGet, "/a").Execute(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := client.UploadMultipart(ctx, "/b", "f.pdf", []byte("%PDF-1.4"), nil, "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Download(ctx, "/c", nil); err != nil {
		t.Fatal(err)
	}

	// A fresh token per request is the point: an OAuth access token expires hourly.
	want := []string{"Bearer token-1", "Bearer token-2", "Bearer token-3"}
	if !reflect.DeepEqual(seen, want) {
		t.Fatalf("authorization headers = %v, want %v", seen, want)
	}
}

func TestTokenSourceIsSkippedForUnauthenticatedRequests(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("public request carried %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":200,"data":{}}`)
	}))
	defer srv.Close()

	client := NewHTTPClientWithTokenSource(srv.URL, func(context.Context) (string, error) {
		t.Error("the token source was consulted for a public request")
		return "", nil
	}, time.Second)

	ctx := context.Background()
	if _, err := client.NewRequest(http.MethodGet, "/public").WithoutAuth().Execute(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := client.DownloadUnauthenticatedNoRedirect(ctx, "/public"); err != nil {
		t.Fatal(err)
	}
}

func TestTokenSourceFailureStopsTheRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the request was sent without a token")
	}))
	defer srv.Close()

	tokenErr := errors.New("refresh token expired")
	client := NewHTTPClientWithTokenSource(srv.URL, func(context.Context) (string, error) {
		return "", tokenErr
	}, time.Second)

	ctx := context.Background()
	if _, err := client.NewRequest(http.MethodGet, "/a").Execute(ctx, nil); !errors.Is(err, tokenErr) {
		t.Errorf("JSON request err = %v", err)
	}
	if _, err := client.UploadMultipart(ctx, "/b", "f.pdf", []byte("%PDF-1.4"), nil, "", nil); !errors.Is(err, tokenErr) {
		t.Errorf("upload err = %v", err)
	}
	if _, err := client.Download(ctx, "/c", nil); !errors.Is(err, tokenErr) {
		t.Errorf("download err = %v", err)
	}
}

func TestDefaultClientRequiresTLS12(t *testing.T) {
	c := NewHTTPClient("https://api.example.test", "", "", time.Second)
	tr, ok := c.httpc.Transport.(*http.Transport)
	if !ok || tr.TLSClientConfig == nil || tr.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("default client must require TLS 1.2, got transport %#v", c.httpc.Transport)
	}
	if tr.Proxy == nil || !tr.ForceAttemptHTTP2 {
		t.Fatal("default client must keep http.DefaultTransport's proxy and HTTP/2 settings")
	}
}
