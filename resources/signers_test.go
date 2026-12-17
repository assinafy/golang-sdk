package resources

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	sdkerrors "github.com/assinafy/golang-sdk/v2/errors"
	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

func TestSignerContractMethods(t *testing.T) {
	t.Run("confirm data returns signer", func(t *testing.T) {
		httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPut || r.URL.EscapedPath() != "/documents/d1/signers/confirm-data" {
				t.Errorf("request = %s %s", r.Method, r.URL.EscapedPath())
			}
			assertNoClientAuth(t, r)
			if r.URL.Query().Get("signer-access-code") != "code1" {
				t.Errorf("query = %v", r.URL.Query())
			}
			want := map[string]any{"full_name": "New Name"}
			if got := decodeContractBody(t, r); !reflect.DeepEqual(got, want) {
				t.Errorf("body = %#v, want %#v", got, want)
			}
			writeJSONResponse(w, `{"status":200,"data":{"id":"s1","full_name":"New Name","has_accepted_terms":false}}`)
		})

		name := "New Name"
		signer, err := NewSignerResource(httpClient, "acc1").ConfirmDataAndGet(context.Background(), "d1", "code1", &models.ConfirmSignerDataRequest{FullName: &name})
		if err != nil {
			t.Fatal(err)
		}
		if signer.ID != "s1" || signer.FullName != name {
			t.Fatalf("signer = %+v", signer)
		}
	})

	t.Run("accept terms envelope only", func(t *testing.T) {
		httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPut || r.URL.Path != "/signers/accept-terms" || r.URL.Query().Get("signer-access-code") != "code1" {
				t.Errorf("request = %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
			}
			writeJSONResponse(w, `{"status":200,"message":""}`)
		})

		if err := NewSignerResource(httpClient, "").AcceptTermsOnly(context.Background(), "code1"); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("stop reminders", func(t *testing.T) {
		httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPut || r.URL.Path != "/signers/stop-reminders" || r.URL.Query().Get("signer-access-code") != "code1" {
				t.Errorf("request = %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
			}
			assertNoClientAuth(t, r)
			body, _ := io.ReadAll(r.Body)
			if len(strings.TrimSpace(string(body))) != 0 {
				t.Errorf("expected empty body, got %q", body)
			}
			writeJSONResponse(w, `{"status":200,"data":[]}`)
		})

		if err := NewSignerResource(httpClient, "").StopReminders(context.Background(), "code1"); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("upload png with reuse", func(t *testing.T) {
		image := []byte("\x89PNG\r\n\x1a\n")
		httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.EscapedPath() != "/signature" {
				t.Errorf("request = %s %s", r.Method, r.URL.EscapedPath())
			}
			assertNoClientAuth(t, r)
			if r.Header.Get("Content-Type") != "image/png" {
				t.Errorf("Content-Type = %q", r.Header.Get("Content-Type"))
			}
			if got := r.URL.Query(); !reflect.DeepEqual(got, url.Values{
				"reuse": {"true"}, "signer-access-code": {"code1"}, "type": {"signature"},
			}) {
				t.Errorf("query = %v", got)
			}
			got, _ := io.ReadAll(r.Body)
			if !reflect.DeepEqual(got, image) {
				t.Errorf("body = %v", got)
			}
			writeJSONResponse(w, `{"status":200,"message":""}`)
		})

		if err := NewSignerResource(httpClient, "").UploadSignatureWithReuse(context.Background(), "code1", "signature", true, image); err != nil {
			t.Fatal(err)
		}
	})
}

