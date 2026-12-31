package resources

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strings"

	sdkerrors "github.com/assinafy/golang-sdk/v2/errors"
	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

const maxDocumentSize = 25 * 1024 * 1024

// DocumentResource exposes authenticated document lifecycle, artifact, and tag
// endpoints. Its methods follow the package-level account and error contract;
// Verify is the unauthenticated exception.
type DocumentResource struct {
	http      *internal.HTTPClient
	accountID string
}

// NewDocumentResource constructs a DocumentResource bound to the given
// HTTPClient and default account ID.
func NewDocumentResource(httpClient *internal.HTTPClient, accountID string) *DocumentResource {
	return &DocumentResource{http: httpClient, accountID: accountID}
}

// Upload sends fileContent as the required multipart "file" part and returns the
// created Document. The file is a PDF, or a DOC, DOCX or ODT text document that
// the API converts to PDF; at most 25 MB and 2,000 pages. The SDK checks the
// name and size locally and the API validates the format. The SDK also sends
// fileName as a compatibility "name" part plus optional metadata fields.
// Set metadata["team_id"] to file the document under a team. Upload
// requires client authentication; an empty accountID uses the default.
// Processing continues asynchronously after the response.
// POST /accounts/{account_id}/documents.
func (r *DocumentResource) Upload(ctx context.Context, accountID string, fileContent []byte, fileName string, metadata map[string]string) (*models.Document, error) {
	return r.UploadWithOptions(ctx, accountID, fileContent, fileName, &models.UploadDocumentOptions{Metadata: metadata})
}

// UploadWithOptions uploads like Upload and accepts an IdempotencyKey. Reuse the
// key after a lost response to get the document the first request created. 404
// means that document was deleted; 409 IdempotencyKeyInUse means the first
// request is still running.
// POST /accounts/{account_id}/documents.
func (r *DocumentResource) UploadWithOptions(ctx context.Context, accountID string, fileContent []byte, fileName string, opts *models.UploadDocumentOptions) (*models.Document, error) {
	if opts == nil {
		opts = &models.UploadDocumentOptions{}
	}
	if err := validateDocumentUpload(fileContent, fileName); err != nil {
		return nil, err
	}
	accountID = resolveAccountID(accountID, r.accountID)

	form := map[string]string{"name": fileName}
	maps.Copy(form, opts.Metadata)

	var doc models.Document
	path := "/accounts/" + url.PathEscape(accountID) + "/documents"
	if _, err := r.http.UploadMultipart(ctx, path, fileName, fileContent, form, opts.IdempotencyKey, &doc); err != nil {
		return nil, err
	}
	return &doc, nil
}

func validateDocumentUpload(fileContent []byte, fileName string) error {
	if strings.TrimSpace(fileName) == "" {
		return fmt.Errorf("%w: document file name is empty", sdkerrors.ErrInvalidInput)
	}
	if len(fileContent) == 0 {
		return fmt.Errorf("%w: document file is empty", sdkerrors.ErrInvalidInput)
	}
	if len(fileContent) > maxDocumentSize {
		return fmt.Errorf("%w: document exceeds the 25 MB API limit", sdkerrors.ErrInvalidInput)
	}
	return nil
}

// List returns a page of Document payloads and X-Pagination metadata using the
// applicable ListParams filters. It requires client authentication; an empty
// accountID uses the configured default.
// GET /accounts/{account_id}/documents.
func (r *DocumentResource) List(ctx context.Context, accountID string, params *models.ListParams) (*models.PaginatedResult[models.Document], error) {
	return r.listDocuments(ctx, accountID, "/documents", params)
}

// Search returns compact Document payloads ordered by name or updated_at with
// X-Pagination metadata. Set Expand to awaiting_certification to identify
// fully signed documents waiting for certification. Search requires
// client authentication and uses the default for an empty accountID.
// GET /accounts/{account_id}/documents/search.
func (r *DocumentResource) Search(ctx context.Context, accountID string, params *models.ListParams) (*models.PaginatedResult[models.Document], error) {
	return r.listDocuments(ctx, accountID, "/documents/search", params)
}

