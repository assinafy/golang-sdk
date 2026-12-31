// Package oauth implements the Assinafy OAuth 2.1 authorization-code flow with
// mandatory PKCE, for applications that act in other people's workspaces with
// those people's permission.
//
// Use it when you build a product that many Assinafy
// customers connect to their own workspace: the user approves your application
// once and you receive a token limited to the scopes they approved and to the
// single workspace they chose. To automate your own workspace, keep using
// ClientOptions.APIKey and ignore this package.
//
// The flow has four steps. Step two happens in the user's browser; every other
// step runs on your server:
//
//  1. Create a PKCE pair and a state value, store both in the user's session,
//     and build the authorization URL.
//  2. Send the browser to that URL. The user signs in, picks one workspace, and
//     approves the application.
//  3. The browser returns to your redirect URI with a one-time code. Validate
//     the callback and exchange the code for a token.
//  4. Call the API with that token, refreshing it as it expires.
//
// A complete server-side integration:
//
//	cfg := &oauth.Config{
//	    ClientID:     os.Getenv("ASSINAFY_CLIENT_ID"),
//	    ClientSecret: os.Getenv("ASSINAFY_CLIENT_SECRET"),
//	    RedirectURI:  "https://myapp.example/oauth/callback",
//	    Scopes:       []string{oauth.ScopeDocumentsRead, oauth.ScopeOfflineAccess},
//	}
//
//	// Step 1: start the connection.
//	pkce, err := oauth.NewPKCE()
//	if err != nil { return err }
//	state, err := oauth.NewState()
//	if err != nil { return err }
//	// Persist pkce.Verifier and state in the user's session, then:
//	authURL, err := cfg.AuthorizationURL(oauth.AuthorizationRequest{
//	    State:         state,
//	    CodeChallenge: pkce.Challenge,
//	})
//	if err != nil { return err }
//
//	// Step 3: the browser comes back to the redirect URI.
//	code, err := cfg.ParseCallback(r.URL, state)
//	if err != nil { return err }
//	token, err := cfg.Exchange(ctx, code, pkce.Verifier)
//	if err != nil { return err }
//	if err := saveTokenToDatabase(token); err != nil { return err }
//
//	// Step 4: call the API with an auto-refreshing token source.
//	source := oauth.NewTokenSource(cfg, token, saveTokenToDatabase)
//	client, err := assinafy.NewClient(assinafy.ClientOptions{TokenSource: source})
//	if err != nil { return err }
//
// Token and revocation responses are plain OAuth JSON objects, not the
// {status, message, data} envelope the rest of the API uses, so this package
// speaks to those endpoints directly rather than through the SDK's HTTP client.
// OAuth response failures are returned as *Error carrying the RFC 6749 error
// code. Transport failures wrap *errors.NetworkError; inspect refresh failures
// for ErrRefreshIndeterminate before considering any further token request.
package oauth

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	sdkerrors "github.com/assinafy/golang-sdk/v2/errors"
	"github.com/assinafy/golang-sdk/v2/internal"
)

// Default endpoints for the Assinafy production environment. The authorization
// page lives on the authorization server; every endpoint your code calls lives
// on the API host.
const (
	// DefaultIssuer is the authorization server that owns the browser-facing flow.
	DefaultIssuer = "https://auth.assinafy.com.br"
	// DefaultResource is the RFC 8707 resource indicator naming the API a token is for.
	DefaultResource = "https://api.assinafy.com.br"
)

