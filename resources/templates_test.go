package resources

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

func TestTemplateTeam(t *testing.T) {
	const path = "/accounts/a%2F1/templates/t%2F1/team"
	runWireCases(t, []wireCase{
		{name: "file", method: http.MethodPut, path: path, authenticated: true,
			jsonBody: map[string]string{"team_id": "team"},
			response: `{"status":200,"data":{"id":"t/1","team_id":"team","status":"Ready"}}`,
			want:     &models.Template{ID: "t/1", TeamID: new("team"), Status: models.TemplateStatusReady},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewTemplateResource(h, "a/1").SetTeam(t.Context(), "", "t/1", new("team"))
			}},
		{name: "unfile", method: http.MethodPut, path: path, authenticated: true,
			jsonBody: map[string]any{"team_id": nil},
			response: `{"status":200,"data":{"id":"t/1","team_id":null,"status":"FutureState"}}`,
			want:     &models.Template{ID: "t/1", Status: "FutureState"},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewTemplateResource(h, "other").SetTeam(t.Context(), "a/1", "t/1", nil)
			}},
	})
}

func TestTemplatesListEncodesTags(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("tags"); got != "t1,t2" {
			t.Errorf("tags = %q, want t1,t2", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":200,"data":[]}`)
	})

	r := NewTemplateResource(httpClient, "acc1")
	if _, err := r.List(context.Background(), "", &models.ListParams{Tags: []string{"t1", "t2"}}); err != nil {
		t.Fatalf("List: %v", err)
	}
}

func TestTemplatesListEncodesStatusFilter(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("status"); got != "ready" {
			t.Errorf("status = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":200,"data":[]}`)
	})

	r := NewTemplateResource(httpClient, "acc1")
	_, err := r.List(context.Background(), "", &models.ListParams{Status: "ready"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
}
