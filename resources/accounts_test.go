package resources

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

func TestAccountCreate(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/accounts" {
			t.Errorf("method/path = %s %q", r.Method, r.URL.Path)
		}
		var body models.CreateAccountRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		if body.Name != "Acme" || body.NotificationSenderType == nil || *body.NotificationSenderType != models.NotificationSenderAccount {
			t.Errorf("body = %+v", body)
		}
		writeJSONResponse(w, `{"status":200,"data":{"id":"a1","name":"Acme","notification_sender_type":"Account"}}`)
	})

	sender := models.NotificationSenderAccount
	account, err := NewAccountResource(httpClient, "").Create(context.Background(), &models.CreateAccountRequest{
		Name: "Acme", NotificationSenderType: &sender,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if account.ID != "a1" || account.NotificationSenderType != sender {
		t.Errorf("account = %+v", account)
	}
}

func TestAccountDeleteSendsForceBody(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/accounts/a1" {
			t.Errorf("method/path = %s %q", r.Method, r.URL.Path)
		}
		var body map[string]bool
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		if len(body) != 1 || !body["force"] {
			t.Errorf("body = %v", body)
		}
		writeJSONResponse(w, `{"status":200,"data":[]}`)
	})

	if err := NewAccountResource(httpClient, "a1").Delete(context.Background(), "", true); err != nil {
		t.Fatalf("Delete: %v", err)
	}
}

func TestAccountUploadLogo(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/accounts/a1/logo" {
			t.Errorf("method/path = %s %q", r.Method, r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("ParseMultipartForm: %v", err)
			http.Error(w, "invalid multipart form", http.StatusBadRequest)
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("FormFile: %v", err)
			http.Error(w, "missing file", http.StatusBadRequest)
			return
		}
		defer func() { _ = file.Close() }()
		content, err := io.ReadAll(file)
		if err != nil {
			t.Errorf("read file: %v", err)
			http.Error(w, "failed to read file", http.StatusBadRequest)
			return
		}
		if header.Filename != "logo.png" || string(content) != "png" || len(r.MultipartForm.Value) != 0 {
			t.Errorf("filename/content/fields = %q %q %v", header.Filename, content, r.MultipartForm.Value)
		}
		writeJSONResponse(w, `{"status":200,"message":"Logo updated"}`)
	})

	if err := NewAccountResource(httpClient, "a1").UploadLogo(context.Background(), "", []byte("png"), "logo.png"); err != nil {
		t.Fatalf("UploadLogo: %v", err)
	}
}

func TestAccountChanges(t *testing.T) {
	runWireCases(t, []wireCase{
		{name: "disable MFA", method: http.MethodPut, path: "/accounts/a", authenticated: true,
			jsonBody: map[string]bool{"require_mfa": false},
			response: `{"status":200,"data":{"id":"a","require_mfa":false}}`, want: &models.Account{ID: "a"},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewAccountResource(h, "a").Update(t.Context(), "", &models.UpdateAccountRequest{RequireMFA: new(false)})
			}},
		{name: "logo metadata", method: http.MethodPost, path: "/accounts/a/logo", authenticated: true,
			multipart: &multipartContract{field: "file", filename: "logo.png", content: []byte("png"), values: map[string][]string{}},
			response:  `{"status":200,"data":{"mime_type":"image/png","version":1797361154,"updated_at":"2026-12-15T18:59:14Z"}}`,
			want:      &models.AccountLogo{MIMEType: new("image/png"), Version: 1797361154, UpdatedAt: new(models.Timestamp("2026-12-15T18:59:14Z"))},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewAccountResource(h, "a").UploadLogoAndGet(t.Context(), "", []byte("png"), "logo.png")
			}},
	})
}

func TestAccountDeleteLogo(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/accounts/a1/logo" {
			t.Errorf("method/path = %s %q", r.Method, r.URL.Path)
		}
		writeJSONResponse(w, `{"status":200,"message":"Logo deleted"}`)
	})

	if err := NewAccountResource(httpClient, "a1").DeleteLogo(context.Background(), ""); err != nil {
		t.Fatalf("DeleteLogo: %v", err)
	}
}

func TestAccountStatsEncodesParamsWithoutMutation(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/accounts/a1/stats" {
			t.Errorf("method/path = %s %q", r.Method, r.URL.Path)
		}
		if got := r.URL.Query(); got.Get("granularity") != "daily" || got.Get("month") != "2026-06" || len(got) != 2 {
			t.Errorf("query = %v", got)
		}
		writeJSONResponse(w, `{"status":200,"data":[{"period":"2026-06-01","documents_uploaded":2,"documents_certified":1}]}`)
	})

	params := models.StatsParams{Granularity: models.StatsGranularityDaily, Month: "2026-06"}
	wantParams := params
	rows, err := NewAccountResource(httpClient, "a1").Stats(context.Background(), "", &params)
	if err != nil {
		t.Fatalf("Stats: %v", err)
	}
	if !reflect.DeepEqual(params, wantParams) {
		t.Errorf("params mutated: got %+v want %+v", params, wantParams)
	}
	if len(rows) != 1 || rows[0].DocumentsUploaded != 2 || rows[0].DocumentsCertified != 1 {
		t.Errorf("rows = %+v", rows)
	}
}

