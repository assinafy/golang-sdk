package resources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	sdkerrors "github.com/assinafy/golang-sdk/v2/errors"
	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

// SignerResource exposes authenticated account-signer operations and
// signer-access-code session operations. Its methods follow the package-level
// account-selection and error contract.
type SignerResource struct {
	http      *internal.HTTPClient
	accountID string
}

// NewSignerResource constructs a SignerResource bound to the given HTTPClient
// and default account ID.
func NewSignerResource(httpClient *internal.HTTPClient, accountID string) *SignerResource {
	return &SignerResource{http: httpClient, accountID: accountID}
}

// Create sends CreateSignerRequest and returns the created Signer. It requires
// client authentication; an empty accountID uses the configured default.
// Reuse CreateSignerRequest.IdempotencyKey after a lost response to get what the
// first request created.
// POST /accounts/{account_id}/signers.
func (r *SignerResource) Create(ctx context.Context, accountID string, body *models.CreateSignerRequest) (*models.Signer, error) {
	accountID = resolveAccountID(accountID, r.accountID)

	path := "/accounts/" + url.PathEscape(accountID) + "/signers"
	req := r.http.NewRequest(http.MethodPost, path).WithBody(body)
	if body != nil {
		withIdempotencyKey(req, body.IdempotencyKey)
	}
	return fetch[models.Signer](ctx, req)
}

// List returns Signer payloads and X-Pagination metadata using ListParams. It requires client authentication; an empty
// accountID uses the configured default.
// GET /accounts/{account_id}/signers.
func (r *SignerResource) List(ctx context.Context, accountID string, params *models.ListParams) (*models.PaginatedResult[models.Signer], error) {
	accountID = resolveAccountID(accountID, r.accountID)

	req := r.http.NewRequest(http.MethodGet, "/accounts/"+url.PathEscape(accountID)+"/signers")
	applyListParams(req, params)

	return fetchPage[models.Signer](ctx, req)
}

// Get returns one authenticated Signer payload. An empty accountID uses the
// configured default.
// GET /accounts/{account_id}/signers/{signer_id}.
func (r *SignerResource) Get(ctx context.Context, accountID, signerID string) (*models.Signer, error) {
	accountID = resolveAccountID(accountID, r.accountID)

	path := "/accounts/" + url.PathEscape(accountID) + "/signers/" + url.PathEscape(signerID)
	return fetch[models.Signer](ctx, r.http.NewRequest(http.MethodGet, path))
}

// Update sends UpdateSignerRequest and returns the updated Signer. It requires
// client authentication; an empty accountID uses the default and nil request
// fields leave their attributes unchanged.
// PUT /accounts/{account_id}/signers/{signer_id}.
func (r *SignerResource) Update(ctx context.Context, accountID, signerID string, body *models.UpdateSignerRequest) (*models.Signer, error) {
	accountID = resolveAccountID(accountID, r.accountID)

	path := "/accounts/" + url.PathEscape(accountID) + "/signers/" + url.PathEscape(signerID)
	return fetch[models.Signer](ctx, r.http.NewRequest(http.MethodPut, path).WithBody(body))
}

// Delete removes an authenticated workspace signer and returns only error,
// discarding the documented empty data array. An empty accountID uses the
// configured default. A document association, even a hidden one, returns 400.
// DELETE /accounts/{account_id}/signers/{signer_id}.
func (r *SignerResource) Delete(ctx context.Context, accountID, signerID string) error {
	accountID = resolveAccountID(accountID, r.accountID)

	path := "/accounts/" + url.PathEscape(accountID) + "/signers/" + url.PathEscape(signerID)
	_, err := r.http.NewRequest(http.MethodDelete, path).Execute(ctx, nil)
	return err
}

// GetSelf authenticates with signerAccessCode and returns the current Signer,
// including saved-signature flags, without requiring a client credential.
// GET /signers/self.
func (r *SignerResource) GetSelf(ctx context.Context, signerAccessCode string) (*models.Signer, error) {
	return fetch[models.Signer](ctx, r.http.NewRequest(http.MethodGet, "/signers/self").
		WithSignerAccessCode(signerAccessCode))
}

// GetWorkflow uses only the verified participant's code to return the current
// role and the pending documents eligible for handoff. A nil Handoff disables transfer.
// GET /signers/workflow.
func (r *SignerResource) GetWorkflow(ctx context.Context, signerAccessCode string) (*models.SigningWorkflow, error) {
	return fetch[models.SigningWorkflow](ctx, r.http.NewRequest(http.MethodGet, "/signers/workflow").
		WithSignerAccessCode(signerAccessCode))
}

