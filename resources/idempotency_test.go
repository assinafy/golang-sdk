package resources

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

func TestIdempotentCreation(t *testing.T) {
	ctx := context.Background()
	for path, create := range map[string]func(*internal.HTTPClient, string) error{
		"/accounts": func(h *internal.HTTPClient, key string) error {
			_, err := NewAccountResource(h, "a").Create(ctx, &models.CreateAccountRequest{Name: "n", IdempotencyKey: key})
			return err
		},
		"/accounts/a/fields": func(h *internal.HTTPClient, key string) error {
			_, err := NewFieldResource(h, "a").Create(ctx, "", &models.CreateFieldDefinitionRequest{Name: "n", IdempotencyKey: key})
			return err
		},
		"/accounts/a/signers": func(h *internal.HTTPClient, key string) error {
			_, err := NewSignerResource(h, "a").Create(ctx, "", &models.CreateSignerRequest{FullName: "n", IdempotencyKey: key})
			return err
		},
		"/accounts/a/tags": func(h *internal.HTTPClient, key string) error {
			_, err := NewTagResource(h, "a").Create(ctx, "", &models.CreateTagRequest{Name: "n", IdempotencyKey: key})
			return err
		},
		"/accounts/a/teams": func(h *internal.HTTPClient, key string) error {
			_, err := NewTeamResource(h, "a").Create(ctx, "", &models.CreateTeamRequest{Name: "n", IdempotencyKey: key})
			return err
		},
		"/accounts/a/documents": func(h *internal.HTTPClient, key string) error {
			_, err := NewDocumentResource(h, "a").UploadWithOptions(ctx, "", []byte("%PDF-1.4"), "n.pdf",
				&models.UploadDocumentOptions{Metadata: map[string]string{"team_id": "team"}, IdempotencyKey: key})
			return err
		},
		"/accounts/a/envelopes": func(h *internal.HTTPClient, key string) error {
			_, err := NewEnvelopeResource(h, "a").Create(ctx, "", &models.CreateEnvelopeRequest{Name: "n", IdempotencyKey: key})
			return err
		},
		"/accounts/a/templates/t/documents": func(h *internal.HTTPClient, key string) error {
			_, err := NewDocumentResource(h, "a").CreateFromTemplate(ctx, "", "t", nil, &models.CreateDocumentFromTemplateOptions{IdempotencyKey: key})
			return err
		},
	} {
		for _, key := range []string{"", "Key-1"} {
			t.Run(path+" "+key, func(t *testing.T) {
				h, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
					body, err := io.ReadAll(r.Body)
					if err != nil {
						t.Error(err)
					}
					_, sent := r.Header["Idempotency-Key"]
					if r.Method != http.MethodPost || r.URL.Path != path || sent != (key != "") || r.Header.Get("Idempotency-Key") != key || strings.Contains(string(body), "Key-1") {
						t.Errorf("request = %s %s, headers %v, body %s", r.Method, r.URL, r.Header, body)
					}
					if path == "/accounts/a/documents" && !strings.Contains(string(body), `name="team_id"`) {
						t.Errorf("upload body = %s", body)
					}
					writeJSONResponse(w, `{"status":200,"data":{"id":"x"}}`)
				})
				if err := create(h, key); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestUploadWithoutOptions(t *testing.T) {
	h, _ := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSONResponse(w, `{"status":200,"data":{"id":"x"}}`)
	})
	if doc, err := NewDocumentResource(h, "a").UploadWithOptions(context.Background(), "", []byte("%PDF-1.4"), "n.pdf", nil); err != nil || doc.ID != "x" {
		t.Fatalf("UploadWithOptions = %+v, %v", doc, err)
	}
}

func TestListQueryOptions(t *testing.T) {
	ctx := context.Background()
	params := &models.ListParams{Search: "s", Sort: "-name", Page: 2, PerPage: 5, Expand: "in_use"}
	page := url.Values{"search": {"s"}, "sort": {"-name"}, "page": {"2"}, "per-page": {"5"}, "expand": {"in_use"}}
	for _, tc := range []struct {
		name, path string
		query      url.Values
		call       func(*internal.HTTPClient) (int, error)
	}{
		{"tags", "/accounts/a/tags", page, func(h *internal.HTTPClient) (int, error) {
			out, err := NewTagResource(h, "a").WithExpand("documents_count").ListWithParams(ctx, "", params)
			if err != nil {
				return 0, err
			}
			return out.Pagination.TotalCount, nil
		}},
		{"tags defaults", "/accounts/a/tags", url.Values{"page": {"1"}, "per-page": {"20"}, "expand": {"documents_count"}}, func(h *internal.HTTPClient) (int, error) {
			out, err := NewTagResource(h, "a").WithExpand("documents_count").ListWithParams(ctx, "", nil)
			if err != nil {
				return 0, err
			}
			return out.Pagination.TotalCount, nil
		}},
		{"templates", "/accounts/a/templates", page, func(h *internal.HTTPClient) (int, error) {
			out, err := NewTemplateResource(h, "a").List(ctx, "", params)
			if err != nil {
				return 0, err
			}
			return out.Pagination.TotalCount, nil
		}},
		{"dispatches", "/accounts/a/webhooks", url.Values{"sort": {"-delivered"}, "page": {"1"}, "per-page": {"20"}}, func(h *internal.HTTPClient) (int, error) {
			out, err := NewWebhookResource(h, "a").ListDispatches(ctx, "", &models.WebhookDispatchListParams{Sort: "-delivered"})
			if err != nil {
				return 0, err
			}
			return out.Pagination.TotalCount, nil
		}},
		{"document tags", "/accounts/a/documents/d/tags", url.Values{"expand": {"in_use"}}, func(h *internal.HTTPClient) (int, error) {
			_, err := NewDocumentResource(h, "a").ListTagsWithExpand(ctx, "", "d", "in_use")
			return 21, err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != tc.path || !reflect.DeepEqual(r.URL.Query(), tc.query) {
					t.Errorf("request = %s %s, want query %v", r.Method, r.URL, tc.query)
				}
				w.Header().Set("X-Pagination-Total-Count", "21")
				writeJSONResponse(w, `{"status":200,"data":[]}`)
			})
			if total, err := tc.call(h); err != nil || total != 21 {
				t.Fatalf("total = %d, %v", total, err)
			}
		})
	}
}

