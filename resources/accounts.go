package resources

import (
	"context"
	"net/http"
	"net/url"

	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

// AccountResource exposes authenticated workspace Account endpoints. Its
// methods follow the package-level account-selection and error contract.
type AccountResource struct {
	http      *internal.HTTPClient
	accountID string
}

// NewAccountResource constructs an AccountResource bound to the given HTTPClient
// and default account ID.
func NewAccountResource(httpClient *internal.HTTPClient, accountID string) *AccountResource {
	return &AccountResource{http: httpClient, accountID: accountID}
}

// List returns the Account payloads for workspaces available to the
// authenticated user. It requires a configured client credential; each item
// carries the list endpoint's slim account shape.
// GET /accounts.
func (r *AccountResource) List(ctx context.Context) ([]models.Account, error) {
	return fetchList[models.Account](ctx, r.http.NewRequest(http.MethodGet, "/accounts"))
}

// Create sends the required CreateAccountRequest and returns the created Account.
// It requires an authenticated user and creates a new owned workspace.
// Reuse CreateAccountRequest.IdempotencyKey after a lost response to get what the
// first request created.
// POST /accounts.
func (r *AccountResource) Create(ctx context.Context, body *models.CreateAccountRequest) (*models.Account, error) {
	req := r.http.NewRequest(http.MethodPost, "/accounts").WithBody(body)
	if body != nil {
		withIdempotencyKey(req, body.IdempotencyKey)
	}
	return fetch[models.Account](ctx, req)
}

// Get returns one Account payload. It requires client authentication; an empty
// accountID uses the resource's configured default.
// GET /accounts/{account_id}.
func (r *AccountResource) Get(ctx context.Context, accountID string) (*models.Account, error) {
	return r.GetWithParams(ctx, accountID, nil)
}

// GetWithParams returns an authenticated Account with optional expansions.
// Expand=signing_features includes current plan entitlements. OAuth needs
// account:read; an empty accountID uses the configured default.
// GET /accounts/{account_id}.
func (r *AccountResource) GetWithParams(ctx context.Context, accountID string, params *models.AccountGetParams) (*models.Account, error) {
	accountID = resolveAccountID(accountID, r.accountID)

	path := "/accounts/" + url.PathEscape(accountID)
	req := r.http.NewRequest(http.MethodGet, path)
	if params != nil {
		req.WithQuery("expand", params.Expand)
	}
	return fetch[models.Account](ctx, req)
}

// Usage returns the workspace plan and remaining document and credit allowances.
// It uses API-key or user-token authentication; third-party OAuth applications
// receive 403 regardless of scopes. An empty accountID uses the default.
// GET /accounts/{account_id}/usage.
func (r *AccountResource) Usage(ctx context.Context, accountID string) (*models.AccountUsage, error) {
	accountID = resolveAccountID(accountID, r.accountID)
	return fetch[models.AccountUsage](ctx, r.http.NewRequest(http.MethodGet, "/accounts/"+url.PathEscape(accountID)+"/usage"))
}

// GetNotificationPolicy returns the workspace notification rules for a member.
// Editable identifies owners who may change them. It uses API-key or user-token
// authentication; third-party OAuth applications receive 403. An empty accountID
// uses the configured default.
// GET /accounts/{account_id}/notification-policy.
func (r *AccountResource) GetNotificationPolicy(ctx context.Context, accountID string) (*models.NotificationPolicy, error) {
	accountID = resolveAccountID(accountID, r.accountID)
	return fetch[models.NotificationPolicy](ctx, r.http.NewRequest(http.MethodGet, "/accounts/"+url.PathEscape(accountID)+"/notification-policy"))
}

// UpdateNotificationPolicy merges supplied rules and returns the complete policy.
// It requires a workspace owner's API key or user token; third-party OAuth is
// refused. False event rules suppress all channels except the identity-review
// email. An empty accountID uses the configured default.
// PUT /accounts/{account_id}/notification-policy.
func (r *AccountResource) UpdateNotificationPolicy(ctx context.Context, accountID string, body *models.UpdateNotificationPolicyRequest) (*models.NotificationPolicy, error) {
	accountID = resolveAccountID(accountID, r.accountID)
	return fetch[models.NotificationPolicy](ctx, r.http.NewRequest(http.MethodPut, "/accounts/"+url.PathEscape(accountID)+"/notification-policy").WithBody(body))
}

// Update sends UpdateAccountRequest and returns the updated Account. It requires
// client authentication; an empty accountID uses the configured default, and
// nil request fields leave their account attributes unchanged.
// PUT /accounts/{account_id}.
func (r *AccountResource) Update(ctx context.Context, accountID string, body *models.UpdateAccountRequest) (*models.Account, error) {
	accountID = resolveAccountID(accountID, r.accountID)

	path := "/accounts/" + url.PathEscape(accountID)
	return fetch[models.Account](ctx, r.http.NewRequest(http.MethodPut, path).WithBody(body))
}

// Delete permanently deletes a workspace and returns only error, discarding the
// documented empty data array. It requires client authentication; an empty
// accountID uses the configured default. Setting force also cancels an active
// paid subscription.
// DELETE /accounts/{account_id}.
func (r *AccountResource) Delete(ctx context.Context, accountID string, force bool) error {
	accountID = resolveAccountID(accountID, r.accountID)
	path := "/accounts/" + url.PathEscape(accountID)
	_, err := r.http.NewRequest(http.MethodDelete, path).WithBody(map[string]bool{"force": force}).Execute(ctx, nil)
	return err
}

// GetTheme returns the AccountTheme payload (name, colors, and nullable logo
// URL). It requires client authentication; an empty accountID uses the default.
// GET /accounts/{account_id}/theme.
func (r *AccountResource) GetTheme(ctx context.Context, accountID string) (*models.AccountTheme, error) {
	accountID = resolveAccountID(accountID, r.accountID)

	path := "/accounts/" + url.PathEscape(accountID) + "/theme"
	return fetch[models.AccountTheme](ctx, r.http.NewRequest(http.MethodGet, path))
}

// DownloadLogo returns the account logo's raw image bytes. It requires client
// authentication; an empty accountID uses the default. A missing logo produces
// a 404 *errors.APIError.
// GET /accounts/{account_id}/logo.
func (r *AccountResource) DownloadLogo(ctx context.Context, accountID string) ([]byte, error) {
	accountID = resolveAccountID(accountID, r.accountID)
	return r.http.Download(ctx, "/accounts/"+url.PathEscape(accountID)+"/logo", nil)
}

// UploadLogo replaces the logo using an API key or user token.
// Use UploadLogoAndGet to retain the uploaded file's metadata.
// POST /accounts/{account_id}/logo.
func (r *AccountResource) UploadLogo(ctx context.Context, accountID string, fileContent []byte, fileName string) error {
	_, err := r.UploadLogoAndGet(ctx, accountID, fileContent, fileName)
	return err
}

// UploadLogoAndGet sends the multipart file using an API key or user
// token and returns the stored logo's type, version and modification time.
// POST /accounts/{account_id}/logo.
func (r *AccountResource) UploadLogoAndGet(ctx context.Context, accountID string, fileContent []byte, fileName string) (*models.AccountLogo, error) {
	accountID = resolveAccountID(accountID, r.accountID)
	path := "/accounts/" + url.PathEscape(accountID) + "/logo"
	var logo models.AccountLogo
	if _, err := r.http.UploadMultipart(ctx, path, fileName, fileContent, nil, "", &logo); err != nil {
		return nil, err
	}
	return &logo, nil
}

// DeleteLogo removes the account logo and discards the empty array. It
// requires client authentication; an empty accountID uses the default.
// DELETE /accounts/{account_id}/logo.
func (r *AccountResource) DeleteLogo(ctx context.Context, accountID string) error {
	accountID = resolveAccountID(accountID, r.accountID)
	path := "/accounts/" + url.PathEscape(accountID) + "/logo"
	_, err := r.http.NewRequest(http.MethodDelete, path).Execute(ctx, nil)
	return err
}

// Stats returns DocumentStatsRow payloads filtered by optional StatsParams. It
// requires client authentication; an empty accountID uses the default. Daily
// granularity requires a YYYY-MM Month.
// GET /accounts/{account_id}/stats.
func (r *AccountResource) Stats(ctx context.Context, accountID string, params *models.StatsParams) ([]models.DocumentStatsRow, error) {
	accountID = resolveAccountID(accountID, r.accountID)
	req := r.http.NewRequest(http.MethodGet, "/accounts/"+url.PathEscape(accountID)+"/stats")
	applyStatsParams(req, params)
	return fetchList[models.DocumentStatsRow](ctx, req)
}

// GetIdentity returns the workspace's legal identity, with null fields before
// the first save. Requires the owner's API key or user token. OAuth receives 403.
// GET /accounts/{account_id}/customer.
func (r *AccountResource) GetIdentity(ctx context.Context, accountID string) (*models.AccountIdentity, error) {
	accountID = resolveAccountID(accountID, r.accountID)
	return fetch[models.AccountIdentity](ctx, r.http.NewRequest(http.MethodGet, "/accounts/"+url.PathEscape(accountID)+"/customer"))
}

// UpdateIdentity creates or updates the legal identity and returns the saved
// profile. Requires the owner's API key or user token. OAuth receives 403.
// PUT /accounts/{account_id}/customer.
func (r *AccountResource) UpdateIdentity(ctx context.Context, accountID string, body *models.UpdateAccountIdentityRequest) (*models.AccountIdentity, error) {
	accountID = resolveAccountID(accountID, r.accountID)
	return fetch[models.AccountIdentity](ctx, r.http.NewRequest(http.MethodPut, "/accounts/"+url.PathEscape(accountID)+"/customer").WithBody(body))
}

func (r *AccountResource) retentionPath(accountID string) string {
	return "/accounts/" + url.PathEscape(resolveAccountID(accountID, r.accountID)) + "/document-retention"
}

// GetDocumentRetention returns the workspace retention period. It requires an
// owner's API key or user token and a plan with retention.
// GET /accounts/{account_id}/document-retention.
func (r *AccountResource) GetDocumentRetention(ctx context.Context, accountID string) (*models.DocumentRetentionSetting, error) {
	return fetch[models.DocumentRetentionSetting](ctx, r.http.NewRequest(http.MethodGet, r.retentionPath(accountID)))
}

// SetDocumentRetention applies the period to all eligible finished documents
// and returns the saved setting. A nil Period disables future hiding. Documents
// already hidden remain scheduled for erasure. Requires an owner's API key or
// user token and a plan with retention.
// PUT /accounts/{account_id}/document-retention.
func (r *AccountResource) SetDocumentRetention(ctx context.Context, accountID string, body *models.DocumentRetentionSetting) (*models.DocumentRetentionSetting, error) {
	return fetch[models.DocumentRetentionSetting](ctx, r.http.NewRequest(http.MethodPut, r.retentionPath(accountID)).WithBody(body))
}

// ListHiddenDocuments returns restorable documents, most recently hidden first.
// Only Page and PerPage apply (default 20, maximum 100). Requires an owner's
// API key or user token on any plan.
// GET /accounts/{account_id}/document-retention/hidden.
func (r *AccountResource) ListHiddenDocuments(ctx context.Context, accountID string, params *models.ListParams) (*models.PaginatedResult[models.HiddenDocument], error) {
	req := r.http.NewRequest(http.MethodGet, r.retentionPath(accountID)+"/hidden")
	if params != nil {
		applyPagination(req, params.Page, params.PerPage)
	}
	return fetchPage[models.HiddenDocument](ctx, req)
}

// RestoreHiddenDocument restores a retention-hidden document to its team and
// exempts it from future hiding. Returns its retention state or 410 once erasure
// starts. Requires an owner's API key or user token on any plan.
// PUT /accounts/{account_id}/document-retention/hidden/{document_id}/restore.
func (r *AccountResource) RestoreHiddenDocument(ctx context.Context, accountID, documentID string) (*models.DocumentRetention, error) {
	path := r.retentionPath(accountID) + "/hidden/" + url.PathEscape(documentID) + "/restore"
	return fetch[models.DocumentRetention](ctx, r.http.NewRequest(http.MethodPut, path))
}