// listDocuments issues an account-scoped document listing at suffix, applying the
// shared pagination parameters plus status, method, envelope, and tag filters.
func (r *DocumentResource) listDocuments(ctx context.Context, accountID, suffix string, params *models.ListParams) (*models.PaginatedResult[models.Document], error) {
	accountID = resolveAccountID(accountID, r.accountID)

	req := r.http.NewRequest(http.MethodGet, "/accounts/"+url.PathEscape(accountID)+suffix)
	if suffix == "/documents/search" && params != nil {
		req.WithQuery("expand", params.Expand)
	}
	return documentPage(ctx, req, params, true)
}

func documentPage(ctx context.Context, req *internal.Request, params *models.ListParams, workspace bool) (*models.PaginatedResult[models.Document], error) {
	applyListParams(req, params)
	if params != nil {
		req.WithQuery("status", params.Status)
		req.WithQuery("method", params.Method)
		req.WithQuery("envelope_id", params.EnvelopeID)
		if workspace {
			req.WithQuery("tags", strings.Join(params.Tags, ","))
		}
	}
	return fetchPage[models.Document](ctx, req)
}

// Get returns the authenticated Document payload for documentID.
// GET /documents/{document_id}.
func (r *DocumentResource) Get(ctx context.Context, documentID string) (*models.Document, error) {
	return r.GetWithParams(ctx, documentID, nil)
}

// GetWithParams returns the authenticated document with optional envelope details.
// GET /documents/{document_id}.
func (r *DocumentResource) GetWithParams(ctx context.Context, documentID string, params *models.DocumentGetParams) (*models.Document, error) {
	req := r.http.NewRequest(http.MethodGet, "/documents/"+url.PathEscape(documentID))
	if params != nil {
		req.WithQuery("expand", params.Expand)
	}
	return fetch[models.Document](ctx, req)
}

// GetAsSigner returns a signer-facing document using only signerAccessCode,
// with optional envelope expansions. It never sends workspace credentials.
// GET /documents/{document_id}.
func (r *DocumentResource) GetAsSigner(ctx context.Context, documentID, signerAccessCode string, params *models.DocumentGetParams) (*models.Document, error) {
	req := r.http.NewRequest(http.MethodGet, "/documents/"+url.PathEscape(documentID)).WithSignerAccessCode(signerAccessCode)
	if params != nil {
		req.WithQuery("expand", params.Expand)
	}
	return fetch[models.Document](ctx, req)
}

// Cancel uses client authentication to cancel a pending_signature or
// pending_identity_review document and returns it as rejected_by_user. Signers
// and owner are notified; the document, files and history are kept. Another
// status answers 400. A document every signer has signed answers 409
// DocumentClosed, and one in an open envelope answers 409 EnvelopeOpen: cancel
// the envelope or take the document out of it instead.
// PUT /documents/{document_id}/cancel.
func (r *DocumentResource) Cancel(ctx context.Context, documentID string) (*models.Document, error) {
	return fetch[models.Document](ctx, r.http.NewRequest(http.MethodPut, "/documents/"+url.PathEscape(documentID)+"/cancel"))
}

// Delete permanently removes an authenticated, deletable document and returns
// only error, discarding the documented empty data array. A document out for
// signature is cancelled first, as Cancel does. A non-deletable lifecycle state
// produces an API error.
// DELETE /documents/{document_id}.
func (r *DocumentResource) Delete(ctx context.Context, documentID string) error {
	_, err := r.http.NewRequest(http.MethodDelete, "/documents/"+url.PathEscape(documentID)).Execute(ctx, nil)
	return err
}

