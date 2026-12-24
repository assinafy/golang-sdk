package resources

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	sdkerrors "github.com/assinafy/golang-sdk/v2/errors"
	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

// AssignmentResource exposes authenticated assignment management and
// signer-access-code signing endpoints. Its methods follow the package-level
// response and error contract.
type AssignmentResource struct {
	http      *internal.HTTPClient
	accountID string
}

// NewAssignmentResource constructs an AssignmentResource. The first optional
// accountID supplies the default workspace for List.
func NewAssignmentResource(httpClient *internal.HTTPClient, accountID ...string) *AssignmentResource {
	r := &AssignmentResource{http: httpClient}
	if len(accountID) > 0 {
		r.accountID = accountID[0]
	}
	return r
}

// List returns a page of assignments, paginated via X-Pagination-* headers.
// params.AccountID overrides the configured account ID, sent as accountId.
// API keys and user tokens require it; OAuth can use its token's workspace.
// It sends page, per-page, and any populated shared search and sort parameters.
// GET /assignments.
func (r *AssignmentResource) List(ctx context.Context, params *models.ListParams) (*models.PaginatedResult[models.Assignment], error) {
	req := r.http.NewRequest(http.MethodGet, "/assignments")
	accountID := r.accountID
	if params != nil {
		accountID = resolveAccountID(params.AccountID, accountID)
	}
	req.WithQuery("accountId", accountID)
	applyListParams(req, params)

	return fetchPage[models.Assignment](ctx, req)
}

// Create sends CreateAssignmentRequest for an authenticated document and returns
// the created Assignment. It starts the virtual or collect signing workflow and
// can dispatch signer notifications. An omitted method defaults to virtual.
// Set IdempotencyKey before the first attempt and reuse it on the same document
// after a lost response. OAuth needs documents:read in addition to documents:write
// for the API to honor the key.
// An explicit non-virtual method for a DigitalCertificate signer returns
// errors.ErrDigitalCertificateRequiresVirtual before a request.
// POST /documents/{document_id}/assignments.
func (r *AssignmentResource) Create(ctx context.Context, documentID string, body *models.CreateAssignmentRequest) (*models.Assignment, error) {
	if err := validateAssignmentCertificateMethod(body); err != nil {
		return nil, err
	}
	path := "/documents/" + url.PathEscape(documentID) + "/assignments"
	req := r.http.NewRequest(http.MethodPost, path).WithBody(body)
	if body != nil && body.IdempotencyKey != "" {
		req.WithHeader("Idempotency-Key", body.IdempotencyKey).WithoutReplay()
	}
	return fetch[models.Assignment](ctx, req)
}

// EstimateCost sends the creation-shaped CreateAssignmentRequest using client
// authentication and returns CostEstimate without creating an assignment. A
// non-virtual DigitalCertificate signer returns
// errors.ErrDigitalCertificateRequiresVirtual before a request.
// POST /documents/{document_id}/assignments/estimate-cost.
//
// Deprecated: use EstimateCostWithRequest for the endpoint's dedicated body.
func (r *AssignmentResource) EstimateCost(ctx context.Context, documentID string, body *models.CreateAssignmentRequest) (*models.CostEstimate, error) {
	// The API prices per signer in both modes and rejects a body without one.
	if body == nil {
		return nil, fmt.Errorf("%w: cost estimate body is nil", sdkerrors.ErrInvalidInput)
	}
	if len(body.Signers)+len(body.SignerIDs) == 0 {
		return nil, fmt.Errorf("%w: at least one signer is required for a cost estimate", sdkerrors.ErrInvalidInput)
	}
	if err := validateAssignmentCertificateMethod(body); err != nil {
		return nil, err
	}
	path := "/documents/" + url.PathEscape(documentID) + "/assignments/estimate-cost"
	return fetch[models.CostEstimate](ctx, r.http.NewRequest(http.MethodPost, path).WithBody(body))
}

// EstimateCostWithRequest sends EstimateAssignmentCostRequest using client
// authentication and returns CostEstimate without creating an assignment. An
// explicitly non-virtual DigitalCertificate method returns
// errors.ErrDigitalCertificateRequiresVirtual before a request. Method may be
// omitted; set it to the intended assignment method for a matching estimate.
// POST /documents/{document_id}/assignments/estimate-cost.
func (r *AssignmentResource) EstimateCostWithRequest(ctx context.Context, documentID string, body *models.EstimateAssignmentCostRequest) (*models.CostEstimate, error) {
	// The API prices per signer in both modes and rejects a body without one.
	if body == nil {
		return nil, fmt.Errorf("%w: cost estimate body is nil", sdkerrors.ErrInvalidInput)
	}
	if len(body.Signers) == 0 {
		return nil, fmt.Errorf("%w: at least one signer is required for a cost estimate", sdkerrors.ErrInvalidInput)
	}
	for _, signer := range body.Signers {
		if err := requireVirtualDigitalCertificate(body.Method, signer.VerificationMethod); err != nil {
			return nil, err
		}
	}
	path := "/documents/" + url.PathEscape(documentID) + "/assignments/estimate-cost"
	return fetch[models.CostEstimate](ctx, r.http.NewRequest(http.MethodPost, path).WithBody(body))
}

