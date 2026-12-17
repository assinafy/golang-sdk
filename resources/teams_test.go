package resources

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/assinafy/golang-sdk/v2/internal"
	"github.com/assinafy/golang-sdk/v2/models"
)

func TestTeamOperations(t *testing.T) {
	ctx := t.Context()
	const base = "/accounts/a%2F1/teams"
	const teamPath = base + "/t%2F1"
	const memberPath = "/accounts/a%2F1/members/u%2F1/credentials"
	const teamJSON = `{"id":"t/1","name":"Legal","visibility":"sender","member_ids":["u/1"],"created_at":"2026-01-01","updated_at":"2026-02-01"}`
	response := `{"status":200,"data":{"resource":"team",` + teamJSON[1:] + `}`
	const reachJSON = `{"status":200,"data":{"api_key":false,"oauth_grants":[{"id":"grant","client":null,"workspace_wide":true}]}}`
	team := models.Team{ID: "t/1", Name: "Legal", Visibility: "sender", MemberIDs: []string{"u/1"}, CreatedAt: "2026-01-01", UpdatedAt: "2026-02-01"}
	single := team
	single.Resource = "team"
	reach := &models.TeamCredentialReach{OAuthGrants: []models.TeamOAuthGrant{{ID: "grant", WorkspaceWide: true}}}
	runWireCases(t, []wireCase{
		{name: "list", method: http.MethodGet, path: base, authenticated: true,
			response: `{"status":200,"data":[` + teamJSON + `]}`, want: []models.Team{team},
			call: func(h *internal.HTTPClient) (any, error) { return NewTeamResource(h, "a/1").List(ctx, "") }},
		{name: "create", method: http.MethodPost, path: base, authenticated: true,
			jsonBody: map[string]string{"name": "Legal", "visibility": "sender"}, response: response, want: &single,
			call: func(h *internal.HTTPClient) (any, error) {
				return NewTeamResource(h, "default").Create(ctx, "a/1", &models.CreateTeamRequest{Name: "Legal", Visibility: "sender"})
			}},
		{name: "update", method: http.MethodPut, path: teamPath, authenticated: true,
			jsonBody: map[string]string{"visibility": "sender"}, response: response, want: &single,
			call: func(h *internal.HTTPClient) (any, error) {
				return NewTeamResource(h, "a/1").Update(ctx, "", "t/1", &models.UpdateTeamRequest{Visibility: new("sender")})
			}},
		{name: "move to workspace", method: http.MethodPut, path: teamPath + "/move", authenticated: true,
			jsonBody: map[string]any{"team_id": nil}, response: `{"status":200,"data":{"documents":3,"envelopes":1,"templates":2}}`, want: &models.TeamMoveResult{Documents: 3, Envelopes: 1, Templates: 2},
			call: func(h *internal.HTTPClient) (any, error) { return NewTeamResource(h, "a/1").Move(ctx, "", "t/1", nil) }},
		{name: "add members", method: http.MethodPost, path: teamPath + "/members", authenticated: true,
			jsonBody: map[string][]string{"user_ids": {"u/1"}}, response: `{"status":200,"data":{"team":` + teamJSON + `,"credentials":[{"user_id":"u/1","api_key":true,"oauth_grants":[]}]}}`,
			want: &models.TeamMembersResult{Team: team, Credentials: []models.TeamCredentialReach{{UserID: "u/1", APIKey: true, OAuthGrants: []models.TeamOAuthGrant{}}}},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewTeamResource(h, "a/1").AddMembers(ctx, "", "t/1", []string{"u/1"})
			}},
		{name: "remove member", method: http.MethodDelete, path: teamPath + "/members/u%2F2", authenticated: true, response: response, want: &single,
			call: func(h *internal.HTTPClient) (any, error) {
				return NewTeamResource(h, "a/1").RemoveMember(ctx, "", "t/1", "u/2")
			}},
		{name: "get reach", method: http.MethodGet, path: memberPath, authenticated: true, response: reachJSON, want: reach,
			call: func(h *internal.HTTPClient) (any, error) {
				return NewTeamResource(h, "a/1").GetCredentialReach(ctx, "", "u/1")
			}},
		{name: "set reach", method: http.MethodPut, path: memberPath, authenticated: true, response: reachJSON, want: reach,
			jsonBody: map[string]any{"api_key": false, "oauth_grants": map[string]bool{"grant": true}},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewTeamResource(h, "a/1").SetCredentialReach(ctx, "", "u/1", &models.SetTeamCredentialReachRequest{APIKey: new(false), OAuthGrants: map[string]bool{"grant": true}})
			}},
		{name: "file document", method: http.MethodPut, path: "/documents/d%2F1/team", authenticated: true, jsonBody: map[string]string{"team_id": "t/1"},
			response: `{"status":200,"data":{"id":"d/1","team_id":"t/1"}}`, want: &models.Document{ID: "d/1", TeamID: new("t/1")},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewDocumentResource(h, "").SetTeam(ctx, "d/1", new("t/1"))
			}},
		{name: "unfile envelope", method: http.MethodPut, path: "/accounts/a%2F1/envelopes/e%2F1/team", authenticated: true, jsonBody: map[string]any{"team_id": nil},
			response: `{"status":200,"data":{"id":"e/1","team_id":null}}`, want: &models.DocumentEnvelope{ID: "e/1"},
			call: func(h *internal.HTTPClient) (any, error) {
				return NewEnvelopeResource(h, "a/1").SetTeam(ctx, "", "e/1", nil)
			}},
	})
	for _, tc := range []struct {
		name        string
		destination *string
		query       url.Values
	}{
		{"refuse nonempty", nil, nil},
		{"move to workspace", new(""), url.Values{"team_id": {""}}},
		{"transfer", new("t/2"), url.Values{"team_id": {"t/2"}}},
	} {
		runWireCases(t, []wireCase{{name: "delete " + tc.name, method: http.MethodDelete, path: teamPath, authenticated: true, query: tc.query, response: `{"status":200,"data":{"deleted":true}}`, want: true,
			call: func(h *internal.HTTPClient) (any, error) {
				return NewTeamResource(h, "a/1").Delete(ctx, "", "t/1", tc.destination)
			}}})
	}
}