// Rename sends RenameDocumentRequest with name and returns the authenticated,
// updated Document. Renaming is only allowed before the signature process starts
// (while the document is in
// uploaded or metadata_ready status with no signers); once signing has begun or
// the document is certificated the API rejects the change with a 400. The name
// is normalized server-side (diacritics removed, unsupported characters replaced
// with dashes).
// PATCH /documents/{document_id}.
func (r *DocumentResource) Rename(ctx context.Context, documentID, name string) (*models.Document, error) {
	path := "/documents/" + url.PathEscape(documentID)
	return fetch[models.Document](ctx, r.http.NewRequest(http.MethodPatch, path).
		WithBody(models.RenameDocumentRequest{Name: name}))
}

// Activities returns the authenticated document's first page of activities,
// newest first (20 by default). Use ActivitiesWithParams to read further pages.
// GET /documents/{document_id}/activities.
func (r *DocumentResource) Activities(ctx context.Context, documentID string) ([]models.DocumentActivity, error) {
	page, err := r.ActivitiesWithParams(ctx, documentID, nil)
	if err != nil {
		return nil, err
	}
	return page.Data, nil
}

// ActivitiesWithParams returns the authenticated document's activities and
// X-Pagination metadata. Nil params uses the API's default of 20, newest first;
// otherwise Page and PerPage follow ListParams defaults. Sort accepts id (oldest
// first) or -id (newest first). Other ListParams filters do not apply.
// GET /documents/{document_id}/activities.
func (r *DocumentResource) ActivitiesWithParams(ctx context.Context, documentID string, params *models.ListParams) (*models.PaginatedResult[models.DocumentActivity], error) {
	req := r.http.NewRequest(http.MethodGet, "/documents/"+url.PathEscape(documentID)+"/activities")
	if params != nil {
		p := *params
		p.Search = ""
		applyListParams(req, &p)
	}
	return fetchPage[models.DocumentActivity](ctx, req)
}

// Download returns raw bytes for the authenticated document artifact named by
// artifact. An unavailable artifact or invalid artifact code produces an API error.
// GET /documents/{document_id}/download/{artifact}.
func (r *DocumentResource) Download(ctx context.Context, documentID, artifact string) ([]byte, error) {
	return r.http.Download(ctx, "/documents/"+url.PathEscape(documentID)+"/download/"+url.PathEscape(artifact), nil)
}

// DownloadAsSigner returns a document artifact using only signerAccessCode. It
// never sends workspace credentials.
// GET /documents/{document_id}/download/{artifact}.
func (r *DocumentResource) DownloadAsSigner(ctx context.Context, documentID, artifact, signerAccessCode string) ([]byte, error) {
	return r.http.DownloadAsSigner(ctx, "/documents/"+url.PathEscape(documentID)+"/download/"+url.PathEscape(artifact), nil, signerAccessCode)
}

// Thumbnail returns the authenticated document thumbnail as raw image bytes. A
// thumbnail that is not yet available produces an API error.
// GET /documents/{document_id}/thumbnail.
func (r *DocumentResource) Thumbnail(ctx context.Context, documentID string) ([]byte, error) {
	return r.ThumbnailWithArtifact(ctx, documentID, "")
}

// ThumbnailWithArtifact returns the authenticated first-page thumbnail. Set
// artifact to certificated for the signed document; other values use the original.
// Signed renders require a certificated document and workspace authentication.
// A render still pending after thirty seconds returns 503 with Retry-After.
// GET /documents/{document_id}/thumbnail.
func (r *DocumentResource) ThumbnailWithArtifact(ctx context.Context, documentID, artifact string) ([]byte, error) {
	return r.http.Download(ctx, "/documents/"+url.PathEscape(documentID)+"/thumbnail", map[string]string{"artifact": artifact})
}