// Scopes an application can request. Request the minimum your product needs:
// the user reads every one of them before deciding.
const (
	// ScopeDocumentsRead reads documents, their pages, tags, signers, assignments and activity.
	ScopeDocumentsRead = "documents:read"
	// ScopeDocumentsWrite creates, updates and deletes documents and manages their
	// signers and assignments. It can spend the workspace's notification credits,
	// because sending a document for signature notifies its signers.
	ScopeDocumentsWrite = "documents:write"
	// ScopeTemplatesRead reads reusable document templates, their pages, roles, fields and tags.
	ScopeTemplatesRead = "templates:read"
	// ScopeTemplatesWrite creates, updates and deletes templates and their contents.
	ScopeTemplatesWrite = "templates:write"
	// ScopeTeamsRead lists workspace teams.
	ScopeTeamsRead = "teams:read"
	// ScopeTeamsWrite manages teams and membership for workspace owners.
	ScopeTeamsWrite = "teams:write"
	// ScopeAccountRead reads the workspace's profile, theme and logo.
	ScopeAccountRead = "account:read"
	// ScopeWebhooksWrite manages workspace webhook endpoints and delivery retries.
	// A new signing secret is returned when creating a signed endpoint, enabling
	// signing or rotating its secret; OAuth tokens cannot read an existing secret.
	ScopeWebhooksWrite = "webhooks:write"
	// ScopeOpenID identifies the authenticated user and enables Config.UserInfo.
	ScopeOpenID = "openid"
	// ScopeProfile includes the user's name in the id_token and userinfo claims.
	ScopeProfile = "profile"
	// ScopeEmail includes the user's email and its verification status in those claims.
	ScopeEmail = "email"
	// ScopeOfflineAccess requests a refresh token, so the application keeps working
	// after the user's session expires. Without it, Token.RefreshToken is empty and
	// the user must approve the application again once the access token expires.
	ScopeOfflineAccess = "offline_access"
)

// ChallengeMethod is the only PKCE code-challenge method Assinafy accepts.
const ChallengeMethod = "S256"

// TokenTypeAccessToken is the RFC 8693 access-token type identifier used by
// Config.ExchangeToken and Token.IssuedTokenType.
const TokenTypeAccessToken = "urn:ietf:params:oauth:token-type:access_token" // #nosec G101 -- Public RFC 8693 token-type identifier.

// OAuth error codes returned by the authorization server and UserInfo.
// Use Error.Code to identify them.
const (
	// ErrCodeAccessDenied means the user declined the approval screen.
	ErrCodeAccessDenied = "access_denied"
	// ErrCodeInvalidClient means the client_id is unknown or disabled, or client
	// authentication failed. The description never reveals which.
	ErrCodeInvalidClient = "invalid_client"
	// ErrCodeInvalidGrant means the code or refresh token was expired, already
	// used, issued to another client, or paired with the wrong code_verifier or
	// redirect_uri. On a refresh it also means the user reconnected with
	// different permissions.
	ErrCodeInvalidGrant = "invalid_grant"
	// ErrCodeInvalidRequest means a PKCE or protocol parameter was missing or malformed.
	ErrCodeInvalidRequest = "invalid_request"
	// ErrCodeInvalidScope means a scope the application is not registered for, or none.
	ErrCodeInvalidScope = "invalid_scope"
	// ErrCodeInsufficientScope means the token lacks a required scope, such as openid for UserInfo.
	ErrCodeInsufficientScope = "insufficient_scope"
	// ErrCodeInvalidTarget means the resource indicator is not one this server
	// issues tokens for, or disagrees with the authorized value.
	ErrCodeInvalidTarget = "invalid_target"
	// ErrCodeUnsupportedGrantType means the server does not support the requested grant.
	ErrCodeUnsupportedGrantType = "unsupported_grant_type"
	// ErrCodeUnsupportedResponseType means a response_type other than code.
	ErrCodeUnsupportedResponseType = "unsupported_response_type"
)

// Token type hints accepted by Config.Revoke.
const (
	// HintAccessToken tells the server the revoked value is an access token.
	HintAccessToken = "access_token"
	// HintRefreshToken tells the server the revoked value is a refresh token.
	HintRefreshToken = "refresh_token"
)

// expiryLeeway is how long before its stated expiry a token is treated as expired.
const expiryLeeway = 60 * time.Second

