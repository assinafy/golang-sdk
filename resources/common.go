// Package resources contains the typed clients for each Assinafy API resource.
//
// Unless a method says otherwise, it uses the API key or bearer token configured
// on assinafy.Client. Account-scoped methods accept an account ID and fall back
// to ClientOptions.AccountID when it is empty. Signer-facing methods authenticate
// with their signer access code alone: they never send the client's API key or
// bearer token, and an empty code is rejected with errors.ErrInvalidInput before
// any request. Public methods need no client credential unless their comments
// say otherwise.
//
// The API reports its request quota in X-Rate-Limit-* headers and answers 429
// with Retry-After once it is spent; read them with (*errors.APIError).RateLimit.
//
// JSON methods encode the documented models request and decode the response's
// data envelope into the documented result. Download methods return raw bytes.
// Non-success responses are returned as *errors.APIError; transport failures are
// *errors.NetworkError, while local encoding/decoding errors wrap their cause.
package resources

import (
	"cmp"
	"context"
	"net/http"
	"strconv"

	sdkerrors "github.com/assinafy/golang-sdk/v2/errors"
	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

// resolveAccountID returns id when set, otherwise the configured fallback.
func resolveAccountID(id, fallback string) string {
	return cmp.Or(id, fallback)
}

func nonNil[T any](values []T) []T {
	if values == nil {
		return []T{}
	}
	return values
}

func signingRequest(client *internal.HTTPClient, method, path, code string, opts models.SignOptions) *internal.Request {
	req := client.NewRequest(method, path).WithSignerAccessCode(code)
	if opts.ScrolledToEnd {
		req.WithQuery("scrolled_to_end", "true")
	}
	return req
}

func requireVirtualDigitalCertificate(method models.AssignmentMethod, verificationMethod string) error {
	if verificationMethod == models.VerificationMethodDigitalCertificate && method != "" && method != models.MethodVirtual {
		return sdkerrors.ErrDigitalCertificateRequiresVirtual
	}
	return nil
}

// withIdempotencyKey sends a nonempty key and leaves any retry to the caller,
// because the API ignores the key of an OAuth token without the read scope.
func withIdempotencyKey(req *internal.Request, key string) *internal.Request {
	if key != "" {
		req.WithHeader("Idempotency-Key", key).WithoutReplay()
	}
	return req
}

func applyPagination(req *internal.Request, page, perPage int) {
	if page > 0 {
		req.WithQuery("page", strconv.Itoa(page))
	}
	if perPage > 0 {
		req.WithQuery("per-page", strconv.Itoa(perPage))
	}
}

func applyListParams(req *internal.Request, params *models.ListParams) {
	p := models.ListParams{}
	if params != nil {
		p = *params
	}
	p.SetDefaults()
	applyPagination(req, p.Page, p.PerPage)
	req.WithQuery("search", p.Search)
	req.WithQuery("sort", p.Sort)
}

// applyStatsParams adds the granularity and month queries shared by the account
// and user statistics endpoints. A nil params sends neither.
func applyStatsParams(req *internal.Request, params *models.StatsParams) {
	if params == nil {
		return
	}
	req.WithQuery("granularity", string(params.Granularity)).WithQuery("month", params.Month)
}

func paginated[T any](data []T, resp *internal.Response) *models.PaginatedResult[T] {
	return &models.PaginatedResult[T]{
		Data: data,
		Pagination: models.PaginationMeta{
			CurrentPage: parseHeaderInt(resp.Headers, "X-Pagination-Current-Page"),
			TotalCount:  parseHeaderInt(resp.Headers, "X-Pagination-Total-Count"),
			PageCount:   parseHeaderInt(resp.Headers, "X-Pagination-Page-Count"),
			PerPage:     parseHeaderInt(resp.Headers, "X-Pagination-Per-Page"),
		},
	}
}

func parseHeaderInt(headers http.Header, name string) int {
	n, _ := strconv.Atoi(headers.Get(name))
	return n
}

func fetch[T any](ctx context.Context, req *internal.Request) (*T, error) {
	var out T
	if _, err := req.Execute(ctx, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func fetchList[T any](ctx context.Context, req *internal.Request) ([]T, error) {
	var out []T
	if _, err := req.Execute(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func fetchPage[T any](ctx context.Context, req *internal.Request) (*models.PaginatedResult[T], error) {
	var out []T
	resp, err := req.Execute(ctx, &out)
	if err != nil {
		return nil, err
	}
	return paginated(out, resp), nil
}
