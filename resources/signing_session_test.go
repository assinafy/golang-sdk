package resources

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"testing"

	sdkerrors "github.com/assinafy/golang-sdk/v2/errors"
	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

func TestSigningWorkflow(t *testing.T) {
	ctx := t.Context()
	query := url.Values{"signer-access-code": {"code"}}
	runWireCases(t, []wireCase{
		{name: "approver", method: http.MethodGet, path: "/signers/workflow", query: query,
			response: `{"status":200,"data":{"role":"approver","handoff":null}}`,
			want:     &models.SigningWorkflow{Role: "approver"},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewSignerResource(h, "").GetWorkflow(ctx, "code")
			}},
		{name: "approve", method: http.MethodPost, path: "/signers/approve", query: query,
			jsonBody: map[string]bool{}, response: `{"status":200,"data":[]}`,
			call: func(h *internal.HTTPClient) (any, error) {
				return nil, NewSignerResource(h, "").Approve(ctx, "code", models.SignOptions{})
			}},
		{name: "signer", method: http.MethodGet, path: "/signers/workflow", query: query,
			response: `{"status":200,"data":{"role":"signer","handoff":{"documents":[{"id":"d","name":"Terms"}],"channels":["Email"],"credits":0}}}`,
			want: &models.SigningWorkflow{Role: "signer", Handoff: &models.SignerReplacementPreview{
				Documents: []models.PendingDocument{{ID: "d", Name: "Terms"}}, Channels: []string{"Email"},
			}},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewSignerResource(h, "").GetWorkflow(ctx, "code")
			}},
		{name: "handoff", method: http.MethodPost, path: "/signers/handoff", query: query,
			jsonBody: map[string]any{"document_ids": []string{"d"}, "full_name": "Recipient", "email": "next@example.test", "reason": "New contact"},
			response: `{"status":200,"data":[]}`,
			call: func(h *internal.HTTPClient) (any, error) {
				return nil, NewSignerResource(h, "").Handoff(ctx, "code", &models.SignerHandoffRequest{
					DocumentIDs: []string{"d"}, FullName: "Recipient", Email: "next@example.test", Reason: "New contact",
				})
			}},
	})
}

func TestWorkflowWritesRequireConfirmation(t *testing.T) {
	ctx := t.Context()
	h, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			t.Error("workflow decision was replayed")
			return
		}
		if r.URL.Path == "/signers/handoff" {
			assertNoClientAuth(t, r)
			w.WriteHeader(http.StatusConflict)
			writeJSONResponse(w, `{"status":409,"message":"Review the current document list before continuing."}`)
			return
		}
		http.Redirect(w, r, "/redirect", http.StatusTemporaryRedirect)
	})
	signers := NewSignerResource(h, "")
	if err := signers.Handoff(ctx, "code", &models.SignerHandoffRequest{DocumentIDs: []string{"stale"}}); !sdkerrors.IsStatusCode(err, http.StatusConflict) {
		t.Fatalf("handoff conflict = %v", err)
	}
	if err := signers.Approve(ctx, "code", models.SignOptions{}); !sdkerrors.IsStatusCode(err, http.StatusTemporaryRedirect) {
		t.Fatalf("approval redirect = %v", err)
	}
	if err := NewAssignmentResource(h).ReplaceSigner(ctx, "d", "s", &models.ReplaceSignerRequest{SignerID: "other"}); !sdkerrors.IsStatusCode(err, http.StatusTemporaryRedirect) {
		t.Fatalf("replacement redirect = %v", err)
	}
}