// ThumbnailAsSigner returns a first-page thumbnail using only signerAccessCode.
// Leave artifact empty: certificated renders require workspace authentication and
// answer 404 here. It never sends workspace credentials.
// GET /documents/{document_id}/thumbnail.
func (r *DocumentResource) ThumbnailAsSigner(ctx context.Context, documentID, artifact, signerAccessCode string) ([]byte, error) {
	return r.http.DownloadAsSigner(ctx, "/documents/"+url.PathEscape(documentID)+"/thumbnail", map[string]string{"artifact": artifact}, signerAccessCode)
}

// DownloadPage returns one authenticated rendered page as raw bytes. An unknown
// document or page produces an API error.
// GET /documents/{document_id}/pages/{page_id}/download.
func (r *DocumentResource) DownloadPage(ctx context.Context, documentID, pageID string) ([]byte, error) {
	return r.DownloadPageWithArtifact(ctx, documentID, pageID, "")
}

// DownloadPageWithArtifact returns an authenticated rendered page. Set artifact
// to certificated for its signatures and stamps, or leave it empty for the original.
// Signed renders require a certificated document and workspace authentication;
// certificate appendices have no page ID and the certificate seal is only in PAdES.
// Rendering capacity or a render still pending after thirty seconds returns 503
// with Retry-After. Other artifact values are ignored by the API.
// GET /documents/{document_id}/pages/{page_id}/download.
func (r *DocumentResource) DownloadPageWithArtifact(ctx context.Context, documentID, pageID, artifact string) ([]byte, error) {
	return r.http.Download(ctx, "/documents/"+url.PathEscape(documentID)+"/pages/"+url.PathEscape(pageID)+"/download", map[string]string{"artifact": artifact})
}

// DownloadPageAsSigner returns a rendered page using only signerAccessCode.
// Leave artifact empty: certificated renders require workspace authentication and
// answer 404 here. It never sends workspace credentials.
// GET /documents/{document_id}/pages/{page_id}/download.
func (r *DocumentResource) DownloadPageAsSigner(ctx context.Context, documentID, pageID, artifact, signerAccessCode string) ([]byte, error) {
	return r.http.DownloadAsSigner(ctx, "/documents/"+url.PathEscape(documentID)+"/pages/"+url.PathEscape(pageID)+"/download", map[string]string{"artifact": artifact}, signerAccessCode)
}

// Verify validates signatureHash without requiring a client credential and
// returns VerifyDocumentResult; an unknown or malformed hash is represented by
// the API's verification payload or error response.
// GET /documents/{signature_hash}/verify.
func (r *DocumentResource) Verify(ctx context.Context, signatureHash string) (*models.VerifyDocumentResult, error) {
	return fetch[models.VerifyDocumentResult](ctx, r.http.NewRequest(http.MethodGet, "/documents/"+url.PathEscape(signatureHash)+"/verify").WithoutAuth())
}

// CreateFromTemplate sends CreateDocumentFromTemplateOptions with the required
// signer-role mappings and returns the created Document. It requires client
// authentication; an empty accountID uses the configured default. Generation
// continues asynchronously after the response. Without an idempotency key,
// DigitalCertificate signers trigger a template read that returns
// errors.ErrDigitalCertificateRequiresVirtual when placed signer fields make the
// assignment collect. Keyed requests, and those whose template cannot be read,
// leave that validation to the API.
// POST /accounts/{account_id}/templates/{template_id}/documents.
func (r *DocumentResource) CreateFromTemplate(ctx context.Context, accountID, templateID string, signers []models.TemplateSigner, opts *models.CreateDocumentFromTemplateOptions) (*models.Document, error) {
	accountID = resolveAccountID(accountID, r.accountID)
	if opts == nil || opts.IdempotencyKey == "" {
		if err := r.requireVirtualTemplateCertificate(ctx, accountID, templateID, signers); err != nil {
			return nil, err
		}
	}

	body := models.CreateDocumentFromTemplateOptions{Signers: nonNil(signers)}
	if opts != nil {
		body = *opts
		body.Signers = nonNil(signers)
	}

	path := templatePath(accountID, templateID) + "/documents"
	req := withIdempotencyKey(r.http.NewRequest(http.MethodPost, path).WithBody(body), body.IdempotencyKey)
	return fetch[models.Document](ctx, req)
}