func validateAssignmentCertificateMethod(body *models.CreateAssignmentRequest) error {
	if body == nil {
		return nil
	}
	for _, signer := range body.Signers {
		if err := requireVirtualDigitalCertificate(body.Method, signer.VerificationMethod); err != nil {
			return err
		}
	}
	return nil
}

func replacementPath(documentID, signerID string) string {
	return "/documents/" + url.PathEscape(documentID) + "/signers/" + url.PathEscape(signerID) + "/replacement"
}

// PreviewReplacement uses the original sender's workspace credentials to return
// the ordered pending documents, required channels and immediate invitation cost.
// GET /documents/{document_id}/signers/{signer_id}/replacement.
func (r *AssignmentResource) PreviewReplacement(ctx context.Context, documentID, signerID string) (*models.SignerReplacementPreview, error) {
	return fetch[models.SignerReplacementPreview](ctx, r.http.NewRequest(http.MethodGet, replacementPath(documentID, signerID)))
}

// ReplaceSigner uses the original sender's workspace credentials to move pending
// requests from signerID to body.SignerID. The active step sends an invitation.
// On a 409 error, refresh PreviewReplacement and confirm the scope and cost again.
// POST /documents/{document_id}/signers/{signer_id}/replacement.
func (r *AssignmentResource) ReplaceSigner(ctx context.Context, documentID, signerID string, body *models.ReplaceSignerRequest) error {
	_, err := r.http.NewRequest(http.MethodPost, replacementPath(documentID, signerID)).
		WithBody(body).WithoutReplay().Execute(ctx, nil)
	return err
}

// ResendNotification uses client authentication, re-sends one signer's
// invitation, and returns ResendNotificationResult. Delivery or balance failures
// are returned as API errors.
// PUT /documents/{document_id}/assignments/{assignment_id}/signers/{signer_id}/resend.
func (r *AssignmentResource) ResendNotification(ctx context.Context, documentID, assignmentID, signerID string) (*models.ResendNotificationResult, error) {
	path := "/documents/" + url.PathEscape(documentID) +
		"/assignments/" + url.PathEscape(assignmentID) +
		"/signers/" + url.PathEscape(signerID) +
		"/resend"
	return fetch[models.ResendNotificationResult](ctx, r.http.NewRequest(http.MethodPut, path))
}

// EstimateResendCost uses client authentication and returns CostEstimate for one
// signer notification without sending it.
// POST /documents/{document_id}/assignments/{assignment_id}/signers/{signer_id}/estimate-resend-cost.
func (r *AssignmentResource) EstimateResendCost(ctx context.Context, documentID, assignmentID, signerID string) (*models.CostEstimate, error) {
	path := "/documents/" + url.PathEscape(documentID) +
		"/assignments/" + url.PathEscape(assignmentID) +
		"/signers/" + url.PathEscape(signerID) +
		"/estimate-resend-cost"
	return fetch[models.CostEstimate](ctx, r.http.NewRequest(http.MethodPost, path))
}

// ResetExpiration sets the assignment's expiration to expiresAt, an ISO-8601
// date-time at least one hour in the future, or removes the expiration when
// expiresAt is nil. It uses client authentication and returns the updated
// Assignment. Closed documents produce an API error.
//
// Request: {"expires_at": string | null}; the key is always sent.
//
// PUT /documents/{document_id}/assignments/{assignment_id}/reset-expiration.
func (r *AssignmentResource) ResetExpiration(ctx context.Context, documentID, assignmentID string, expiresAt *string) (*models.Assignment, error) {
	return r.ResetExpirationWithRequest(ctx, documentID, assignmentID, models.ResetAssignmentExpirationRequest{ExpiresAt: expiresAt})
}

// ResetExpirationWithRequest sends body as {"expires_at": string | null} and
// returns the updated Assignment. A nil body.ExpiresAt sends null, which
// removes the expiration. It uses client authentication.
//
// PUT /documents/{document_id}/assignments/{assignment_id}/reset-expiration.
func (r *AssignmentResource) ResetExpirationWithRequest(ctx context.Context, documentID, assignmentID string, body models.ResetAssignmentExpirationRequest) (*models.Assignment, error) {
	path := "/documents/" + url.PathEscape(documentID) +
		"/assignments/" + url.PathEscape(assignmentID) +
		"/reset-expiration"
	return fetch[models.Assignment](ctx, r.http.NewRequest(http.MethodPut, path).WithBody(body))
}