func TestScrollDeclaration(t *testing.T) {
	ctx := t.Context()
	opts := models.SignOptions{ScrolledToEnd: true}
	query := url.Values{"signer-access-code": {"code"}, "scrolled_to_end": {"true"}}
	runWireCases(t, []wireCase{
		{name: "open", method: http.MethodGet, path: "/sign", query: url.Values{"signer-access-code": {"code"}, "expand": {"envelope,require_scroll_to_end"}},
			response: `{"status":200,"data":{"id":"d","require_scroll_to_end":false,"current_signer":{"role":"approver"}}}`,
			want:     &models.Document{ID: "d", RequireScrollToEnd: new(false), CurrentSigner: &models.Signer{Role: "approver"}},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewAssignmentResource(h).GetSigningInfoWithParams(ctx, "code", &models.SigningDocumentParams{Expand: "envelope,require_scroll_to_end"})
			}},
		{name: "approve", method: http.MethodPost, path: "/signers/approve", query: url.Values{"signer-access-code": {"code"}},
			jsonBody: map[string]bool{"scrolled_to_end": true}, response: `{"status":200,"data":[]}`,
			call: func(h *internal.HTTPClient) (any, error) {
				return nil, NewSignerResource(h, "").Approve(ctx, "code", opts)
			}},
		{name: "single", method: http.MethodPost, path: "/documents/d/assignments/a", query: query,
			jsonBody: []models.SignDocumentItem{}, response: `{"status":200,"data":{"id":"a"}}`, want: &models.Assignment{ID: "a"},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewAssignmentResource(h).SignWithOptions(ctx, "d", "a", "code", nil, opts)
			}},
		{name: "batch", method: http.MethodPut, path: "/signers/documents/sign-multiple", query: query,
			jsonBody: map[string][]string{"document_ids": {"d", "d2"}}, response: `{"status":200,"data":[]}`,
			call: func(h *internal.HTTPClient) (any, error) {
				return nil, NewSignerDocumentResource(h).SignMultipleWithOptions(ctx, "code", []string{"d", "d2"}, opts)
			}},
		{name: "start", method: http.MethodPost, path: "/signers/certificate/start", query: query,
			response: `{"status":200,"data":{"token":"t"}}`, want: &models.StartCertificateSignatureResult{Token: "t"},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewSignerResource(h, "").StartCertificateSignatureWithOptions(ctx, "code", opts)
			}},
		{name: "complete", method: http.MethodPost, path: "/signers/certificate/complete", query: query,
			jsonBody: map[string]string{"token": "t"}, response: `{"status":200,"data":{"signerName":"Ada"}}`, want: &models.CompleteCertificateSignatureResult{SignerName: "Ada"},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewSignerResource(h, "").CompleteCertificateSignatureWithOptions(ctx, "code", &models.CompleteCertificateSignatureRequest{Token: "t"}, opts)
			}},
	})
}

func TestRequiredSignatureImage(t *testing.T) {
	uploaded := false
	h, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assertNoClientAuth(t, r)
		if r.URL.Query().Get("signer-access-code") != "code" {
			t.Error("missing signer access code")
		}
		if r.URL.Path == "/signature" && r.URL.Query().Get("type") == "signature" {
			uploaded = true
		}
		if !uploaded {
			w.WriteHeader(http.StatusBadRequest)
			writeJSONResponse(w, `{"status":400,"code":"SignatureMissing"}`)
			return
		}
		writeJSONResponse(w, `{"status":200,"data":[]}`)
	})
	ctx := t.Context()
	batch := NewSignerDocumentResource(h)
	ids := []string{"d", "d2"}
	for _, err := range []error{
		NewAssignmentResource(h).Sign(ctx, "d", "a", "code", nil),
		batch.SignMultiple(ctx, "code", ids),
	} {
		var apiErr *sdkerrors.APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusBadRequest || apiErr.Code != "SignatureMissing" {
			t.Fatalf("signing without an image = %v", err)
		}
	}
	if err := NewSignerResource(h, "").UploadSignatureWithReuse(ctx, "code", "signature", false, []byte("\x89PNG\r\n\x1a\n")); err != nil {
		t.Fatal(err)
	}
	if err := batch.SignMultiple(ctx, "code", ids); err != nil {
		t.Fatal(err)
	}
}

