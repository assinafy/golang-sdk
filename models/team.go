package models

// Team controls who sees a workspace's documents, envelopes and templates.
type Team struct {
	// Resource identifies the API resource in single-resource responses.
	Resource string `json:"resource,omitempty"`
	// ID identifies the team in membership and filing operations.
	ID string `json:"id"`
	// Name is the team's display name.
	Name string `json:"name"`
	// Visibility is team (members) or sender (sender only). Owners see both.
	Visibility string `json:"visibility"`
	// MemberIDs contains workspace user IDs.
	MemberIDs []string `json:"member_ids"`
	// CreatedAt records team creation.
	CreatedAt Timestamp `json:"created_at"`
	// UpdatedAt records the last change.
	UpdatedAt Timestamp `json:"updated_at"`
}

// CreateTeamRequest names a team and optionally limits visibility to the sender.
type CreateTeamRequest struct {
	// Name is required and limited to 64 characters.
	Name string `json:"name"`
	// Visibility accepts team or sender.
	Visibility string `json:"visibility,omitempty"`
	// IdempotencyKey is an optional case-sensitive header, unique per intended
	// creation. Repeating it returns what the first request created. The API
	// ignores it for an OAuth token without the matching read scope.
	IdempotencyKey string `json:"-"`
}

// UpdateTeamRequest changes only the supplied team settings.
type UpdateTeamRequest struct {
	// Name replaces the display name (up to 64 characters).
	Name *string `json:"name,omitempty"`
	// Visibility accepts team or sender.
	Visibility *string `json:"visibility,omitempty"`
}

// TeamMoveResult counts the resources transferred by Teams.Move.
type TeamMoveResult struct {
	// Templates counts moved templates.
	Templates int `json:"templates"`
	// Documents counts moved documents.
	Documents int `json:"documents"`
	// Envelopes counts moved envelopes.
	Envelopes int `json:"envelopes"`
}

// TeamMembersResult describes the team after adding members.
type TeamMembersResult struct {
	// Team includes the updated membership.
	Team Team `json:"team"`
	// Credentials lists visibility for each added member. OAuth callers receive [].
	Credentials []TeamCredentialReach `json:"credentials"`
}

// TeamCredentialReach reports workspace-wide visibility for existing credentials.
type TeamCredentialReach struct {
	// UserID identifies the member in Teams.AddMembers responses.
	UserID string `json:"user_id,omitempty"`
	// APIKey is true when the member's key can see every team.
	APIKey bool `json:"api_key"`
	// OAuthGrants lists active integration grants for this workspace.
	OAuthGrants []TeamOAuthGrant `json:"oauth_grants"`
}

// TeamOAuthGrant describes the teams visible to a connected application.
type TeamOAuthGrant struct {
	// ID identifies the grant when setting visibility.
	ID string `json:"id"`
	// Client is the nullable application name.
	Client *string `json:"client"`
	// WorkspaceWide is true when the grant can see every team.
	WorkspaceWide bool `json:"workspace_wide"`
}

// SetTeamCredentialReachRequest changes visibility for existing credentials.
// True grants access to every team. False follows the member's visibility.
type SetTeamCredentialReachRequest struct {
	// APIKey changes the member's key visibility when supplied.
	APIKey *bool `json:"api_key,omitempty"`
	// OAuthGrants maps grant IDs to their desired visibility.
	OAuthGrants map[string]bool `json:"oauth_grants,omitempty"`
}