var (
	// ErrMissingClientID is returned when Config.ClientID is empty.
	ErrMissingClientID = errors.New("assinafy/oauth: ClientID is required")
	// ErrMissingRedirectURI is returned when Config.RedirectURI is empty.
	ErrMissingRedirectURI = errors.New("assinafy/oauth: RedirectURI is required")
	// ErrMissingState is returned when AuthorizationRequest.State is empty. A
	// fresh random state per connection attempt is the CSRF protection for the flow.
	ErrMissingState = errors.New("assinafy/oauth: State is required")
	// ErrMissingCodeChallenge is returned when AuthorizationRequest.CodeChallenge
	// is empty. PKCE is mandatory for every application, confidential ones included.
	ErrMissingCodeChallenge = errors.New("assinafy/oauth: CodeChallenge is required")
	// ErrStateMismatch is returned by Config.ParseCallback when the returned state
	// is not the one that was sent. The response is not yours; do not use it.
	ErrStateMismatch = errors.New("assinafy/oauth: callback state does not match")
	// ErrIssuerMismatch means a callback's iss or discovery document's issuer
	// is missing or does not match the requested authorization server.
	ErrIssuerMismatch = errors.New("assinafy/oauth: authorization server issuer does not match")
	// ErrResourceMismatch means a protected-resource discovery document's
	// resource is missing or does not match the requested API root.
	ErrResourceMismatch = errors.New("assinafy/oauth: protected resource does not match")
	// ErrNoCode is returned by Config.ParseCallback when the callback carries
	// neither an authorization code nor an error.
	ErrNoCode = errors.New("assinafy/oauth: callback carries no authorization code")
	// ErrNoRefreshToken is returned when a refresh is attempted without a refresh
	// token. Request ScopeOfflineAccess to receive one.
	ErrNoRefreshToken = errors.New("assinafy/oauth: no refresh token; request the offline_access scope")
	// ErrMissingToken is returned when a required token argument is empty.
	ErrMissingToken = errors.New("assinafy/oauth: token is required")
	// ErrInsecureEndpoint is returned when an OAuth request URL is not absolute
	// HTTPS or loopback HTTP, or contains embedded credentials.
	ErrInsecureEndpoint = errors.New("assinafy/oauth: endpoint must be an absolute HTTPS or loopback HTTP URL without credentials")
	// ErrRefreshIndeterminate is wrapped around a refresh failure whose outcome
	// is unknown: the request may have reached the server, which may have rotated
	// the refresh token and retired the one sent. Sending that token again could
	// end the connection, so never send it again: continue only with a different
	// refresh token saved since, and otherwise ask the user to connect again.
	// It is errors.ErrRefreshIndeterminate, so errors.IsRetryable reports false.
	ErrRefreshIndeterminate = sdkerrors.ErrRefreshIndeterminate
)

// Error is an OAuth error response. The authorization server answers a failed
// token, refresh or revocation request with a flat {error, error_description}
// object rather than the API's usual envelope.
type Error struct {
	// Code is the OAuth error code, such as invalid_grant or invalid_client. It is
	// empty when the response carries none, such as a rate-limit or gateway error.
	Code string `json:"error"`
	// Description is the server's human-readable explanation. It never reveals
	// whether a client_id or token exists.
	Description string `json:"error_description"`
	// StatusCode is the HTTP status that carried the error.
	StatusCode int `json:"-"`

	rateLimit sdkerrors.RateLimit
}

// RateLimit returns the quota the server reported with the error. On a 429,
// wait RetryAfter before another token request; never resend a refresh whose
// outcome is unknown (see ErrRefreshIndeterminate).
func (e *Error) RateLimit() sdkerrors.RateLimit {
	if e == nil {
		return sdkerrors.RateLimit{}
	}
	return e.rateLimit
}

// Error formats the OAuth error code, description and status.
func (e *Error) Error() string {
	code := cmp.Or(e.Code, "request failed")
	if e.Description == "" {
		return fmt.Sprintf("assinafy/oauth: %s (status %d)", code, e.StatusCode)
	}
	return fmt.Sprintf("assinafy/oauth: %s: %s (status %d)", code, e.Description, e.StatusCode)
}

// ErrorCode returns the OAuth error code carried by err, or "" when err is
// not an OAuth error. Use it to tell a user declining (ErrCodeAccessDenied)
// apart from a connection that must be re-established (ErrCodeInvalidGrant).
func ErrorCode(err error) string {
	var oauthErr *Error
	if errors.As(err, &oauthErr) && oauthErr != nil {
		return oauthErr.Code
	}
	return ""
}

// Endpoint holds the authorization server's URLs. The zero value resolves to
// the Assinafy production endpoints; DiscoverAuthorizationServer fills it from
// the server's own RFC 8414 metadata.
type Endpoint struct {
	// Issuer identifies the authorization server and is checked against the
	// callback's iss parameter.
	Issuer string
	// AuthorizationURL is the browser-facing approval page.
	AuthorizationURL string
	// TokenURL exchanges authorization codes and refresh tokens for access tokens.
	TokenURL string
	// RevocationURL revokes an access or refresh token.
	RevocationURL string
	// UserInfoURL returns OpenID Connect claims about the authorizing user.
	UserInfoURL string

	discovered bool
}