func TestAcceptTermsSendsAccessCodeAsQuery(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/signers/accept-terms" {
			t.Errorf("method/path = %s %q", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("signer-access-code"); got != "code-1" {
			t.Errorf("signer-access-code = %q", got)
		}
		body, _ := io.ReadAll(r.Body)
		if len(strings.TrimSpace(string(body))) != 0 {
			t.Errorf("expected empty body, got %q", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":200,"data":{"full_name":"Bob","email":null,"has_accepted_terms":true}}`)
	})

	r := NewSignerResource(httpClient, "")
	signer, err := r.AcceptTerms(context.Background(), "code-1")
	if err != nil {
		t.Fatalf("AcceptTerms: %v", err)
	}
	if !signer.HasAcceptedTerms || signer.FullName != "Bob" || signer.Email != nil {
		t.Errorf("signer = %+v", signer)
	}
}

func TestVerifyOTPSendsAccessCodeAsQuery(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/verify" {
			t.Errorf("method/path = %s %q", r.Method, r.URL.Path)
		}
		if got := r.URL.Query().Get("signer-access-code"); got != "code-1" {
			t.Errorf("signer-access-code = %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		if body["verification-code"] != "123456" {
			t.Errorf("verification-code = %v", body["verification-code"])
		}
		if _, ok := body["signer-access-code"]; ok {
			t.Errorf("signer-access-code must not be in body")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":200,"data":[]}`)
	})

	r := NewSignerResource(httpClient, "")
	if err := r.VerifyOTP(context.Background(), "code-1", "123456"); err != nil {
		t.Fatalf("VerifyOTP: %v", err)
	}
}

func TestSignerCreateUsesDefaultAccount(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/accounts/acc1/signers" {
			t.Errorf("path = %q", r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		if body["full_name"] != "Bob" {
			t.Errorf("full_name = %v", body["full_name"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":200,"data":{"id":"s1","full_name":"Bob","has_accepted_terms":false}}`)
	})

	r := NewSignerResource(httpClient, "acc1")
	signer, err := r.Create(context.Background(), "", &models.CreateSignerRequest{FullName: "Bob"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if signer.ID != "s1" {
		t.Errorf("ID = %q", signer.ID)
	}
}

func TestSignatureUploadValidation(t *testing.T) {
	r := NewSignerResource(internal.NewHTTPClient("http://127.0.0.1:1", "key", "", time.Second), "")
	for _, image := range [][]byte{nil, []byte("not a png")} {
		if err := r.UploadSignature(context.Background(), "code", "signature", image); !errors.Is(err, sdkerrors.ErrInvalidInput) {
			t.Fatalf("error = %v", err)
		}
	}
}

func TestCertificateSignatureHandshake(t *testing.T) {
	t.Run("start returns the web pki token", func(t *testing.T) {
		httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/signers/certificate/start" {
				t.Errorf("request = %s %s", r.Method, r.URL.Path)
			}
			assertNoClientAuth(t, r)
			if got := r.URL.Query().Get("signer-access-code"); got != "code1" {
				t.Errorf("signer-access-code = %q", got)
			}
			writeJSONResponse(w, `{"status":200,"data":{"token":"webpki-token"}}`)
		})

		start, err := NewSignerResource(httpClient, "acc1").StartCertificateSignature(context.Background(), "code1")
		if err != nil {
			t.Fatal(err)
		}
		if start.Token != "webpki-token" {
			t.Fatalf("start = %+v", start)
		}
	})

	t.Run("complete returns the certificate holder", func(t *testing.T) {
		httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/signers/certificate/complete" {
				t.Errorf("request = %s %s", r.Method, r.URL.Path)
			}
			assertNoClientAuth(t, r)
			want := map[string]any{"token": "webpki-token", "signature": "MEUCIQ"}
			if got := decodeContractBody(t, r); !reflect.DeepEqual(got, want) {
				t.Errorf("body = %#v, want %#v", got, want)
			}
			writeJSONResponse(w, `{"status":200,"data":{"signerName":"EXAMPLE SIGNER:00000000000"}}`)
		})

		result, err := NewSignerResource(httpClient, "acc1").CompleteCertificateSignature(
			context.Background(), "code1",
			&models.CompleteCertificateSignatureRequest{Token: "webpki-token", Signature: "MEUCIQ"},
		)
		if err != nil {
			t.Fatal(err)
		}
		if result.SignerName != "EXAMPLE SIGNER:00000000000" {
			t.Fatalf("result = %+v", result)
		}
	})

	t.Run("complete carries deployment-specific fields", func(t *testing.T) {
		httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			want := map[string]any{"token": "t", "certificate": "MIIF"}
			if got := decodeContractBody(t, r); !reflect.DeepEqual(got, want) {
				t.Errorf("body = %#v, want %#v", got, want)
			}
			writeJSONResponse(w, `{"status":200,"data":{"signerName":"n"}}`)
		})

		// The route has no published schema, so Extra keeps an unforeseen field
		// reachable without an SDK release.
		if _, err := NewSignerResource(httpClient, "acc1").CompleteCertificateSignature(
			context.Background(), "code1",
			&models.CompleteCertificateSignatureRequest{Token: "t", Extra: map[string]any{"certificate": "MIIF"}},
		); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("errors are returned", func(t *testing.T) {
		httpClient, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			writeJSONResponse(w, `{"status":400,"message":"Dados do signatário devem ser confirmados."}`)
		})

		r := NewSignerResource(httpClient, "acc1")
		if _, err := r.StartCertificateSignature(context.Background(), "code1"); !sdkerrors.IsStatusCode(err, http.StatusBadRequest) {
			t.Errorf("start err = %v", err)
		}
		if _, err := r.CompleteCertificateSignature(context.Background(), "code1", &models.CompleteCertificateSignatureRequest{Token: "t"}); !sdkerrors.IsStatusCode(err, http.StatusBadRequest) {
			t.Errorf("complete err = %v", err)
		}
	})
}