func TestNilOptionalBodiesEncodeAsObjects(t *testing.T) {
	for name, call := range map[string]func(*internal.HTTPClient) error{
		"certified copy": func(h *internal.HTTPClient) error {
			_, err := NewSignerDocumentResource(h).RequestCertifiedCopy(context.Background(), "code", nil)
			return err
		},
		"renew": func(h *internal.HTTPClient) error {
			_, err := NewContractResource(h, "a").Renew(context.Background(), "", "d", nil)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if body, err := io.ReadAll(r.Body); err != nil || string(body) != "{}" {
					t.Errorf("body = %s, %v", body, err)
				}
				writeJSONResponse(w, `{"status":200,"data":{}}`)
			})
			if err := call(h); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestKeyedCreationIsNotReplayed(t *testing.T) {
	ctx := context.Background()
	for name, create := range map[string]func(*internal.HTTPClient) error{
		"json": func(h *internal.HTTPClient) error {
			_, err := NewSignerResource(h, "a").Create(ctx, "", &models.CreateSignerRequest{FullName: "n", IdempotencyKey: "k"})
			return err
		},
		"upload": func(h *internal.HTTPClient) error {
			_, err := NewDocumentResource(h, "a").UploadWithOptions(ctx, "", []byte("%PDF-1.4"), "n.pdf", &models.UploadDocumentOptions{IdempotencyKey: "k"})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			var posts atomic.Int32
			h, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				if r.Method == http.MethodGet {
					writeJSONResponse(w, `{"status":200,"data":[]}`)
					return
				}
				posts.Add(1)
				// Dropping a reused connection lets net/http replay a request with a replayable body.
				conn, _, err := http.NewResponseController(w).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				_ = conn.Close()
			})
			if _, err := NewAccountResource(h, "a").List(ctx); err != nil {
				t.Fatal(err)
			}
			if err := create(h); err == nil || posts.Load() != 1 {
				t.Errorf("err = %v, requests = %d; want a network error after one request", err, posts.Load())
			}
		})
	}
}