// Approve records a verified approver's explicit decision using only their code
// and returns any error. Declare scrolling only after reaching the end. To reject,
// use Assignments.Decline with the reason.
// POST /signers/approve.
func (r *SignerResource) Approve(ctx context.Context, signerAccessCode string, opts models.SignOptions) error {
	body := map[string]bool{}
	if opts.ScrolledToEnd {
		body["scrolled_to_end"] = true
	}
	_, err := r.http.NewRequest(http.MethodPost, "/signers/approve").
		WithSignerAccessCode(signerAccessCode).WithBody(body).WithoutReplay().Execute(ctx, nil)
	return err
}

// Handoff uses only the verified signer's code to transfer all listed documents
// once to a new recipient. Success expires the old pending links. On a 409 error,
// read GetWorkflow again and ask the signer to confirm the new list.
// POST /signers/handoff.
func (r *SignerResource) Handoff(ctx context.Context, signerAccessCode string, body *models.SignerHandoffRequest) error {
	_, err := r.http.NewRequest(http.MethodPost, "/signers/handoff").
		WithSignerAccessCode(signerAccessCode).WithBody(body).WithoutReplay().Execute(ctx, nil)
	return err
}

// GetTheme returns the sending workspace's branding using only the signer code.
// Available before verification and after the document is deleted.
// GET /sign/theme.
func (r *SignerResource) GetTheme(ctx context.Context, signerAccessCode string) (*models.AccountTheme, error) {
	return fetch[models.AccountTheme](ctx, r.http.NewRequest(http.MethodGet, "/sign/theme").WithSignerAccessCode(signerAccessCode))
}

// DownloadLogo returns the workspace logo using only the signer code. An absent
// logo returns a 404 APIError; no workspace credential is sent.
// GET /sign/logo.
func (r *SignerResource) DownloadLogo(ctx context.Context, signerAccessCode string) ([]byte, error) {
	return r.http.DownloadAsSigner(ctx, "/sign/logo", nil, signerAccessCode)
}

// GetIdentityVerification authenticates only with signerAccessCode and returns
// the identity-document state. CanStart permits a first session or replacing an
// Expired one. InReview permits signing but holds certification for account
// review. Declined or Abandoned requires a new document and assignment.
// GET /signers/identity-verification.
func (r *SignerResource) GetIdentityVerification(ctx context.Context, signerAccessCode string) (*models.IdentityVerificationStatus, error) {
	return fetch[models.IdentityVerificationStatus](ctx, r.http.NewRequest(http.MethodGet, "/signers/identity-verification").
		WithSignerAccessCode(signerAccessCode))
}

// StartIdentityVerification authenticates only with signerAccessCode, records
// explicit biometric-processing consent and returns a hosted capture session.
// Nil or false consent wraps errors.ErrInvalidInput before any request.
// A session can start only before one exists or after it
// Expired; any other state produces a 400 APIError. Restarting an expired
// session incurs no additional charge. Preserve the returned URL's fragment.
// POST /signers/identity-verification.
func (r *SignerResource) StartIdentityVerification(ctx context.Context, signerAccessCode string, body *models.StartIdentityVerificationRequest) (*models.IdentityVerificationSession, error) {
	if body == nil || !body.Consent {
		return nil, fmt.Errorf("%w: explicit biometric-processing consent is required", sdkerrors.ErrInvalidInput)
	}
	return fetch[models.IdentityVerificationSession](ctx, r.http.NewRequest(http.MethodPost, "/signers/identity-verification").
		WithSignerAccessCode(signerAccessCode).WithBody(body))
}

