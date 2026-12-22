package resources

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	sdkerrors "github.com/assinafy/golang-sdk/v2/errors"
	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

func decodeContractBody(t *testing.T, r *http.Request) any {
	t.Helper()
	var body any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		t.Errorf("decode body: %v", err)
	}
	return body
}

func assertNoClientAuth(t *testing.T, r *http.Request) {
	t.Helper()
	if r.Header.Get("X-Api-Key") != "" || r.Header.Get("Authorization") != "" {
		t.Errorf("public/signer request included client authentication: %v", r.Header)
	}
}

func writeJSONResponse(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, body)
}

func newTestClient(t *testing.T, handler http.HandlerFunc) (*internal.HTTPClient, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return internal.NewHTTPClient(srv.URL, "key", "", time.Second), srv
}

func TestPathEscaping(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.EscapedPath(), "/accounts/acc%2F1/signers/s%201") {
			t.Errorf("path = %q", r.URL.EscapedPath())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":200,"data":{"id":"s","full_name":"a","has_accepted_terms":false}}`)
	})

	r := NewSignerResource(httpClient, "")
	if _, err := r.Get(context.Background(), "acc/1", "s 1"); err != nil {
		t.Fatalf("Get: %v", err)
	}
}

func TestRequiredIDsAreValidatedBeforeSending(t *testing.T) {
	httpClient := internal.NewHTTPClient("http://127.0.0.1:1", "key", "", time.Second)
	for _, call := range []struct {
		name string
		fn   func() error
	}{
		{"default account", func() error {
			_, err := NewAccountResource(httpClient, "").Get(context.Background(), "")
			return err
		}},
		{"document", func() error {
			_, err := NewDocumentResource(httpClient, "account").Get(context.Background(), " ")
			return err
		}},
		{"webhook endpoint", func() error {
			_, err := NewWebhookResource(httpClient, "account").GetEndpoint(context.Background(), "", "")
			return err
		}},
		{"nested id", func() error {
			_, err := NewSignerResource(httpClient, "account").Get(context.Background(), "", "")
			return err
		}},
	} {
		t.Run(call.name, func(t *testing.T) {
			if err := call.fn(); !errors.Is(err, sdkerrors.ErrInvalidInput) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestRequiredArrayBodiesEncodeAsArrays(t *testing.T) {
	for _, tc := range []struct {
		name, want, response string
		call                 func(*internal.HTTPClient) error
	}{
		{"sign assignment", `[]`, "", func(h *internal.HTTPClient) error {
			return NewAssignmentResource(h).Sign(context.Background(), "document", "assignment", "code", nil)
		}},
		{"sign multiple", `{"document_ids":[]}`, "", func(h *internal.HTTPClient) error {
			return NewSignerDocumentResource(h).SignMultiple(context.Background(), "code", nil)
		}},
		{"decline multiple", `{"decline_reason":"reason","document_ids":[]}`, "", func(h *internal.HTTPClient) error {
			return NewSignerDocumentResource(h).DeclineMultiple(context.Background(), "code", nil, "reason")
		}},
		{"validate multiple", `[]`, "", func(h *internal.HTTPClient) error {
			_, err := NewFieldResource(h, "account").ValidateMultipleAuthenticated(context.Background(), "", nil)
			return err
		}},
		{"create from template", `{"signers":[]}`, `{"status":200,"data":{}}`, func(h *internal.HTTPClient) error {
			_, err := NewDocumentResource(h, "account").CreateFromTemplate(context.Background(), "", "template", nil, nil)
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				var got, want any
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Errorf("decode body: %v", err)
				}
				if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
					t.Fatalf("decode expected body: %v", err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("body = %#v, want %#v", got, want)
				}
				response := tc.response
				if response == "" {
					response = `{"status":200,"data":[]}`
				}
				_, _ = io.WriteString(w, response)
			})
			if err := tc.call(httpClient); err != nil {
				t.Fatalf("call: %v", err)
			}
		})
	}
}

// TestSignerAccessCodeMethodsRejectEmptyCode checks that no method taking a
// signer access code reaches the network, and so can never fall back to the
// workspace credential, when the code is empty.
func TestSignerAccessCodeMethodsRejectEmptyCode(t *testing.T) {
	httpClient, _ := newTestClient(t, func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("request sent without a signer access code: %s %s", r.Method, r.URL)
	})
	ctx := context.Background()
	signers := NewSignerResource(httpClient, "acc")
	documents := NewSignerDocumentResource(httpClient)
	workspaceDocuments := NewDocumentResource(httpClient, "acc")
	assignments := NewAssignmentResource(httpClient)
	fields := NewFieldResource(httpClient, "acc")
	png := []byte("\x89PNG\r\n\x1a\n")

	opts := models.SignOptions{ScrolledToEnd: true}
	calls := map[string]func(code string) error{
		"Signers.GetWorkflow":                          func(c string) error { _, err := signers.GetWorkflow(ctx, c); return err },
		"Signers.Approve":                              func(c string) error { return signers.Approve(ctx, c, opts) },
		"Signers.Handoff":                              func(c string) error { return signers.Handoff(ctx, c, &models.SignerHandoffRequest{}) },
		"Assignments.SignWithOptions":                  func(c string) error { _, err := assignments.SignWithOptions(ctx, "d", "a", c, nil, opts); return err },
		"SignerDocuments.SignMultipleWithOptions":      func(c string) error { return documents.SignMultipleWithOptions(ctx, c, []string{"d"}, opts) },
		"Signers.StartCertificateSignatureWithOptions": func(c string) error { _, err := signers.StartCertificateSignatureWithOptions(ctx, c, opts); return err },
		"Signers.CompleteCertificateSignatureWithOptions": func(c string) error {
			_, err := signers.CompleteCertificateSignatureWithOptions(ctx, c, nil, opts)
			return err
		},
		"Signers.GetTheme":                     func(c string) error { _, err := signers.GetTheme(ctx, c); return err },
		"Signers.DownloadLogo":                 func(c string) error { _, err := signers.DownloadLogo(ctx, c); return err },
		"SignerDocuments.RequestCertifiedCopy": func(c string) error { _, err := documents.RequestCertifiedCopy(ctx, c, nil); return err },
		"SignerDocuments.GetCurrentWithParams": func(c string) error { _, err := documents.GetCurrentWithParams(ctx, "s", c, nil); return err },
		"Assignments.GetSigningInfoWithParams": func(c string) error { _, err := assignments.GetSigningInfoWithParams(ctx, c, nil); return err },
		"Signers.GetSelf":                      func(c string) error { _, err := signers.GetSelf(ctx, c); return err },
		"Signers.GetIdentityVerification":      func(c string) error { _, err := signers.GetIdentityVerification(ctx, c); return err },
		"Signers.StartIdentityVerification": func(c string) error {
			_, err := signers.StartIdentityVerification(ctx, c, &models.StartIdentityVerificationRequest{Consent: true})
			return err
		},
		"Signers.AcceptTerms":              func(c string) error { _, err := signers.AcceptTerms(ctx, c); return err },
		"Signers.AcceptTermsOnly":          func(c string) error { return signers.AcceptTermsOnly(ctx, c) },
		"Signers.SetLanguage":              func(c string) error { _, err := signers.SetLanguage(ctx, c, "en"); return err },
		"Signers.StopReminders":            func(c string) error { return signers.StopReminders(ctx, c) },
		"Signers.VerifyOTP":                func(c string) error { return signers.VerifyOTP(ctx, c, "123456") },
		"Signers.VerifyEmail":              func(c string) error { return signers.VerifyEmail(ctx, c, "123456") },
		"Signers.ConfirmData":              func(c string) error { return signers.ConfirmData(ctx, "doc", c, nil) },
		"Signers.ConfirmDataAndGet":        func(c string) error { _, err := signers.ConfirmDataAndGet(ctx, "doc", c, nil); return err },
		"Signers.UploadSignature":          func(c string) error { return signers.UploadSignature(ctx, c, "signature", png) },
		"Signers.UploadSignatureWithReuse": func(c string) error { return signers.UploadSignatureWithReuse(ctx, c, "signature", true, png) },
		"Signers.UploadSignatureWithContentType": func(c string) error {
			return signers.UploadSignatureWithContentType(ctx, c, "signature", "image/png", png)
		},
		"Signers.DownloadSignature":            func(c string) error { _, err := signers.DownloadSignature(ctx, c, "signature"); return err },
		"Signers.StartCertificateSignature":    func(c string) error { _, err := signers.StartCertificateSignature(ctx, c); return err },
		"Signers.CompleteCertificateSignature": func(c string) error { _, err := signers.CompleteCertificateSignature(ctx, c, nil); return err },
		"SignerDocuments.GetCurrent":           func(c string) error { _, err := documents.GetCurrent(ctx, "s", c); return err },
		"SignerDocuments.List":                 func(c string) error { _, err := documents.List(ctx, "s", c, nil); return err },
		"SignerDocuments.Search":               func(c string) error { _, err := documents.Search(ctx, "s", c, nil); return err },
		"SignerDocuments.SearchAll":            func(c string) error { _, err := documents.SearchAll(ctx, "s", c, "x"); return err },
		"SignerDocuments.SearchAllWithParams": func(c string) error {
			_, err := documents.SearchAllWithParams(ctx, "s", c, &models.ListParams{EnvelopeID: "e"})
			return err
		},
		"SignerDocuments.SignMultiple":    func(c string) error { return documents.SignMultiple(ctx, c, []string{"d"}) },
		"SignerDocuments.DeclineMultiple": func(c string) error { return documents.DeclineMultiple(ctx, c, []string{"d"}, "no") },
		"SignerDocuments.Download":        func(c string) error { _, err := documents.Download(ctx, "s", "d", "original", c); return err },
		"Documents.GetAsSigner":           func(c string) error { _, err := workspaceDocuments.GetAsSigner(ctx, "d", c, nil); return err },
		"Documents.DownloadAsSigner": func(c string) error {
			_, err := workspaceDocuments.DownloadAsSigner(ctx, "d", "original", c)
			return err
		},
		"Documents.ThumbnailAsSigner": func(c string) error {
			_, err := workspaceDocuments.ThumbnailAsSigner(ctx, "d", "original", c)
			return err
		},
		"Documents.DownloadPageAsSigner": func(c string) error {
			_, err := workspaceDocuments.DownloadPageAsSigner(ctx, "d", "p", "original", c)
			return err
		},
		"Assignments.SignAndGet":              func(c string) error { _, err := assignments.SignAndGet(ctx, "d", "a", c, nil); return err },
		"Assignments.Sign":                    func(c string) error { return assignments.Sign(ctx, "d", "a", c, nil) },
		"Assignments.Decline":                 func(c string) error { return assignments.Decline(ctx, "d", "a", c, "no") },
		"Assignments.GetSigningInfo":          func(c string) error { _, err := assignments.GetSigningInfo(ctx, c); return err },
		"Assignments.GetSigningInfoWithTerms": func(c string) error { _, err := assignments.GetSigningInfoWithTerms(ctx, c, true); return err },
		"Fields.Validate":                     func(c string) error { _, err := fields.Validate(ctx, "", "f", c, nil); return err },
		"Fields.ValidateMultiple":             func(c string) error { _, err := fields.ValidateMultiple(ctx, "", c, nil); return err },
	}
	for name, call := range calls {
		for _, code := range []string{"", " \t"} {
			if err := call(code); !errors.Is(err, sdkerrors.ErrInvalidInput) {
				t.Errorf("%s(%q) error = %v, want ErrInvalidInput", name, code, err)
			}
		}
	}
}