// ProductionEndpoint returns the Assinafy production OAuth endpoints. They are
// the defaults for a Config whose Endpoint is left zero.
func ProductionEndpoint() Endpoint {
	return Endpoint{
		Issuer:           DefaultIssuer,
		AuthorizationURL: DefaultIssuer + "/oauth/authorize",
		TokenURL:         DefaultResource + "/v1/oauth/token",
		RevocationURL:    DefaultResource + "/v1/oauth/revoke",
		UserInfoURL:      DefaultResource + "/v1/oauth/userinfo",
	}
}

// resolve fills empty fields on manually configured endpoints from production.
// Discovered endpoints retain empty fields so they cannot cross environments.
func (e Endpoint) resolve() Endpoint {
	if e.discovered {
		return e
	}
	defaults := ProductionEndpoint()
	e.Issuer = cmp.Or(e.Issuer, defaults.Issuer)
	e.AuthorizationURL = cmp.Or(e.AuthorizationURL, defaults.AuthorizationURL)
	e.TokenURL = cmp.Or(e.TokenURL, defaults.TokenURL)
	e.RevocationURL = cmp.Or(e.RevocationURL, defaults.RevocationURL)
	e.UserInfoURL = cmp.Or(e.UserInfoURL, defaults.UserInfoURL)
	return e
}

// Config describes one registered Assinafy application. Create the application
// in the Assinafy app under Settings, OAuth applications; it cannot be created
// through the API. A Config is safe for concurrent use once built.
type Config struct {
	// ClientID is the public identifier issued when the application was registered.
	ClientID string
	// ClientSecret authenticates a confidential application, whose code runs on a
	// server you control. Leave it empty for a public application, which
	// authenticates with PKCE alone and is never issued a secret. Never ship a
	// secret in mobile, browser or repository code.
	ClientSecret string
	// RedirectURI is where the browser returns after approval. It must be one of
	// the application's registered URIs, character for character: a trailing
	// slash makes it a different URI.
	RedirectURI string
	// Scopes are requested when Scopes is not set on the authorization request.
	// They must be within what the application is registered for.
	Scopes []string
	// Endpoint overrides individual OAuth URLs. The zero value uses production.
	// Request URLs must use HTTPS; plain HTTP is accepted only on loopback hosts.
	Endpoint Endpoint
	// Resource is the RFC 8707 resource indicator sent to the authorization and
	// token endpoints. An empty value sends DefaultResource; set it to "-" to
	// send no resource indicator at all.
	Resource string
	// HTTPClient performs the server-to-server calls. A nil value uses a client
	// with a 30-second timeout that requires TLS 1.2 or newer. Never give it a
	// transport that retries on its own: a retried refresh replays a retired
	// refresh token and ends the connection, and a code can be exchanged once.
	// Token, revocation, userinfo, and discovery requests never follow a redirect,
	// whatever its CheckRedirect says; a redirect is returned as an *Error. A refresh that
	// fails in any Transport other than an *http.Transport is treated as one
	// that may have reached the server.
	HTTPClient *http.Client
}

// ResourceIndicator returns the RFC 8707 resource value this Config sends, or
// "" when the indicator is suppressed.
func (c *Config) ResourceIndicator() string {
	switch c.Resource {
	case "":
		return DefaultResource
	case "-":
		return ""
	default:
		return c.Resource
	}
}

// defaultHTTPClient is shared by every Config without an HTTPClient, so token
// and discovery calls reuse its connections.
var defaultHTTPClient = sync.OnceValue(func() *http.Client {
	return &http.Client{Transport: internal.Transport(), Timeout: 30 * time.Second}
})

func (c *Config) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return defaultHTTPClient()
}

// AuthorizationRequest carries the per-attempt values for one authorization URL.
// Create a fresh State and PKCE pair for every attempt and keep both in the
// user's session: the callback and the code exchange need them.
type AuthorizationRequest struct {
	// State is the required random per-attempt value echoed back on the callback.
	State string
	// CodeChallenge is the required S256 challenge from NewPKCE.
	CodeChallenge string
	// Scopes overrides Config.Scopes for this attempt. Ask for less than the
	// application is registered for when a user does not need every permission.
	Scopes []string
	// Nonce is an optional OpenID Connect value echoed in the id_token. Validate
	// it there when you request ScopeOpenID.
	Nonce string
}