// Sign authenticates with signerAccessCode, sends the SignDocumentItem array,
// records the signer's submitted values, and discards the returned Assignment.
// Virtual signing requires confirmed data and, when RequireSignatureImage is
// set, a signature image. Collect requires both signature and initial images.
// Use SignAndGet to retain the signer-facing response.
// POST /documents/{document_id}/assignments/{assignment_id}.
func (r *AssignmentResource) Sign(ctx context.Context, documentID, assignmentID, signerAccessCode string, items []models.SignDocumentItem) error {
	return r.sign(ctx, documentID, assignmentID, signerAccessCode, items, models.SignOptions{}, nil)
}

// SignAndGet signs using only signerAccessCode and returns the signer-facing
// Assignment: its own items, no signing URLs and redacted other-party contacts.
// For virtual signing, confirm data and send an empty items array. On
// SignatureMissing, supply the signer's image with UploadSignatureWithReuse.
// Collect needs both images. DigitalCertificate uses its separate handshake.
// Repeating a completed signature returns the current assignment without changes.
// POST /documents/{document_id}/assignments/{assignment_id}.
func (r *AssignmentResource) SignAndGet(ctx context.Context, documentID, assignmentID, signerAccessCode string, items []models.SignDocumentItem) (*models.Assignment, error) {
	return r.SignWithOptions(ctx, documentID, assignmentID, signerAccessCode, items, models.SignOptions{})
}