func TestJPEGSignatureUploads(t *testing.T) {
	image := []byte{0xff, 0xd8, 0xff, 0xe0, 0, 0x10, 'J', 'F', 'I', 'F', 0}
	for _, reuse := range []bool{false, true} {
		h, _ := newTestClient(t, func(w http.ResponseWriter, req *http.Request) {
			assertNoClientAuth(t, req)
			if req.Method != http.MethodPost || req.URL.Path != "/signature" || req.Header.Get("Content-Type") != "image/jpeg" || req.URL.Query().Get("signer-access-code") != "code" || req.URL.Query().Get("type") != "signature" {
				t.Errorf("request = %s %s", req.Method, req.URL)
			}
			wantReuse := ""
			if reuse {
				wantReuse = "true"
			}
			if req.URL.Query().Get("reuse") != wantReuse {
				t.Error("incorrect reuse query")
			}
			got, err := io.ReadAll(req.Body)
			if err != nil || !reflect.DeepEqual(got, image) {
				t.Fatalf("image bytes changed: %v", err)
			}
			writeJSONResponse(w, `{"status":200,"message":"Saved"}`)
		})
		r := NewSignerResource(h, "")
		var err error
		if reuse {
			err = r.UploadSignatureWithReuse(context.Background(), "code", "signature", true, image)
		} else {
			err = r.UploadSignature(context.Background(), "code", "signature", image)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestConfirmDataEmptyAndInvalidPayloads(t *testing.T) {
	for _, data := range []string{`[]`, `[ ]`, `null`, `{"id":"signer"}`, `["unexpected"]`, `true`} {
		t.Run(data, func(t *testing.T) {
			h, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				writeJSONResponse(w, `{"status":200,"data":`+data+`}`)
			})
			got, err := NewSignerResource(h, "").ConfirmDataAndGet(context.Background(), "doc", "code", nil)
			if data == `["unexpected"]` || data == `true` {
				if err == nil || got != nil {
					t.Fatalf("invalid payload accepted: %+v, %v", got, err)
				}
				return
			}
			if err != nil || got == nil {
				t.Fatalf("confirmation: %+v, %v", got, err)
			}
			if data == `{"id":"signer"}` && got.ID != "signer" {
				t.Fatal("signer payload lost")
			}
		})
	}
}