// EstimateCostFromTemplate sends the required TemplateSigner list and returns a
// CostEstimate without creating a document. It requires client authentication;
// an empty accountID uses the configured default. For DigitalCertificate
// signers, it reads the template detail and returns
// errors.ErrDigitalCertificateRequiresVirtual when placed signer fields make the
// assignment collect. When the template cannot be read, the API validates it.
// POST /accounts/{account_id}/templates/{template_id}/documents/estimate-cost.
func (r *DocumentResource) EstimateCostFromTemplate(ctx context.Context, accountID, templateID string, signers []models.TemplateSigner) (*models.CostEstimate, error) {
	return r.EstimateCostFromTemplateWithOptions(ctx, accountID, templateID, signers, nil)
}

// EstimateCostFromTemplateWithOptions uses workspace credentials to estimate
// the signer roles, channels, steps and embedding; contact details are not sent.
// Of opts, only RequireSignatureImage, HideSigners and HideSignerCount are sent.
// They do not affect the price, but the API refuses combinations that creation
// would refuse.
// POST /accounts/{account_id}/templates/{template_id}/documents/estimate-cost.
func (r *DocumentResource) EstimateCostFromTemplateWithOptions(ctx context.Context, accountID, templateID string, signers []models.TemplateSigner, opts *models.CreateDocumentFromTemplateOptions) (*models.CostEstimate, error) {
	accountID = resolveAccountID(accountID, r.accountID)
	if err := r.requireVirtualTemplateCertificate(ctx, accountID, templateID, signers); err != nil {
		return nil, err
	}

	body := models.CreateDocumentFromTemplateOptions{Signers: make([]models.TemplateSigner, len(signers))}
	for i, signer := range signers {
		body.Signers[i] = models.TemplateSigner{
			SignAs:              signer.SignAs,
			Embedded:            signer.Embedded,
			RoleID:              signer.RoleID,
			VerificationMethod:  signer.VerificationMethod,
			NotificationMethods: signer.NotificationMethods,
			Step:                signer.Step,
		}
	}
	if opts != nil {
		body.RequireSignatureImage = opts.RequireSignatureImage
		body.HideSigners = opts.HideSigners
		body.HideSignerCount = opts.HideSignerCount
	}
	path := templatePath(accountID, templateID) + "/documents/estimate-cost"
	return fetch[models.CostEstimate](ctx, r.http.NewRequest(http.MethodPost, path).WithBody(body))
}

func (r *DocumentResource) requireVirtualTemplateCertificate(ctx context.Context, accountID, templateID string, signers []models.TemplateSigner) error {
	hasCertificateSigner := false
	for _, signer := range signers {
		if signer.VerificationMethod == models.VerificationMethodDigitalCertificate {
			hasCertificateSigner = true
			break
		}
	}
	if !hasCertificateSigner {
		return nil
	}

	template, err := NewTemplateResource(r.http, accountID).Get(ctx, accountID, templateID)
	if err != nil {
		return nil //nolint:nilerr // The API validates the request; sending may be allowed when reading is not.
	}
	roles := make(map[string]string, len(template.Roles))
	for _, role := range template.Roles {
		roles[role.ID] = role.AssignmentType
	}
	hasCertificateSigner = false
	for _, signer := range signers {
		if roles[signer.RoleID] == "Signer" && signer.VerificationMethod == models.VerificationMethodDigitalCertificate {
			hasCertificateSigner = true
			break
		}
	}
	if !hasCertificateSigner {
		return nil
	}
	for _, page := range template.Pages {
		for _, field := range page.Fields {
			if roles[field.RoleID] == "Signer" {
				return sdkerrors.ErrDigitalCertificateRequiresVirtual
			}
		}
	}
	return nil
}