// AuthorizationURL builds the URL to send the user's browser to. Use a full page
// navigation, a link or a redirect, never an AJAX call.
//
// If the client_id or redirect_uri is wrong the user is not sent back to you:
// the authorization server shows an error on its own page, because redirecting
// to an unverified address would be unsafe.
//
// GET /oauth/authorize (browser navigation on the authorization server).
func (c *Config) AuthorizationURL(req AuthorizationRequest) (string, error) {
	switch {
	case c.ClientID == "":
		return "", ErrMissingClientID
	case c.RedirectURI == "":
		return "", ErrMissingRedirectURI
	case req.State == "":
		return "", ErrMissingState
	case req.CodeChallenge == "":
		return "", ErrMissingCodeChallenge
	}

	scopes := req.Scopes
	if len(scopes) == 0 {
		scopes = c.Scopes
	}

	query := url.Values{}
	query.Set("response_type", "code")
	query.Set("client_id", c.ClientID)
	query.Set("redirect_uri", c.RedirectURI)
	query.Set("state", req.State)
	query.Set("code_challenge", req.CodeChallenge)
	query.Set("code_challenge_method", ChallengeMethod)
	if len(scopes) > 0 {
		query.Set("scope", strings.Join(scopes, " "))
	}
	if req.Nonce != "" {
		query.Set("nonce", req.Nonce)
	}
	if resource := c.ResourceIndicator(); resource != "" {
		query.Set("resource", resource)
	}

	authorizeURL, err := url.Parse(c.Endpoint.resolve().AuthorizationURL)
	if err != nil {
		return "", fmt.Errorf("assinafy/oauth: parse authorization URL: %w", err)
	}
	if !internal.IsHTTPSOrLoopbackURL(authorizeURL) {
		return "", fmt.Errorf("%w: %q", ErrInsecureEndpoint, redactQuery(authorizeURL))
	}
	authorizeURL.RawQuery = query.Encode()
	return authorizeURL.String(), nil
}

// ParseCallback validates the redirect back from the authorization server and
// returns the one-time authorization code.
//
// It checks, in order, that the state equals wantState, that the iss parameter
// names the configured authorization server, and that the server did not report
// an error. A declined approval returns an *Error whose Code is
// ErrCodeAccessDenied. Pass the request's URL directly:
//
//	code, err := cfg.ParseCallback(r.URL, sessionState)
//
// The code is single-use and expires 60 seconds after approval, so exchange it
// immediately.
func (c *Config) ParseCallback(callbackURL *url.URL, wantState string) (string, error) {
	if callbackURL == nil {
		return "", fmt.Errorf("%w: callback URL is nil", ErrNoCode)
	}
	query := callbackURL.Query()

	if wantState == "" || !constantTimeEqual(query.Get("state"), wantState) {
		return "", ErrStateMismatch
	}
	if query.Get("iss") != c.Endpoint.resolve().Issuer {
		return "", ErrIssuerMismatch
	}
	if code := query.Get("error"); code != "" {
		return "", &Error{
			Code:        code,
			Description: query.Get("error_description"),
			StatusCode:  http.StatusBadRequest,
		}
	}
	code := query.Get("code")
	if code == "" {
		return "", ErrNoCode
	}
	return code, nil
}