// SignWithOptions signs with the signer code and returns the signer-facing
// assignment. Set ScrolledToEnd only after the signer reaches the document end.
// POST /documents/{document_id}/assignments/{assignment_id}.
func (r *AssignmentResource) SignWithOptions(ctx context.Context, documentID, assignmentID, signerAccessCode string, items []models.SignDocumentItem, opts models.SignOptions) (*models.Assignment, error) {
	var out models.Assignment
	if err := r.sign(ctx, documentID, assignmentID, signerAccessCode, items, opts, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *AssignmentResource) sign(ctx context.Context, documentID, assignmentID, signerAccessCode string, items []models.SignDocumentItem, opts models.SignOptions, out any) error {
	path := "/documents/" + url.PathEscape(documentID) + "/assignments/" + url.PathEscape(assignmentID)
	req := signingRequest(r.http, http.MethodPost, path, signerAccessCode, opts)
	_, err := req.WithBody(nonNil(items)).Execute(ctx, out)
	return err
}

// Decline uses a signer or approver code to reject the document with the
// required decline_reason. It discards the empty response array.
// PUT /documents/{document_id}/assignments/{assignment_id}/reject.
func (r *AssignmentResource) Decline(ctx context.Context, documentID, assignmentID, signerAccessCode, reason string) error {
	body := map[string]string{"decline_reason": reason}
	path := "/documents/" + url.PathEscape(documentID) +
		"/assignments/" + url.PathEscape(assignmentID) +
		"/reject"
	_, err := r.http.NewRequest(http.MethodPut, path).
		WithSignerAccessCode(signerAccessCode).
		WithBody(body).
		Execute(ctx, nil)
	return err
}

// ListWhatsAppNotifications uses client authentication and returns the
// assignment's WhatsAppNotification delivery-attempt payloads.
// GET /documents/{document_id}/assignments/{assignment_id}/whatsapp-notifications.
func (r *AssignmentResource) ListWhatsAppNotifications(ctx context.Context, documentID, assignmentID string) ([]models.WhatsAppNotification, error) {
	path := "/documents/" + url.PathEscape(documentID) +
		"/assignments/" + url.PathEscape(assignmentID) +
		"/whatsapp-notifications"
	return fetchList[models.WhatsAppNotification](ctx, r.http.NewRequest(http.MethodGet, path))
}

// GetIdentityReview uses client API-key or bearer authentication and returns
// the signer's identity evidence summary for account review. An unavailable
// verification produces a 404 APIError. Images are available only InReview.
// GET /documents/{document_id}/assignments/{assignment_id}/signers/{signer_id}/identity-verification.
func (r *AssignmentResource) GetIdentityReview(ctx context.Context, documentID, assignmentID, signerID string) (*models.SignerIdentityReview, error) {
	return fetch[models.SignerIdentityReview](ctx, r.http.NewRequest(http.MethodGet, identityReviewPath(documentID, assignmentID, signerID)))
}

// DownloadIdentityReviewImage uses client API-key or bearer authentication and
// returns raw JPEG, PNG or PDF evidence bytes. name must appear in the review's
// Images (document_front, document_back, document_pdf, face). Images are fetched
// from the provider only while InReview; once decided the API returns 404.
// GET /documents/{document_id}/assignments/{assignment_id}/signers/{signer_id}/identity-verification/images/{name}.
func (r *AssignmentResource) DownloadIdentityReviewImage(ctx context.Context, documentID, assignmentID, signerID, name string) ([]byte, error) {
	return r.http.Download(ctx, identityReviewPath(documentID, assignmentID, signerID)+"/images/"+url.PathEscape(name), nil)
}

// DecideIdentityReview sends DecideIdentityReviewRequest using client API-key
// or bearer authentication and returns the decided review. The verification
// must be InReview and the document pending_signature or pending_identity_review.
// Approval releases certification when every signer has signed and no review
// remains. Rejection cancels the document and notifies signers and copy receivers.
// POST /documents/{document_id}/assignments/{assignment_id}/signers/{signer_id}/identity-verification/review.
func (r *AssignmentResource) DecideIdentityReview(ctx context.Context, documentID, assignmentID, signerID string, body *models.DecideIdentityReviewRequest) (*models.SignerIdentityReview, error) {
	return fetch[models.SignerIdentityReview](ctx, r.http.NewRequest(http.MethodPost, identityReviewPath(documentID, assignmentID, signerID)+"/review").WithBody(body))
}

func identityReviewPath(documentID, assignmentID, signerID string) string {
	return "/documents/" + url.PathEscape(documentID) + "/assignments/" + url.PathEscape(assignmentID) +
		"/signers/" + url.PathEscape(signerID) + "/identity-verification"
}

// GetSigningInfo authenticates with signerAccessCode and returns the signer-facing
// Document payload without requiring a client credential.
// GET /sign.
func (r *AssignmentResource) GetSigningInfo(ctx context.Context, signerAccessCode string) (*models.Document, error) {
	return r.GetSigningInfoWithParams(ctx, signerAccessCode, nil)
}

// GetSigningInfoWithTerms authenticates with signerAccessCode, sends the
// has_accepted_terms query value, and returns the signer-facing Document. The
// terms flag can update signer state; no client credential is required.
// GET /sign?has_accepted_terms={value}.
func (r *AssignmentResource) GetSigningInfoWithTerms(ctx context.Context, signerAccessCode string, hasAcceptedTerms bool) (*models.Document, error) {
	return r.GetSigningInfoWithParams(ctx, signerAccessCode, &models.SigningDocumentParams{HasAcceptedTerms: &hasAcceptedTerms})
}

// GetSigningInfoWithParams uses only the signer access code to open a document,
// optionally selecting an envelope document and expanding envelope or require_scroll_to_end.
// GET /sign.
func (r *AssignmentResource) GetSigningInfoWithParams(ctx context.Context, signerAccessCode string, params *models.SigningDocumentParams) (*models.Document, error) {
	req := r.http.NewRequest(http.MethodGet, "/sign").WithSignerAccessCode(signerAccessCode)
	if params != nil {
		req.WithQuery("expand", params.Expand).WithQuery("document_id", params.DocumentID)
		if params.HasAcceptedTerms != nil {
			req.WithQuery("has_accepted_terms", strconv.FormatBool(*params.HasAcceptedTerms))
		}
	}
	return fetch[models.Document](ctx, req)
}

// SignerCapacities returns one row per capacity in document order,
// or an empty list before assignment. Uses workspace credentials or OAuth
// documents:read; signer access codes are not accepted.
// GET /documents/{document_id}/signer-capacities.
func (r *AssignmentResource) SignerCapacities(ctx context.Context, documentID string) ([]models.DocumentSignerCapacity, error) {
	path := "/documents/" + url.PathEscape(documentID) + "/signer-capacities"
	return fetchList[models.DocumentSignerCapacity](ctx, r.http.NewRequest(http.MethodGet, path))
}

// NotificationHistory returns each assignment signer's delivery history,
// including nullable delivered_at and opened_at. Uses workspace credentials or
// OAuth documents:read; an unassigned document returns an empty list.
// GET /documents/{document_id}/notification-history.
func (r *AssignmentResource) NotificationHistory(ctx context.Context, documentID string) ([]models.SignerNotificationHistory, error) {
	path := "/documents/" + url.PathEscape(documentID) + "/notification-history"
	return fetchList[models.SignerNotificationHistory](ctx, r.http.NewRequest(http.MethodGet, path))
}