func TestAccountsList(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/accounts" {
			t.Errorf("method/path = %s %q", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":200,"data":[{"id":"a1","name":"MT","roles":["owner"],"is_delete_allowed":true,"created_at":"2026-05-12T18:05:11Z"}]}`)
	})

	r := NewAccountResource(httpClient, "a1")
	accts, err := r.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(accts) != 1 || accts[0].ID != "a1" || len(accts[0].Roles) != 1 || !accts[0].IsDeleteAllowed {
		t.Errorf("accounts = %+v", accts)
	}
}

func TestAccountsGetDecodesColors(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/accounts/a1" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":200,"data":{"id":"a1","name":"MT","primary_color":null,"secondary_color":"112233","created_at":"2026-05-12T18:05:11Z"}}`)
	})

	r := NewAccountResource(httpClient, "")
	acct, err := r.Get(context.Background(), "a1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if acct.PrimaryColor != nil {
		t.Errorf("primary_color = %v, want nil", acct.PrimaryColor)
	}
	if acct.SecondaryColor == nil || *acct.SecondaryColor != "112233" {
		t.Errorf("secondary_color = %v", acct.SecondaryColor)
	}
}

func TestAccountsUpdateOmitsNilFields(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/accounts/a1" {
			t.Errorf("method/path = %s %q", r.Method, r.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode: %v", err)
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		if body["name"] != "Acme" {
			t.Errorf("name = %v", body["name"])
		}
		if color, ok := body["secondary_color"]; !ok || color != nil || body["primary_color"] != "0055ff" {
			t.Errorf("colors = %v", body)
		}
		if len(body) != 3 {
			t.Errorf("nil fields should be omitted, got %v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":200,"data":{"id":"a1","name":"Acme"}}`)
	})

	name := "Acme"
	r := NewAccountResource(httpClient, "")
	acct, err := r.Update(context.Background(), "a1", &models.UpdateAccountRequest{
		Name: &name, PrimaryColor: models.NullableValue("0055ff"), SecondaryColor: &models.Nullable[string]{},
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if acct.Name != "Acme" {
		t.Errorf("name = %q", acct.Name)
	}
}

func TestAccountsGetTheme(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/accounts/a1/theme" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":200,"data":{"account_name":"MT","primary_color":"2072b9","secondary_color":"ffffff","logo":null}}`)
	})

	r := NewAccountResource(httpClient, "")
	theme, err := r.GetTheme(context.Background(), "a1")
	if err != nil {
		t.Fatalf("GetTheme: %v", err)
	}
	if theme.AccountName != "MT" || theme.PrimaryColor != "2072b9" || theme.Logo != nil {
		t.Errorf("theme = %+v", theme)
	}
}

func TestAccountsDownloadLogo(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/accounts/a1/logo" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("\x89PNG\r\n"))
	})

	r := NewAccountResource(httpClient, "")
	img, err := r.DownloadLogo(context.Background(), "a1")
	if err != nil {
		t.Fatalf("DownloadLogo: %v", err)
	}
	if !strings.HasPrefix(string(img), "\x89PNG") {
		t.Errorf("logo bytes = %q", img)
	}
}

func TestAccountDocumentRetention(t *testing.T) {
	ctx := t.Context()
	const path = "/accounts/a%2F1/document-retention"
	runWireCases(t, []wireCase{
		{name: "read", method: http.MethodGet, path: path, authenticated: true,
			response: `{"status":200,"data":{"period":"P12M"}}`, want: &models.DocumentRetentionSetting{Period: new("P12M")},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewAccountResource(h, "a/1").GetDocumentRetention(ctx, "")
			}},
		{name: "set", method: http.MethodPut, path: path, authenticated: true,
			jsonBody: map[string]string{"period": "P6M"}, response: `{"status":200,"data":{"period":"P6M"}}`, want: &models.DocumentRetentionSetting{Period: new("P6M")},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewAccountResource(h, "other").SetDocumentRetention(ctx, "a/1", &models.DocumentRetentionSetting{Period: new("P6M")})
			}},
		{name: "disable", method: http.MethodPut, path: path, authenticated: true,
			jsonBody: map[string]any{"period": nil}, response: `{"status":200,"data":{"period":null}}`, want: &models.DocumentRetentionSetting{},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewAccountResource(h, "a/1").SetDocumentRetention(ctx, "", &models.DocumentRetentionSetting{})
			}},
		{name: "restore", method: http.MethodPut, path: path + "/hidden/d%2F1/restore", authenticated: true,
			response: `{"status":200,"data":{"deletes_on":null,"kept":true}}`, want: &models.DocumentRetention{Kept: true},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewAccountResource(h, "a/1").RestoreHiddenDocument(ctx, "", "d/1")
			}},
	})
}

func TestAccountHiddenDocuments(t *testing.T) {
	h, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RequestURI() != "/accounts/a/document-retention/hidden?page=2&per-page=100" || r.Header.Get("X-Api-Key") != "key" {
			t.Errorf("request = %s %s", r.Method, r.URL)
		}
		w.Header().Set("X-Pagination-Per-Page", "100")
		writeJSONResponse(w, `{"status":200,"data":[{"id":"d","name":null,"hidden_on":"2026-12-01","erases_on":"2026-12-31"}]}`)
	})
	page, err := NewAccountResource(h, "a").ListHiddenDocuments(t.Context(), "", &models.ListParams{Page: 2, PerPage: 100, Search: "ignored"})
	want := models.HiddenDocument{ID: "d", HiddenOn: "2026-12-01", ErasesOn: "2026-12-31"}
	if err != nil || page.Pagination.PerPage != 100 || len(page.Data) != 1 || page.Data[0] != want {
		t.Fatalf("hidden documents = %+v, %v", page, err)
	}
}