// Token is an OAuth token response. Persist every field: a refresh is only
// possible with RefreshToken, and Expiry tells a TokenSource when to renew.
type Token struct {
	// AccessToken authenticates API calls as Authorization: Bearer. A token sent
	// as X-Api-Key or in the query string is refused.
	AccessToken string `json:"access_token"`
	// IssuedTokenType identifies the token issued by an RFC 8693 exchange. It is
	// absent from authorization-code and refresh responses.
	IssuedTokenType string `json:"issued_token_type,omitempty"`
	// TokenType is always "Bearer".
	TokenType string `json:"token_type"`
	// ExpiresIn is the access token's lifetime in seconds, normally 3600.
	ExpiresIn int `json:"expires_in"`
	// RefreshToken renews the access token without the user. It is present only
	// when ScopeOfflineAccess was requested and approved, and every refresh
	// replaces it with a new one.
	RefreshToken string `json:"refresh_token,omitempty"`
	// Scope is what was actually granted, space-separated. Read it; the grant can
	// be narrower than the scopes requested. ScopeOfflineAccess is a
	// request-time signal, so it never appears here.
	Scope string `json:"scope"`
	// IDToken is a signed OpenID Connect assertion (RS256), present only when
	// ScopeOpenID was granted. Validate it with an OpenID Connect library against
	// the issuer's JWKS before trusting its claims.
	IDToken string `json:"id_token,omitempty"`
	// Expiry is when AccessToken stops working, computed from ExpiresIn when the
	// token was issued. A zero value means the lifetime is unknown.
	Expiry time.Time `json:"expiry,omitzero"`
}

// Valid reports whether the token has an access token that is not within a
// minute of expiring. A zero Expiry is treated as valid, since the lifetime is
// then unknown.
func (t *Token) Valid() bool {
	if t == nil || t.AccessToken == "" {
		return false
	}
	return t.Expiry.IsZero() || time.Now().Add(expiryLeeway).Before(t.Expiry)
}

// Scopes splits Scope into the individual permissions that were granted.
func (t *Token) Scopes() []string {
	if t == nil || strings.TrimSpace(t.Scope) == "" {
		return nil
	}
	return strings.Fields(t.Scope)
}

// HasScope reports whether the granted scopes include scope.
func (t *Token) HasScope(scope string) bool {
	return slices.Contains(t.Scopes(), scope)
}

// Exchange trades a one-time authorization code for a token. Call it from your
// server, with the code verifier stored alongside the state in step 1.
//
// The code expires 60 seconds after approval and can be used once; a stale,
// replayed or mismatched code returns an *Error whose Code is ErrCodeInvalidGrant.
//
// POST /v1/oauth/token.
func (c *Config) Exchange(ctx context.Context, code, codeVerifier string) (*Token, error) {
	if code == "" {
		return nil, fmt.Errorf("%w: authorization code is empty", ErrNoCode)
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("code_verifier", codeVerifier)
	if c.RedirectURI != "" {
		form.Set("redirect_uri", c.RedirectURI)
	}
	return c.token(ctx, form)
}

// ExchangeToken trades a front-end resource's access token for an API access
// token. Assinafy restricts this RFC 8693 grant to provisioned confidential
// internal-service clients; ordinary marketplace applications receive
// invalid_client and must use Exchange instead.
//
// subjectToken must be a live original token for a resource other than this
// API. scopes optionally narrows its permissions. Resource must identify this
// API, as the Config default does. The response includes IssuedTokenType and
// never includes a refresh token; its lifetime is bounded by the subject token.
//
// POST /v1/oauth/token.
func (c *Config) ExchangeToken(ctx context.Context, subjectToken string, scopes []string) (*Token, error) {
	if subjectToken == "" {
		return nil, ErrMissingToken
	}
	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:token-exchange")
	form.Set("subject_token", subjectToken)
	form.Set("subject_token_type", TokenTypeAccessToken)
	if len(scopes) > 0 {
		form.Set("scope", strings.Join(scopes, " "))
	}
	return c.token(ctx, form)
}

// Refresh exchanges a refresh token for a new access token and a new refresh
// token, and retires the one it was given.
//
// Save the returned RefreshToken before doing anything else with the response,
// and refresh one connection at a time. A reused refresh token cannot be told
// apart from a stolen one being replayed, so the server ends the whole
// connection and the user must approve the application again. A refresh token
// is valid for 30 days, and every refresh returns a new one with a fresh 30
// days, so a connection expires only after 30 days without a refresh.
//
// A failure after the request may have reached the server wraps
// ErrRefreshIndeterminate: a timeout or dropped connection, a 3xx or 5xx
// answer, or a success response that cannot be read or carries no new refresh
// token. The token sent may have been rotated and retired, so never send it
// again: re-read the token you saved and continue only if it is a different one,
// saved since; otherwise ask the user to connect again. A 4xx answer, such as
// ErrCodeInvalidGrant, is returned as an *Error, and a failure before anything
// was sent, such as a DNS, connection or TLS handshake error, as it occurred.
//
// POST /v1/oauth/token.
func (c *Config) Refresh(ctx context.Context, refreshToken string) (*Token, error) {
	if refreshToken == "" {
		return nil, ErrNoRefreshToken
	}
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refreshToken)

	token, err := c.token(ctx, form)
	var unsettled *unsettledError
	var answer *Error
	switch {
	// Only a 4xx says the server refused the refresh. A 3xx or 5xx, including a
	// gateway timeout, can follow a rotation the server already made.
	case errors.As(err, &unsettled),
		errors.As(err, &answer) && (answer.StatusCode < http.StatusBadRequest || answer.StatusCode >= http.StatusInternalServerError):
		return nil, fmt.Errorf("%w: %w", ErrRefreshIndeterminate, err)
	case err != nil:
		return nil, err
	case strings.TrimSpace(token.RefreshToken) == "" || token.RefreshToken == refreshToken:
		// Every refresh rotates the token, so the one sent may be retired and
		// must not be carried forward.
		return nil, fmt.Errorf("%w: the response carries no new refresh token", ErrRefreshIndeterminate)
	}
	return token, nil
}