// ListTags returns Tag payloads currently attached to the authenticated
// document. An empty accountID uses the configured default.
// GET /accounts/{account_id}/documents/{document_id}/tags.
func (r *DocumentResource) ListTags(ctx context.Context, accountID, documentID string) ([]models.Tag, error) {
	return r.ListTagsWithExpand(ctx, accountID, documentID, "")
}

// ListTagsWithExpand returns a document's tags with the comma-separated usage
// fields in_use, documents_count, templates_count and default_for_templates_count.
// The first two require visibility across every team. It requires client
// authentication; an empty accountID uses the configured default.
// GET /accounts/{account_id}/documents/{document_id}/tags.
func (r *DocumentResource) ListTagsWithExpand(ctx context.Context, accountID, documentID, expand string) ([]models.Tag, error) {
	accountID = resolveAccountID(accountID, r.accountID)

	path := "/accounts/" + url.PathEscape(accountID) + "/documents/" + url.PathEscape(documentID) + "/tags"
	return fetchList[models.Tag](ctx, r.http.NewRequest(http.MethodGet, path).WithQuery("expand", expand))
}

// ReplaceTags replaces a document's tag set with the provided tag IDs and
// returns the resulting tags. An empty slice detaches all tags. The live API
// also accepts names and creates unknown names as a compatibility extension. It
// requires client authentication and an empty accountID uses the default.
// PUT /accounts/{account_id}/documents/{document_id}/tags.
func (r *DocumentResource) ReplaceTags(ctx context.Context, accountID, documentID string, tags []string) ([]models.Tag, error) {
	return r.writeTags(ctx, http.MethodPut, accountID, documentID, tags)
}

// AppendTags attaches tag IDs without removing existing tags and returns the
// resulting set. Re-attaching a present tag is a no-op. The live API also
// accepts names and creates unknown names as a compatibility extension. It
// requires client authentication and an empty accountID uses the default.
// POST /accounts/{account_id}/documents/{document_id}/tags.
func (r *DocumentResource) AppendTags(ctx context.Context, accountID, documentID string, tags []string) ([]models.Tag, error) {
	return r.writeTags(ctx, http.MethodPost, accountID, documentID, tags)
}

func (r *DocumentResource) writeTags(ctx context.Context, method, accountID, documentID string, tags []string) ([]models.Tag, error) {
	accountID = resolveAccountID(accountID, r.accountID)
	path := "/accounts/" + url.PathEscape(accountID) + "/documents/" + url.PathEscape(documentID) + "/tags"
	return fetchList[models.Tag](ctx, r.http.NewRequest(method, path).WithBody(models.SetDocumentTagsRequest{Tags: nonNil(tags)}))
}

// DetachTag detaches a single tag from a document. The tag itself is not
// deleted, and detaching a tag that was not attached is a no-op. It requires
// client authentication, returns only error (discarding the documented
// {detached:boolean} result), and uses the default for an empty accountID.
// DELETE /accounts/{account_id}/documents/{document_id}/tags/{tag_id}.
func (r *DocumentResource) DetachTag(ctx context.Context, accountID, documentID, tagID string) error {
	return r.detachTag(ctx, accountID, documentID, tagID, nil)
}

