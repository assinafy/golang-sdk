package resources

import (
	"context"
	"net/http"

	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

// UserResource exposes current-user endpoints that require client authentication
// by API key or bearer token. Its methods follow the package-level error contract.
type UserResource struct {
	http *internal.HTTPClient
}

// NewUserResource constructs a UserResource.
func NewUserResource(httpClient *internal.HTTPClient) *UserResource {
	return &UserResource{http: httpClient}
}

// GetSelf returns the authenticated user's User profile payload.
// GET /users/self.
func (r *UserResource) GetSelf(ctx context.Context) (*models.User, error) {
	profile, err := r.GetSelfWithAccounts(ctx)
	if err != nil {
		return nil, err
	}
	return &profile.User, nil
}

// GetSelfWithAccounts returns the current user and their workspaces using
// an API key or user token. A bare profile has no workspace list.
// GET /users/self.
func (r *UserResource) GetSelfWithAccounts(ctx context.Context) (*models.UserWithAccounts, error) {
	var result struct {
		models.User                  // Some responses contain the profile directly.
		Profile     *models.User     `json:"user"`
		Accounts    []models.Account `json:"accounts"`
	}
	if _, err := r.http.NewRequest(http.MethodGet, "/users/self").Execute(ctx, &result); err != nil {
		return nil, err
	}
	if result.Profile != nil {
		result.User = *result.Profile
	}
	return &models.UserWithAccounts{User: result.User, Accounts: result.Accounts}, nil
}

// Stats returns DocumentStatsRow payloads summed across the authenticated user's
// current accounts and filtered by optional StatsParams. Daily
// granularity requires a YYYY-MM Month.
// GET /users/self/stats.
func (r *UserResource) Stats(ctx context.Context, params *models.StatsParams) ([]models.DocumentStatsRow, error) {
	req := r.http.NewRequest(http.MethodGet, "/users/self/stats")
	applyStatsParams(req, params)
	return fetchList[models.DocumentStatsRow](ctx, req)
}

// GetNotificationPreferences returns all NotificationPreferences for the
// authenticated user.
// GET /users/self/notification-preferences.
func (r *UserResource) GetNotificationPreferences(ctx context.Context) (models.NotificationPreferences, error) {
	var out models.NotificationPreferences
	if _, err := r.http.NewRequest(http.MethodGet, "/users/self/notification-preferences").Execute(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateNotificationPreferences sends the supplied preference map, merges those
// keys into the authenticated user's settings, and returns the complete
// NotificationPreferences payload. Omitted keys are unchanged.
// PUT /users/self/notification-preferences.
func (r *UserResource) UpdateNotificationPreferences(ctx context.Context, changes models.NotificationPreferences) (models.NotificationPreferences, error) {
	var out models.NotificationPreferences
	if _, err := r.http.NewRequest(http.MethodPut, "/users/self/notification-preferences").WithBody(changes).Execute(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// GetPushPreferences returns the authenticated user's phone push preferences,
// independently of email preferences. It uses API-key or user-token
// authentication; third-party OAuth applications receive 403.
// GET /users/self/push-preferences.
func (r *UserResource) GetPushPreferences(ctx context.Context) (models.PushPreferences, error) {
	var out models.PushPreferences
	if _, err := r.http.NewRequest(http.MethodGet, "/users/self/push-preferences").Execute(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// UpdatePushPreferences merges supplied phone push preferences and returns the
// complete map. False stops that alert across all of the user's workspaces;
// email settings stay unchanged. It uses API-key or user-token authentication;
// third-party OAuth applications receive 403. Empty maps or unknown codes are 400.
// PUT /users/self/push-preferences.
func (r *UserResource) UpdatePushPreferences(ctx context.Context, changes models.PushPreferences) (models.PushPreferences, error) {
	var out models.PushPreferences
	if _, err := r.http.NewRequest(http.MethodPut, "/users/self/push-preferences").WithBody(changes).Execute(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}