func (c *Config) token(ctx context.Context, form url.Values) (*Token, error) {
	if c.ClientID == "" {
		return nil, ErrMissingClientID
	}
	form.Set("client_id", c.ClientID)
	if c.ClientSecret != "" {
		form.Set("client_secret", c.ClientSecret)
	}
	if resource := c.ResourceIndicator(); resource != "" {
		form.Set("resource", resource)
	}

	issuedAt := time.Now()
	var token Token
	if err := c.postForm(ctx, c.Endpoint.resolve().TokenURL, form, &token); err != nil {
		return nil, err
	}
	if strings.TrimSpace(token.AccessToken) == "" || !strings.EqualFold(token.TokenType, "Bearer") {
		return nil, &unsettledError{fmt.Errorf("%w: the token response requires an access_token and Bearer token_type", ErrMissingToken)}
	}
	if token.ExpiresIn > 0 {
		token.Expiry = issuedAt.Add(time.Duration(token.ExpiresIn) * time.Second)
	}
	return &token, nil
}

// Revoke revokes an access or refresh token, which disconnects the user from
// the application. Call it, and then delete the stored token, when a user
// disconnects in your product; revoking a refresh token also ends its access
// tokens.
//
// hint is optional and may be HintAccessToken or HintRefreshToken. Every token
// outcome answers 200, including an unknown, malformed or already-revoked
// token, so the endpoint can never be used to probe whether a token exists.
// Only failed client authentication returns an *Error.
// The authenticating ClientID must own the token. An internal-service client
// cannot revoke an RFC 8693 token it exchanged: that token belongs to the
// original front-end client, and revocation returns 200 without changing it.
//
// POST /v1/oauth/revoke.
func (c *Config) Revoke(ctx context.Context, token, hint string) error {
	if token == "" {
		return ErrMissingToken
	}
	if c.ClientID == "" {
		return ErrMissingClientID
	}
	form := url.Values{}
	form.Set("token", token)
	form.Set("client_id", c.ClientID)
	if hint != "" {
		form.Set("token_type_hint", hint)
	}
	if c.ClientSecret != "" {
		form.Set("client_secret", c.ClientSecret)
	}
	return c.postForm(ctx, c.Endpoint.resolve().RevocationURL, form, nil)
}

// UserInfo describes the user who approved the application. Claims beyond sub
// depend on the scopes granted.
type UserInfo struct {
	// Sub is the user's stable identifier, granted with ScopeOpenID.
	Sub string `json:"sub"`
	// Name is the user's display name, nil unless ScopeProfile was granted.
	Name *string `json:"name,omitempty"`
	// Email is the user's address, nil unless ScopeEmail was granted.
	Email *string `json:"email,omitempty"`
	// EmailVerified reports whether that address is verified, nil unless
	// ScopeEmail was granted.
	EmailVerified *bool `json:"email_verified,omitempty"`
}