func TestSignerSessionOperations(t *testing.T) {
	ctx := context.Background()
	for _, failure := range []bool{false, true} {
		for _, operation := range []string{"theme", "logo", "copy", "download", "pades", "resend", "current", "sign"} {
			t.Run(operation+map[bool]string{true: "/failure", false: "/success"}[failure], func(t *testing.T) {
				h, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
					assertNoClientAuth(t, r)
					method, path := http.MethodGet, ""
					switch operation {
					case "theme":
						path = "/sign/theme"
					case "logo":
						path = "/sign/logo"
					case "copy":
						method, path = http.MethodPost, "/sign/certified-copy"
					case "download":
						path = "/signers/downloads/token%2F1"
					case "pades":
						path = "/signers/downloads/token%2F1/pades"
					case "resend":
						method, path = http.MethodPost, "/signers/downloads/token%2F1/resend"
					case "current":
						path = "/signers/s%2F1/document"
					case "sign":
						path = "/sign"
					}
					if r.Method != method || r.URL.EscapedPath() != path {
						t.Errorf("request = %s %s", r.Method, r.URL)
					}
					usesCode := operation != "download" && operation != "pades" && operation != "resend"
					if (r.URL.Query().Get("signer-access-code") == "code") != usesCode {
						t.Error("wrong signer authentication")
					}
					if operation == "copy" {
						checkJSONContract(t, w, r, map[string]string{"document_id": "d2"})
					}
					if operation == "current" || operation == "sign" {
						if r.URL.Query().Get("expand") != "envelope" {
							t.Error("missing envelope expansion")
						}
						if operation == "sign" && (r.URL.Query().Get("document_id") != "d2" || r.URL.Query().Get("has_accepted_terms") != "false") {
							t.Error("missing signing options")
						}
					}
					if failure {
						w.WriteHeader(http.StatusGone)
						writeJSONResponse(w, `{"status":410,"message":"closed"}`)
						return
					}
					switch operation {
					case "theme":
						writeJSONResponse(w, `{"status":200,"data":{"name":"Workspace","primary_color":"112233","secondary_color":"ffffff","logo":null}}`)
					case "logo", "download", "pades":
						_, _ = w.Write([]byte("artifact"))
					case "copy", "resend":
						writeJSONResponse(w, `{"status":200,"data":{"available":true,"notification_method":"Email","resends_left":null,"sent_to":"s***@example.com"}}`)
					default:
						writeJSONResponse(w, `{"status":200,"data":{"id":"d2","is_signer_access_closed":true,"envelope":{"id":"e1","name":"Documents"},"certified_copy":{"available":true,"notification_method":"Email","resends_left":null}}}`)
					}
				})
				var err error
				r := NewSignerDocumentResource(h)
				switch operation {
				case "theme":
					v, e := NewSignerResource(h, "").GetTheme(ctx, "code")
					err = e
					if !failure && e == nil && v.PrimaryColor != "112233" {
						t.Error("theme lost")
					}
				case "logo", "download", "pades":
					var b []byte
					if operation == "logo" {
						b, err = NewSignerResource(h, "").DownloadLogo(ctx, "code")
					} else {
						b, err = r.DownloadByToken(ctx, "token/1", operation == "pades")
					}
					if !failure && string(b) != "artifact" {
						t.Error("artifact lost")
					}
				case "copy", "resend":
					var result *models.CertifiedCopyResult
					if operation == "copy" {
						result, err = r.RequestCertifiedCopy(ctx, "code", &models.CertifiedCopyRequest{DocumentID: "d2"})
					} else {
						result, err = r.ResendCertifiedCopy(ctx, "token/1")
					}
					if !failure && err == nil && (!result.Available || result.SentTo != "s***@example.com" || result.ResendsLeft != nil) {
						t.Error("copy response lost")
					}
				case "current", "sign":
					var result *models.Document
					accepted := false
					params := &models.SigningDocumentParams{Expand: "envelope", DocumentID: "d2", HasAcceptedTerms: &accepted}
					if operation == "current" {
						result, err = r.GetCurrentWithParams(ctx, "s/1", "code", params)
					} else {
						result, err = NewAssignmentResource(h).GetSigningInfoWithParams(ctx, "code", params)
					}
					if !failure && err == nil && ((result.IsSignerAccessClosed == nil || !*result.IsSignerAccessClosed) || result.Envelope.ID != "e1" || !result.CertifiedCopy.Available) {
						t.Error("signing context lost")
					}
				}
				if failure && !sdkerrors.IsStatusCode(err, http.StatusGone) {
					t.Fatalf("error = %v", err)
				}
				if !failure && err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestAssignmentRecoveryWithSpendingCeilingAndEmbeddedSigner(t *testing.T) {
	inFlight := true
	h, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/documents/d/assignments" || r.Header.Get("Idempotency-Key") != "attempt-1" {
			t.Errorf("assignment request = %s %s with key %q", r.Method, r.URL, r.Header.Get("Idempotency-Key"))
		}
		checkJSONContract(t, w, r, map[string]any{"method": "virtual", "require_signature_image": true, "max_total_credits": 0, "signers": []any{map[string]any{"id": "s", "embedded": true}}})
		if inFlight {
			inFlight = false
			w.WriteHeader(http.StatusConflict)
			writeJSONResponse(w, `{"status":409,"code":"IdempotencyKeyInUse"}`)
			return
		}
		writeJSONResponse(w, `{"status":200,"data":{"id":"a","signing_urls":[{"signer_id":"s","url":null,"embedded":true}]}}`)
	})
	zero := 0.0
	assignments := NewAssignmentResource(h)
	req := &models.CreateAssignmentRequest{
		Method: models.MethodVirtual, IdempotencyKey: "attempt-1", RequireSignatureImage: true,
		MaxTotalCredits: &zero, Signers: []models.SignerReference{{ID: "s", Embedded: true}},
	}
	result, err := assignments.Create(t.Context(), "d", req)
	var conflict *sdkerrors.APIError
	if result != nil || !errors.As(err, &conflict) || conflict.StatusCode != http.StatusConflict || conflict.Code != "IdempotencyKeyInUse" {
		t.Fatalf("in-flight assignment = %v, error = %v", result, err)
	}
	result, err = assignments.Create(t.Context(), "d", req)
	if err != nil {
		t.Fatal(err)
	}
	if result.ID != "a" || len(result.SigningURLs) != 1 || result.SigningURLs[0].URL != "" || !result.SigningURLs[0].Embedded {
		t.Fatal("embedded URL response lost")
	}
}

