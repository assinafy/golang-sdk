package resources

import (
	"context"
	"net/http"
	"net/url"

	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

// SignerDocumentResource exposes signer-facing document endpoints.
//
// Methods that take a signerAccessCode authenticate with that code alone: the
// client's API key or bearer token is never sent with them, and an empty code
// is rejected with errors.ErrInvalidInput before any request is made. Workspace
// access uses ListAsWorkspace, SearchPageAsWorkspace or SearchAsWorkspace.
type SignerDocumentResource struct {
	http *internal.HTTPClient
}

// NewSignerDocumentResource constructs a SignerDocumentResource.
func NewSignerDocumentResource(httpClient *internal.HTTPClient) *SignerDocumentResource {
	return &SignerDocumentResource{http: httpClient}
}

// GetCurrent authenticates with signerAccessCode and returns the Document the
// signer is currently signing. An invalid or expired code produces an API error.
//
// GET /signers/{signer_id}/document.
func (r *SignerDocumentResource) GetCurrent(ctx context.Context, signerID, signerAccessCode string) (*models.Document, error) {
	return r.GetCurrentWithParams(ctx, signerID, signerAccessCode, nil)
}

// GetCurrentWithParams returns the signer-facing document using only its access
// code. Params.Expand accepts envelope; other params apply only to GET /sign.
// GET /signers/{signer_id}/document.
func (r *SignerDocumentResource) GetCurrentWithParams(ctx context.Context, signerID, signerAccessCode string, params *models.SigningDocumentParams) (*models.Document, error) {
	req := r.http.NewRequest(http.MethodGet, "/signers/"+url.PathEscape(signerID)+"/document").WithSignerAccessCode(signerAccessCode)
	if params != nil {
		req.WithQuery("expand", params.Expand)
	}
	return fetch[models.Document](ctx, req)
}

// List authenticates with signerAccessCode and returns the Documents the signer
// can access, with X-Pagination metadata. Filters include search, status,
// method, envelope and sort. If IsReadable is false, the signer must open that
// document from its own link and complete its verification steps.
//
// GET /signers/{signer_id}/documents.
func (r *SignerDocumentResource) List(ctx context.Context, signerID, signerAccessCode string, params *models.ListParams) (*models.PaginatedResult[models.Document], error) {
	return documentPage(ctx, r.listRequest(signerID).WithSignerAccessCode(signerAccessCode), params, false)
}

// ListAsWorkspace returns the Documents of one of the workspace's signers using
// the client's API key or bearer token, with X-Pagination metadata. It sends
// the same filters as List and accepts Tags to require all listed tag IDs.
//
// GET /signers/{signer_id}/documents.
func (r *SignerDocumentResource) ListAsWorkspace(ctx context.Context, signerID string, params *models.ListParams) (*models.PaginatedResult[models.Document], error) {
	return documentPage(ctx, r.listRequest(signerID), params, true)
}

func (r *SignerDocumentResource) listRequest(signerID string) *internal.Request {
	return r.http.NewRequest(http.MethodGet, "/signers/"+url.PathEscape(signerID)+"/documents")
}

// Search uses the signer code to return one page of compact documents with
// pagination metadata. Filters include search, status, method, envelope and sort.
// GET /signers/{signer_id}/documents/search.
func (r *SignerDocumentResource) Search(ctx context.Context, signerID, signerAccessCode string, params *models.ListParams) (*models.PaginatedResult[models.Document], error) {
	return documentPage(ctx, r.searchRequest(signerID).WithSignerAccessCode(signerAccessCode), params, false)
}

// SearchPageAsWorkspace uses workspace credentials to return one page of compact
// documents with pagination metadata. A document must match every ID in Tags.
// GET /signers/{signer_id}/documents/search.
func (r *SignerDocumentResource) SearchPageAsWorkspace(ctx context.Context, signerID string, params *models.ListParams) (*models.PaginatedResult[models.Document], error) {
	return documentPage(ctx, r.searchRequest(signerID), params, true)
}

// SearchAll authenticates with signerAccessCode and returns every Document the
// signer can access that matches search.
//
// GET /signers/{signer_id}/documents/search?search={search}.
func (r *SignerDocumentResource) SearchAll(ctx context.Context, signerID, signerAccessCode, search string) ([]models.Document, error) {
	return r.SearchAllWithParams(ctx, signerID, signerAccessCode, &models.ListParams{Search: search})
}

// SearchAllWithParams returns matching documents using only signerAccessCode.
// It follows all pages unless Page is positive. PerPage sets the page size.
// Use Search for pagination metadata. Tag filters require workspace credentials.
// GET /signers/{signer_id}/documents/search.
func (r *SignerDocumentResource) SearchAllWithParams(ctx context.Context, signerID, signerAccessCode string, params *models.ListParams) ([]models.Document, error) {
	return searchDocuments(ctx, r.searchRequest(signerID).WithSignerAccessCode(signerAccessCode), params, false)
}

// SearchAsWorkspace returns every Document of one of the workspace's signers
// that matches search, using the client's API key or bearer token.
//
// GET /signers/{signer_id}/documents/search?search={search}.
func (r *SignerDocumentResource) SearchAsWorkspace(ctx context.Context, signerID, search string) ([]models.Document, error) {
	return r.SearchAsWorkspaceWithParams(ctx, signerID, &models.ListParams{Search: search})
}

// SearchAsWorkspaceWithParams uses workspace credentials to return matching
// documents across all pages unless Page is positive. PerPage sets the page size.
// Use SearchPageAsWorkspace for pagination metadata.
// GET /signers/{signer_id}/documents/search.
func (r *SignerDocumentResource) SearchAsWorkspaceWithParams(ctx context.Context, signerID string, params *models.ListParams) ([]models.Document, error) {
	return searchDocuments(ctx, r.searchRequest(signerID), params, true)
}

func (r *SignerDocumentResource) searchRequest(signerID string) *internal.Request {
	return r.http.NewRequest(http.MethodGet, "/signers/"+url.PathEscape(signerID)+"/documents/search")
}

func searchDocuments(ctx context.Context, req *internal.Request, params *models.ListParams, workspace bool) ([]models.Document, error) {
	first, err := documentPage(ctx, req, params, workspace)
	if err != nil {
		return nil, err
	}
	if params != nil && params.Page > 0 {
		return first.Data, nil
	}
	docs := first.Data
	for page := 2; page <= first.Pagination.PageCount; page++ {
		applyPagination(req, page, 0)
		next, err := fetchList[models.Document](ctx, req)
		if err != nil {
			return nil, err
		}
		if len(next) == 0 {
			break
		}
		docs = append(docs, next...)
	}
	return docs, nil
}

// SignMultiple authenticates with signerAccessCode and signs the eligible
// documents as a batch. Request: {"document_ids": [string]}. The response data
// is an empty array, so only an error is returned.
//
// PUT /signers/documents/sign-multiple.
func (r *SignerDocumentResource) SignMultiple(ctx context.Context, signerAccessCode string, documentIDs []string) error {
	return r.SignMultipleWithOptions(ctx, signerAccessCode, documentIDs, models.SignOptions{})
}

// SignMultipleWithOptions signs virtual documents with the signer code and
// discards the empty response array. ScrolledToEnd applies to every document.
// A required signature image must be present or the API returns SignatureMissing.
// PUT /signers/documents/sign-multiple.
func (r *SignerDocumentResource) SignMultipleWithOptions(ctx context.Context, signerAccessCode string, documentIDs []string, opts models.SignOptions) error {
	body := map[string][]string{"document_ids": nonNil(documentIDs)}
	req := signingRequest(r.http, http.MethodPut, "/signers/documents/sign-multiple", signerAccessCode, opts)
	_, err := req.WithBody(body).Execute(ctx, nil)
	return err
}

// DeclineMultiple authenticates with signerAccessCode and declines the eligible
// documents. Request: {"document_ids": [string], "decline_reason": string},
// both required. The response data is an empty array, so only an error is
// returned.
//
// PUT /signers/documents/decline-multiple.
func (r *SignerDocumentResource) DeclineMultiple(ctx context.Context, signerAccessCode string, documentIDs []string, reason string) error {
	body := map[string]any{
		"document_ids":   nonNil(documentIDs),
		"decline_reason": reason,
	}
	_, err := r.http.NewRequest(http.MethodPut, "/signers/documents/decline-multiple").
		WithSignerAccessCode(signerAccessCode).
		WithBody(body).
		Execute(ctx, nil)
	return err
}

// Download returns the original of a document the signer still has to sign,
// sending signerAccessCode and no client credential. Only artifact "original"
// is available (403 otherwise); the certified copy reaches the signer through
// RequestCertifiedCopy. An empty code is rejected before any request.
//
// GET /signers/{signer_id}/documents/{document_id}/download/{artifact}.
func (r *SignerDocumentResource) Download(ctx context.Context, signerID, documentID, artifact, signerAccessCode string) ([]byte, error) {
	return r.http.DownloadAsSigner(ctx, signerArtifactPath(signerID, documentID, artifact), nil, signerAccessCode)
}

// DownloadPublic sends the request without any credential. The API answers it
// with a 302 to the expired-link page, which is returned as an *errors.APIError
// with the Location header removed and is never followed.
//
// GET /signers/{signer_id}/documents/{document_id}/download/{artifact}.
//
// Deprecated: use Download with the signer access code, or RequestCertifiedCopy.
func (r *SignerDocumentResource) DownloadPublic(ctx context.Context, signerID, documentID, artifact string) ([]byte, error) {
	return r.http.DownloadUnauthenticatedNoRedirect(ctx, signerArtifactPath(signerID, documentID, artifact))
}

func signerArtifactPath(signerID, documentID, artifact string) string {
	return "/signers/" + url.PathEscape(signerID) +
		"/documents/" + url.PathEscape(documentID) +
		"/download/" + url.PathEscape(artifact)
}

// RequestCertifiedCopy sends a 30-minute download link to the original signing
// contact using only the signer code, including a closed code. Email allows ten
// resends per day spaced two minutes apart; WhatsApp allows one per request.
// Retention erasure returns 410.
// POST /sign/certified-copy.
func (r *SignerDocumentResource) RequestCertifiedCopy(ctx context.Context, signerAccessCode string, body *models.CertifiedCopyRequest) (*models.CertifiedCopyResult, error) {
	if body == nil {
		body = &models.CertifiedCopyRequest{}
	}
	return fetch[models.CertifiedCopyResult](ctx, r.http.NewRequest(http.MethodPost, "/sign/certified-copy").WithSignerAccessCode(signerAccessCode).WithBody(body))
}

// DownloadByToken fetches the certified PDF using only its download token; pades
// selects the PAdES artifact. Expired links return a 302 APIError without following
// the redirect to the expired-link HTML page. Retention erasure returns 410
// even for expired links. Tokens must not be logged.
// GET /signers/downloads/{token}.
// GET /signers/downloads/{token}/pades.
func (r *SignerDocumentResource) DownloadByToken(ctx context.Context, token string, pades bool) ([]byte, error) {
	path := "/signers/downloads/" + url.PathEscape(token)
	if pades {
		path += "/pades"
	}
	return r.http.DownloadUnauthenticatedNoRedirect(ctx, path)
}

// ResendCertifiedCopy sends a new link using only the original download token,
// even when expired. It shares RequestCertifiedCopy's channel and resend limits.
// Retention erasure returns 410.
// POST /signers/downloads/{token}/resend.
func (r *SignerDocumentResource) ResendCertifiedCopy(ctx context.Context, token string) (*models.CertifiedCopyResult, error) {
	return fetch[models.CertifiedCopyResult](ctx, r.http.NewRequest(http.MethodPost, "/signers/downloads/"+url.PathEscape(token)+"/resend").WithoutAuth())
}