// UserInfo returns the OpenID Connect claims for accessToken. It requires
// ScopeOpenID; Name additionally requires ScopeProfile and Email requires
// ScopeEmail. Like the token endpoint, the response is a flat claims object
// rather than the API's usual envelope.
//
// GET /v1/oauth/userinfo.
func (c *Config) UserInfo(ctx context.Context, accessToken string) (*UserInfo, error) {
	if accessToken == "" {
		return nil, ErrMissingToken
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Endpoint.resolve().UserInfoURL, nil)
	if err != nil {
		return nil, fmt.Errorf("assinafy/oauth: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)

	var info UserInfo
	if err := c.do(req, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func (c *Config) postForm(ctx context.Context, endpoint string, form url.Values, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("assinafy/oauth: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// A token or revocation request is sent once. Without GetBody the transport
	// cannot rewind the form to send it again on its own, as HTTP/2 does after
	// some stream resets, and a redirect is returned rather than followed: a 307
	// or 308 would send the form, and any token in it, again.
	req.GetBody = nil
	return c.do(req, result)
}

// unsettledError marks a failure after the request may have reached the server
// and before a usable answer was read, so the server may have acted on it.
type unsettledError struct{ err error }

// Error reports the failure that left the token request unresolved.
func (e *unsettledError) Error() string { return e.err.Error() }

// Unwrap exposes the transport or decoding error to errors.Is and errors.As.
func (e *unsettledError) Unwrap() error { return e.err }

// do sends req once to an HTTPS or loopback endpoint and returns any redirect
// as an error rather than following it.
func (c *Config) do(req *http.Request, result any) error {
	if !internal.IsHTTPSOrLoopbackURL(req.URL) {
		return fmt.Errorf("%w: %q", ErrInsecureEndpoint, redactQuery(req.URL))
	}
	client := *c.httpClient()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	// A context that has already ended can stop the transport before it asks
	// for a connection, which would leave the failure looking unsettled.
	if err := req.Context().Err(); err != nil {
		return fmt.Errorf("assinafy/oauth: %s %s: %w", req.Method, redactQuery(req.URL), err)
	}
	// net/http's transport asks for a connection before it writes anything, so
	// a failure after asking and before getting one sent nothing. Any other
	// RoundTripper may report those steps differently, or not at all, so every
	// failure it returns is unsettled.
	transport := client.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	_, known := transport.(*http.Transport)
	var asked, connected atomic.Bool
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
		GetConn: func(string) { asked.Store(true) },
		GotConn: func(httptrace.GotConnInfo) { connected.Store(true) },
	}))
	resp, err := client.Do(req)
	if err != nil {
		err = fmt.Errorf("assinafy/oauth: %s %s: %w", req.Method, redactQuery(req.URL), &sdkerrors.NetworkError{Err: internal.RedactTransportError(err)})
		if known && asked.Load() && !connected.Load() {
			return err
		}
		return &unsettledError{err}
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return &unsettledError{&sdkerrors.NetworkError{Err: fmt.Errorf("assinafy/oauth: read response body: %w", err)}}
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return newResponseError(resp.StatusCode, resp.Header, body)
	}
	if result == nil {
		return nil
	}
	if err := json.Unmarshal(body, result); err != nil {
		return &unsettledError{fmt.Errorf("assinafy/oauth: decode response: %w", err)}
	}
	return nil
}

// newResponseError decodes the flat OAuth error object, falling back to the
// API's own envelope for failures raised before the OAuth handler runs.
func newResponseError(statusCode int, headers http.Header, body []byte) error {
	oauthErr := &Error{StatusCode: statusCode, rateLimit: sdkerrors.ParseRateLimit(headers)}
	if err := json.Unmarshal(body, oauthErr); err == nil && oauthErr.Code != "" {
		return oauthErr
	}

	var envelope struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &envelope) == nil && statusCode == http.StatusForbidden && envelope.Code == "InsufficientScope" {
		oauthErr.Code = ErrCodeInsufficientScope
	}
	switch {
	case envelope.Message != "":
		oauthErr.Description = envelope.Message
	case len(body) > 0:
		oauthErr.Description = string(body)
	default:
		oauthErr.Description = http.StatusText(statusCode)
	}
	return oauthErr
}

// redactQuery hides any credential a transport error would otherwise print.
func redactQuery(u *url.URL) string {
	if u == nil {
		return ""
	}
	clean := *u
	clean.RawQuery = ""
	clean.User = nil
	clean.Opaque = ""
	return clean.String()
}
