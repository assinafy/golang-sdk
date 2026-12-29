package resources

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

// TemplateResource exposes authenticated workspace template operations. Its
// methods follow the package-level account-selection and error contract.
type TemplateResource struct {
	http      *internal.HTTPClient
	accountID string
}

// NewTemplateResource constructs a TemplateResource.
func NewTemplateResource(httpClient *internal.HTTPClient, accountID string) *TemplateResource {
	return &TemplateResource{http: httpClient, accountID: accountID}
}

// List returns Template payloads and X-Pagination metadata using search, page,
// per-page, and any populated shared status, sort, and tag filters. Set Expand to
// default_document_tags to include each template's default tags. It requires
// client authentication; an empty accountID uses the configured default.
// GET /accounts/{account_id}/templates.
func (r *TemplateResource) List(ctx context.Context, accountID string, params *models.ListParams) (*models.PaginatedResult[models.Template], error) {
	accountID = resolveAccountID(accountID, r.accountID)

	req := r.http.NewRequest(http.MethodGet, "/accounts/"+url.PathEscape(accountID)+"/templates")
	applyListParams(req, params)
	if params != nil {
		req.WithQuery("status", params.Status).WithQuery("expand", params.Expand)
		if len(params.Tags) > 0 {
			req.WithQuery("tags", strings.Join(params.Tags, ","))
		}
	}

	return fetchPage[models.Template](ctx, req)
}

// Get returns the authenticated Template detail payload, including roles, pages,
// and default document tags when supplied by the API. An empty accountID uses
// the configured default.
// GET /accounts/{account_id}/templates/{template_id}.
func (r *TemplateResource) Get(ctx context.Context, accountID, templateID string) (*models.Template, error) {
	accountID = resolveAccountID(accountID, r.accountID)

	return fetch[models.Template](ctx, r.http.NewRequest(http.MethodGet, templatePath(accountID, templateID)))
}

// SetTeam returns the updated template. Owners may pass nil for workspace
// visibility. Creators can file it in a team they belong to. OAuth requires
// templates:write. Only future documents inherit the new team.
// PUT /accounts/{account_id}/templates/{template_id}/team.
func (r *TemplateResource) SetTeam(ctx context.Context, accountID, templateID string, teamID *string) (*models.Template, error) {
	accountID = resolveAccountID(accountID, r.accountID)
	path := templatePath(accountID, templateID) + "/team"
	return fetch[models.Template](ctx, r.http.NewRequest(http.MethodPut, path).WithBody(map[string]*string{"team_id": teamID}))
}

func templatePath(accountID, templateID string) string {
	return "/accounts/" + url.PathEscape(accountID) + "/templates/" + url.PathEscape(templateID)
}
