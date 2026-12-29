package resources

import (
	"context"
	"net/http"
	"net/url"

	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

// TeamResource manages workspace teams and membership. An empty accountID uses
// the client's default workspace. Only owners can change teams and membership.
type TeamResource struct {
	http      *internal.HTTPClient
	accountID string
}

// NewTeamResource binds team operations to a client and default workspace.
func NewTeamResource(httpClient *internal.HTTPClient, accountID string) *TeamResource {
	return &TeamResource{http: httpClient, accountID: accountID}
}

func (r *TeamResource) path(accountID string) string {
	return "/accounts/" + url.PathEscape(resolveAccountID(accountID, r.accountID)) + "/teams"
}

// List returns workspace teams by name using client authentication (OAuth teams:read).
// GET /accounts/{account_id}/teams.
func (r *TeamResource) List(ctx context.Context, accountID string) ([]models.Team, error) {
	return fetchList[models.Team](ctx, r.http.NewRequest(http.MethodGet, r.path(accountID)))
}

// Create returns the new team. Requires owner authentication (OAuth teams:write).
// Reuse CreateTeamRequest.IdempotencyKey after a lost response to get what the
// first request created.
// POST /accounts/{account_id}/teams.
func (r *TeamResource) Create(ctx context.Context, accountID string, body *models.CreateTeamRequest) (*models.Team, error) {
	req := r.http.NewRequest(http.MethodPost, r.path(accountID)).WithBody(body)
	if body != nil {
		withIdempotencyKey(req, body.IdempotencyKey)
	}
	return fetch[models.Team](ctx, req)
}

// Update returns the edited team. Requires owner authentication (OAuth teams:write).
// PUT /accounts/{account_id}/teams/{team_id}.
func (r *TeamResource) Update(ctx context.Context, accountID, teamID string, body *models.UpdateTeamRequest) (*models.Team, error) {
	path := r.path(accountID) + "/" + url.PathEscape(teamID)
	return fetch[models.Team](ctx, r.http.NewRequest(http.MethodPut, path).WithBody(body))
}

// Delete returns whether the team was deleted. Requires owner authentication
// (OAuth teams:write). A nil destination refuses deletion of a nonempty team.
// A pointer to "" makes its contents visible to the entire workspace.
// DELETE /accounts/{account_id}/teams/{team_id}.
func (r *TeamResource) Delete(ctx context.Context, accountID, teamID string, destination *string) (bool, error) {
	req := r.http.NewRequest(http.MethodDelete, r.path(accountID)+"/"+url.PathEscape(teamID))
	if destination != nil {
		req.WithQueryValue("team_id", *destination)
	}
	var result struct {
		Deleted bool `json:"deleted"`
	}
	_, err := req.Execute(ctx, &result)
	return result.Deleted, err
}

// Move transfers all documents, envelopes and templates and returns their counts.
// Requires owner authentication (OAuth teams:write). A nil destination makes
// the contents visible to the whole workspace. Scheduled sends keep their time.
// PUT /accounts/{account_id}/teams/{team_id}/move.
func (r *TeamResource) Move(ctx context.Context, accountID, teamID string, destination *string) (*models.TeamMoveResult, error) {
	path := r.path(accountID) + "/" + url.PathEscape(teamID) + "/move"
	return fetch[models.TeamMoveResult](ctx, r.http.NewRequest(http.MethodPut, path).WithBody(map[string]*string{"team_id": destination}))
}

// AddMembers returns the updated team and member visibility settings.
// Requires owner authentication (OAuth teams:write). OAuth receives no settings.
// POST /accounts/{account_id}/teams/{team_id}/members.
func (r *TeamResource) AddMembers(ctx context.Context, accountID, teamID string, userIDs []string) (*models.TeamMembersResult, error) {
	path := r.path(accountID) + "/" + url.PathEscape(teamID) + "/members"
	return fetch[models.TeamMembersResult](ctx, r.http.NewRequest(http.MethodPost, path).WithBody(map[string][]string{"user_ids": nonNil(userIDs)}))
}

// RemoveMember returns the updated team. Requires owner authentication (OAuth teams:write).
// DELETE /accounts/{account_id}/teams/{team_id}/members/{user_id}.
func (r *TeamResource) RemoveMember(ctx context.Context, accountID, teamID, userID string) (*models.Team, error) {
	path := r.path(accountID) + "/" + url.PathEscape(teamID) + "/members/" + url.PathEscape(userID)
	return fetch[models.Team](ctx, r.http.NewRequest(http.MethodDelete, path))
}

func (r *TeamResource) memberPath(accountID, userID string) string {
	return "/accounts/" + url.PathEscape(resolveAccountID(accountID, r.accountID)) + "/members/" + url.PathEscape(userID) + "/credentials"
}

// GetCredentialReach returns a member's team visibility settings. Requires an
// owner's API key or user token. OAuth applications receive 403.
// GET /accounts/{account_id}/members/{user_id}/credentials.
func (r *TeamResource) GetCredentialReach(ctx context.Context, accountID, userID string) (*models.TeamCredentialReach, error) {
	return fetch[models.TeamCredentialReach](ctx, r.http.NewRequest(http.MethodGet, r.memberPath(accountID, userID)))
}

// SetCredentialReach returns the updated visibility of existing credentials.
// Requires an owner's API key or user token. OAuth applications receive 403.
// PUT /accounts/{account_id}/members/{user_id}/credentials.
func (r *TeamResource) SetCredentialReach(ctx context.Context, accountID, userID string, body *models.SetTeamCredentialReachRequest) (*models.TeamCredentialReach, error) {
	return fetch[models.TeamCredentialReach](ctx, r.http.NewRequest(http.MethodPut, r.memberPath(accountID, userID)).WithBody(body))
}