// DetachTagWithResult detaches a tag and returns the documented result.
// DELETE /accounts/{account_id}/documents/{document_id}/tags/{tag_id}.
func (r *DocumentResource) DetachTagWithResult(ctx context.Context, accountID, documentID, tagID string) (*models.DocumentTagDetachResult, error) {
	var out models.DocumentTagDetachResult
	if err := r.detachTag(ctx, accountID, documentID, tagID, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *DocumentResource) detachTag(ctx context.Context, accountID, documentID, tagID string, out any) error {
	accountID = resolveAccountID(accountID, r.accountID)

	path := "/accounts/" + url.PathEscape(accountID) + "/documents/" + url.PathEscape(documentID) + "/tags/" + url.PathEscape(tagID)
	_, err := r.http.NewRequest(http.MethodDelete, path).Execute(ctx, out)
	return err
}

// ListStatuses returns the authenticated endpoint's DocumentStatusInfo payloads.
// GET /documents/statuses.
func (r *DocumentResource) ListStatuses(ctx context.Context) ([]models.DocumentStatusInfo, error) {
	return fetchList[models.DocumentStatusInfo](ctx, r.http.NewRequest(http.MethodGet, "/documents/statuses"))
}

// ListWatchers returns the document's watcher contacts in their configured order,
// omitting deleted contacts. Requires API-key or user-token authentication;
// third-party OAuth applications cannot read watchers.
// GET /documents/{document_id}/watchers.
func (r *DocumentResource) ListWatchers(ctx context.Context, documentID string) ([]models.Signer, error) {
	path := "/documents/" + url.PathEscape(documentID) + "/watchers"
	return fetchList[models.Signer](ctx, r.http.NewRequest(http.MethodGet, path))
}

// SetWatchers replaces up to ten watcher contacts and returns their Signer records.
// Requires API-key or user-token authentication, not third-party OAuth. Contacts
// must have email addresses. An empty non-nil WatcherIDs slice clears the list. Watchers
// receive a terminal-state email without links or files; ended documents reject changes.
// PUT /documents/{document_id}/watchers.
func (r *DocumentResource) SetWatchers(ctx context.Context, documentID string, body *models.SetDocumentWatchersRequest) ([]models.Signer, error) {
	path := "/documents/" + url.PathEscape(documentID) + "/watchers"
	return fetchList[models.Signer](ctx, r.http.NewRequest(http.MethodPut, path).WithBody(body))
}

// SetTeam returns the filed document using owner or sender authentication.
// A nil teamID makes it visible workspace-wide (owners only). Move documents
// in an envelope through Envelopes.SetTeam.
// PUT /documents/{document_id}/team.
func (r *DocumentResource) SetTeam(ctx context.Context, documentID string, teamID *string) (*models.Document, error) {
	path := "/documents/" + url.PathEscape(documentID) + "/team"
	return fetch[models.Document](ctx, r.http.NewRequest(http.MethodPut, path).WithBody(map[string]*string{"team_id": teamID}))
}

// DeleteIfUnassigned deletes an authenticated document only if it has no
// assignment. A 409 DocumentAssigned leaves the document and invitations intact.
// DELETE /documents/{document_id}?unassigned_only=true.
func (r *DocumentResource) DeleteIfUnassigned(ctx context.Context, documentID string) error {
	_, err := r.http.NewRequest(http.MethodDelete, "/documents/"+url.PathEscape(documentID)).WithQuery("unassigned_only", "true").Execute(ctx, nil)
	return err
}

// GetRetention returns the announced hiding date and exemption status.
// Requires an owner's API key or user token and a plan with retention.
// GET /documents/{document_id}/retention.
func (r *DocumentResource) GetRetention(ctx context.Context, documentID string) (*models.DocumentRetention, error) {
	path := "/documents/" + url.PathEscape(documentID) + "/retention"
	return fetch[models.DocumentRetention](ctx, r.http.NewRequest(http.MethodGet, path))
}

// Keep permanently exempts a document from retention, cancels any announced
// hiding and returns its retention state. Repeated calls have no further effect.
// Requires an owner's API key or user token and a plan with retention.
// PUT /documents/{document_id}/retention/keep.
func (r *DocumentResource) Keep(ctx context.Context, documentID string) (*models.DocumentRetention, error) {
	path := "/documents/" + url.PathEscape(documentID) + "/retention/keep"
	return fetch[models.DocumentRetention](ctx, r.http.NewRequest(http.MethodPut, path))
}