func TestTemplateIdempotencyAndSpendingCeiling(t *testing.T) {
	h, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Idempotency-Key") != "attempt-1" {
			t.Error("idempotency key missing")
		}
		checkJSONContract(t, w, r, map[string]any{"max_total_credits": 0, "require_signature_image": true, "signers": []any{map[string]any{"id": "s", "role_id": "role", "sign_as": "Witness", "embedded": true}}})
		writeJSONResponse(w, `{"status":200,"data":{"id":"d"}}`)
	})
	zero := 0.0
	_, err := NewDocumentResource(h, "account").CreateFromTemplate(context.Background(), "", "template", []models.TemplateSigner{{ID: "s", RoleID: "role", SignAs: models.SignerCapacityWitness, Embedded: true}}, &models.CreateDocumentFromTemplateOptions{IdempotencyKey: "attempt-1", MaxTotalCredits: &zero, RequireSignatureImage: true})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTemplateIdempotencyRecoversAfterTemplateChanges(t *testing.T) {
	changed, reads, creates := false, 0, 0
	h, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			reads++
			fields := `[]`
			if changed {
				fields = `[{"role_id":"role"}]`
			}
			writeJSONResponse(w, `{"status":200,"data":{"roles":[{"id":"role","assignment_type":"Signer"}],"pages":[{"fields":`+fields+`}]}}`)
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/accounts/account/templates/template/documents" || r.Header.Get("Idempotency-Key") != "saved-key" {
			t.Errorf("unexpected template creation: %s %s", r.Method, r.URL)
		}
		creates++
		writeJSONResponse(w, `{"status":200,"data":{"id":"original-document"}}`)
	})
	r := NewDocumentResource(h, "account")
	signers := []models.TemplateSigner{{ID: "signer", RoleID: "role", VerificationMethod: models.VerificationMethodDigitalCertificate}}
	opts := &models.CreateDocumentFromTemplateOptions{IdempotencyKey: "saved-key"}
	for attempt := 0; attempt < 2; attempt++ {
		doc, err := r.CreateFromTemplate(context.Background(), "", "template", signers, opts)
		if err != nil || doc.ID != "original-document" {
			t.Fatalf("attempt %d: document = %v, error = %v", attempt, doc, err)
		}
		changed = true
	}
	if reads != 0 || creates != 2 {
		t.Fatalf("template reads = %d, creation requests = %d; want 0 and 2", reads, creates)
	}
}