// AcceptTerms authenticates with signerAccessCode and records terms acceptance.
// It returns the signer's full name, nullable email and acceptance flag.
// PUT /signers/accept-terms.
func (r *SignerResource) AcceptTerms(ctx context.Context, signerAccessCode string) (*models.Signer, error) {
	var out models.Signer
	if err := r.acceptTerms(ctx, signerAccessCode, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AcceptTermsOnly authenticates with signerAccessCode, records terms acceptance,
// and discards the signer details.
// PUT /signers/accept-terms.
func (r *SignerResource) AcceptTermsOnly(ctx context.Context, signerAccessCode string) error {
	return r.acceptTerms(ctx, signerAccessCode, nil)
}

// StopReminders authenticates with signerAccessCode and disables automatic
// reminders for that signer. Manual reminders and deadline notices remain enabled.
// Repeated calls succeed without changing the result.
// PUT /signers/stop-reminders.
func (r *SignerResource) StopReminders(ctx context.Context, signerAccessCode string) error {
	_, err := r.http.NewRequest(http.MethodPut, "/signers/stop-reminders").
		WithSignerAccessCode(signerAccessCode).
		Execute(ctx, nil)
	return err
}

func (r *SignerResource) acceptTerms(ctx context.Context, signerAccessCode string, out any) error {
	_, err := r.http.NewRequest(http.MethodPut, "/signers/accept-terms").
		WithSignerAccessCode(signerAccessCode).
		Execute(ctx, out)
	return err
}

// VerifyOTP submits the one-time code sent to the signer by email or WhatsApp
// and discards the empty response array. The signer credential is supplied as the
// signer-access-code query parameter; only the required verification-code
// travels in the body: {"verification-code": string}.
// POST /verify.
func (r *SignerResource) VerifyOTP(ctx context.Context, signerAccessCode, verificationCode string) error {
	body := map[string]string{"verification-code": verificationCode}
	_, err := r.http.NewRequest(http.MethodPost, "/verify").
		WithSignerAccessCode(signerAccessCode).
		WithBody(body).
		Execute(ctx, nil)
	return err
}

// VerifyEmail submits the email or WhatsApp one-time code and discards
// the empty response array.
// POST /verify.
//
// Deprecated: use VerifyOTP, which names both supported delivery channels.
func (r *SignerResource) VerifyEmail(ctx context.Context, signerAccessCode, verificationCode string) error {
	return r.VerifyOTP(ctx, signerAccessCode, verificationCode)
}

// ConfirmData authenticates with signerAccessCode, sends ConfirmSignerDataRequest,
// updates the signing-session data, and discards the empty response array.
// PUT /documents/{document_id}/signers/confirm-data.
func (r *SignerResource) ConfirmData(ctx context.Context, documentID, signerAccessCode string, body *models.ConfirmSignerDataRequest) error {
	return r.confirmData(ctx, documentID, signerAccessCode, body, nil)
}

// ConfirmDataAndGet confirms data using only signerAccessCode and retains a
// legacy Signer response when supplied. The published empty-list success returns
// a zero-value Signer; no follow-up read is performed.
// PUT /documents/{document_id}/signers/confirm-data.
//
// Deprecated: use ConfirmData, then GetSelf if current signer data is needed.
func (r *SignerResource) ConfirmDataAndGet(ctx context.Context, documentID, signerAccessCode string, body *models.ConfirmSignerDataRequest) (*models.Signer, error) {
	var out models.Signer
	var raw json.RawMessage
	if err := r.confirmData(ctx, documentID, signerAccessCode, body, &raw); err != nil {
		return nil, err
	}
	if len(raw) > 0 {
		var empty []json.RawMessage
		if err := json.Unmarshal(raw, &empty); err != nil || len(empty) != 0 {
			if err := json.Unmarshal(raw, &out); err != nil {
				return nil, fmt.Errorf("assinafy: decode confirmed signer: %w", err)
			}
		}
	}
	return &out, nil
}

func (r *SignerResource) confirmData(ctx context.Context, documentID, signerAccessCode string, body *models.ConfirmSignerDataRequest, out any) error {
	path := "/documents/" + url.PathEscape(documentID) + "/signers/confirm-data"
	_, err := r.http.NewRequest(http.MethodPut, path).
		WithSignerAccessCode(signerAccessCode).
		WithBody(body).
		Execute(ctx, out)
	return err
}

// UploadSignature uses the signer code to store a raw PNG or JPEG as "signature"
// or "initial" and discards the empty response array. Collect signing needs both
// images. Each completed signature retains the images used to sign it.
// POST /signature.
func (r *SignerResource) UploadSignature(ctx context.Context, signerAccessCode, signatureType string, image []byte) error {
	contentType, err := validateSignatureImage(image)
	if err != nil {
		return err
	}
	return r.uploadSignature(ctx, signerAccessCode, signatureType, nil, contentType, image)
}

// UploadSignatureWithContentType authenticates with signerAccessCode and sends
// raw image bytes with a caller-selected content type. The API accepts PNG and JPEG.
// POST /signature.
//
// Deprecated: use UploadSignature, which detects PNG or JPEG.
func (r *SignerResource) UploadSignatureWithContentType(ctx context.Context, signerAccessCode, signatureType, contentType string, image []byte) error {
	return r.uploadSignature(ctx, signerAccessCode, signatureType, nil, contentType, image)
}

// UploadSignatureWithReuse uploads a PNG or JPEG signature/initial image and records
// whether it may be reused in future signing processes. It authenticates with
// signerAccessCode and discards the empty response array.
// POST /signature?type={type}&reuse={value}.
func (r *SignerResource) UploadSignatureWithReuse(ctx context.Context, signerAccessCode, signatureType string, reuse bool, image []byte) error {
	contentType, err := validateSignatureImage(image)
	if err != nil {
		return err
	}
	return r.uploadSignature(ctx, signerAccessCode, signatureType, &reuse, contentType, image)
}

func validateSignatureImage(image []byte) (string, error) {
	contentType := http.DetectContentType(image)
	if contentType != "image/png" && contentType != "image/jpeg" {
		return "", fmt.Errorf("%w: signature image must be PNG or JPEG", sdkerrors.ErrInvalidInput)
	}
	return contentType, nil
}

func (r *SignerResource) uploadSignature(ctx context.Context, signerAccessCode, signatureType string, reuse *bool, contentType string, image []byte) error {
	req := r.http.NewRequest(http.MethodPost, "/signature").
		WithSignerAccessCode(signerAccessCode).
		WithQuery("type", signatureType).
		WithHeader("Content-Type", contentType).
		WithRawBody(image)
	if reuse != nil {
		req.WithQuery("reuse", strconv.FormatBool(*reuse))
	}
	_, err := req.Execute(ctx, nil)
	return err
}

// StartCertificateSignature opens the ICP-Brasil handshake for a signer whose
// verification method is models.VerificationMethodDigitalCertificate, and
// returns the Web PKI operation token. It authenticates with signerAccessCode
// and needs no client credential.
//
// Those signers cannot use AssignmentResource.Sign, which rejects them with a
// 400; their signature is produced by this two-step exchange instead. Before it
// can run, the signer must have confirmed their data and accepted the terms,
// which one call to ConfirmData with HasAcceptedTerms set can do together. Hand the returned token
// to the browser's Web PKI extension, which signs it with the signer's A1 or A3
// certificate, then call CompleteCertificateSignature. Once the document
// closes, its "pades" artifact carries the qualified signature.
//
// POST /signers/certificate/start.
//
// The route is served, but Assinafy publishes no schema
// for it, so its request and response shapes are not covered by the OpenAPI
// description and may change without a version bump.
func (r *SignerResource) StartCertificateSignature(ctx context.Context, signerAccessCode string) (*models.StartCertificateSignatureResult, error) {
	return r.StartCertificateSignatureWithOptions(ctx, signerAccessCode, models.SignOptions{})
}

// StartCertificateSignatureWithOptions opens the handshake with the signer
// code and scroll declaration and returns the Web PKI token. The request
// schema is unpublished.
// POST /signers/certificate/start.
func (r *SignerResource) StartCertificateSignatureWithOptions(ctx context.Context, signerAccessCode string, opts models.SignOptions) (*models.StartCertificateSignatureResult, error) {
	return fetch[models.StartCertificateSignatureResult](ctx, signingRequest(r.http, http.MethodPost, "/signers/certificate/start", signerAccessCode, opts))
}

// CompleteCertificateSignature finishes the ICP-Brasil handshake started by
// StartCertificateSignature, applying the certificate signature the browser
// extension produced, and returns the name read from that certificate. It
// authenticates with signerAccessCode and needs no client credential.
//
// POST /signers/certificate/complete.
//
// See StartCertificateSignature for the unpublished-contract caveat; use
// models.CompleteCertificateSignatureRequest.Extra to send any field a
// deployment expects beyond the documented ones.
func (r *SignerResource) CompleteCertificateSignature(ctx context.Context, signerAccessCode string, body *models.CompleteCertificateSignatureRequest) (*models.CompleteCertificateSignatureResult, error) {
	return r.CompleteCertificateSignatureWithOptions(ctx, signerAccessCode, body, models.SignOptions{})
}

// CompleteCertificateSignatureWithOptions submits the certificate signature
// with the signer code and scroll declaration and returns the certificate name.
// The request schema is unpublished.
// POST /signers/certificate/complete.
func (r *SignerResource) CompleteCertificateSignatureWithOptions(ctx context.Context, signerAccessCode string, body *models.CompleteCertificateSignatureRequest, opts models.SignOptions) (*models.CompleteCertificateSignatureResult, error) {
	req := signingRequest(r.http, http.MethodPost, "/signers/certificate/complete", signerAccessCode, opts)
	return fetch[models.CompleteCertificateSignatureResult](ctx, req.WithBody(body))
}

// DownloadSignature authenticates with signerAccessCode and returns raw bytes for
// the requested signature type. A missing saved image produces an API error.
// GET /signature/{type}.
func (r *SignerResource) DownloadSignature(ctx context.Context, signerAccessCode, signatureType string) ([]byte, error) {
	return r.http.DownloadAsSigner(ctx, "/signature/"+url.PathEscape(signatureType), nil, signerAccessCode)
}

// SetLanguage saves and returns the signer's language (pt-BR or en) for the
// signing page and future emails in this workspace. Only the signer access
// code is sent. The signer may choose a language before verification.
// PUT /signers/language.
func (r *SignerResource) SetLanguage(ctx context.Context, signerAccessCode, language string) (string, error) {
	var result struct {
		Language string `json:"language"`
	}
	_, err := r.http.NewRequest(http.MethodPut, "/signers/language").WithSignerAccessCode(signerAccessCode).WithBody(map[string]string{"language": language}).Execute(ctx, &result)
	return result.Language, err
}
