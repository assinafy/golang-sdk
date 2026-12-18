package resources

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	sdkerrors "github.com/assinafy/golang-sdk/v2/errors"
	"github.com/assinafy/golang-sdk/v2/models"
)

func TestSignerDocumentsSearchAllUsesDocumentedQuery(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.EscapedPath() != "/signers/s1/documents/search" {
			t.Errorf("request = %s %s", r.Method, r.URL.EscapedPath())
		}
		assertNoClientAuth(t, r)
		want := url.Values{"search": {"contract"}, "signer-access-code": {"code1"}}
		if got := r.URL.Query(); !reflect.DeepEqual(got, want) {
			t.Errorf("query = %v, want %v", got, want)
		}
		writeJSONResponse(w, `{"status":200,"data":[{"id":"d1","name":"contract.pdf","status":"ready"}]}`)
	})

	docs, err := NewSignerDocumentResource(httpClient).SearchAll(context.Background(), "s1", "code1", "contract")
	if err != nil {
		t.Fatal(err)
	}
	if len(docs) != 1 || docs[0].ID != "d1" {
		t.Fatalf("documents = %+v", docs)
	}
}

func TestSignerDocumentsSearch(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/signers/s1/documents/search" {
			t.Errorf("path = %q", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("signer-access-code") != "code-1" || q.Get("search") != "nda" {
			t.Errorf("query = %v", q)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":200,"data":[]}`)
	})

	r := NewSignerDocumentResource(httpClient)
	if _, err := r.Search(context.Background(), "s1", "code-1", &models.ListParams{Search: "nda"}); err != nil {
		t.Fatalf("Search: %v", err)
	}
}

func TestSignerDocumentsListEncodesDocumentFilters(t *testing.T) {
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("signer-access-code") != "code-1" || q.Get("status") != "pending_signature" || q.Get("method") != "collect" {
			t.Errorf("query = %v", q)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":200,"data":[{"id":"d","is_readable":false},{"id":"e"}]}`)
	})

	r := NewSignerDocumentResource(httpClient)
	page, err := r.List(context.Background(), "signer1", "code-1", &models.ListParams{Status: "pending_signature", Method: "collect"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(page.Data) != 2 || page.Data[0].IsReadable == nil || *page.Data[0].IsReadable || page.Data[1].IsReadable != nil {
		t.Fatalf("readability = %+v", page.Data)
	}
}

func TestSignerDocumentsDownloadPublicReturnsTheRedirect(t *testing.T) {
	followed := false
	httpClient, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/expired" {
			followed = true
			return
		}
		assertNoClientAuth(t, r)
		w.Header().Set("Location", "/expired?token=secret-link")
		w.WriteHeader(http.StatusFound)
	})
	_, err := NewSignerDocumentResource(httpClient).DownloadPublic(context.Background(), "s1", "d1", "original")
	var apiErr *sdkerrors.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusFound || apiErr.Headers.Get("Location") != "" {
		t.Fatalf("DownloadPublic error = %v, want a 302 APIError without Location", err)
	}
	if followed {
		t.Error("DownloadPublic followed the expired-link redirect")
	}
}
