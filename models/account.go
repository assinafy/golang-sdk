package models

// NotificationSenderType controls whose name signers see as the sender of the
// notifications for documents in an account.
type NotificationSenderType string

// Documented values for NotificationSenderType.
const (
	// NotificationSenderUser shows the document owner's name (the default).
	NotificationSenderUser NotificationSenderType = "User"
	// NotificationSenderAccount shows the account's own name.
	NotificationSenderAccount NotificationSenderType = "Account"
)

// Account is a workspace account (organization) returned by the Account
// endpoints. The API returns different field subsets per endpoint: the list
// endpoint (GET /accounts) includes Roles and IsDeleteAllowed; the single-account
// endpoint (GET /accounts/{id}) includes PrimaryColor and SecondaryColor. Fields
// absent from a given response stay at their zero value.
type Account struct {
	// Resource is the API resource discriminator when that endpoint includes it.
	Resource string `json:"resource,omitempty"`
	// ID is the account identifier used in account-scoped endpoint paths.
	ID string `json:"id"`
	// Name is the account's display name.
	Name string `json:"name"`
	// PrimaryColor is the optional 6-character hexadecimal brand color without
	// a leading "#"; nil means the endpoint omitted it or no color is set.
	PrimaryColor *string `json:"primary_color,omitempty"`
	// SecondaryColor is the optional 6-character hexadecimal accent color
	// without a leading "#"; nil means the endpoint omitted it or none is set.
	SecondaryColor *string `json:"secondary_color,omitempty"`
	// NotificationSenderType is "User" or "Account" when returned.
	NotificationSenderType NotificationSenderType `json:"notification_sender_type,omitempty"`
	// RequireMFA applies to member logins in Assinafy's dashboard and apps.
	RequireMFA bool `json:"require_mfa"`
	// Roles lists the authenticated user's roles in this account.
	Roles []string `json:"roles,omitempty"`
	// IsDeleteAllowed reports whether the authenticated user may delete the account.
	IsDeleteAllowed bool `json:"is_delete_allowed"`
	// Limits contains plan limits on the single-account response; lists omit it.
	Limits *AccountLimits `json:"limits,omitempty"`
	// SigningFeatures is included only with expand=signing_features.
	SigningFeatures *SigningFeatures `json:"signing_features,omitempty"`
	// CreatedAt is the account creation date-time.
	CreatedAt Timestamp `json:"created_at"`
}

// AccountLimits describes the workspace's current plan limits.
type AccountLimits struct {
	// WebhookEndpoints is the maximum number of webhook endpoints (1 or 3).
	WebhookEndpoints int `json:"webhook_endpoints"`
}

// AccountLogo identifies the stored logo after a multipart upload.
type AccountLogo struct {
	// MIMEType is the stored image format, or nil when unknown.
	MIMEType *string `json:"mime_type"`
	// Version identifies this revision of the file.
	Version int64 `json:"version"`
	// UpdatedAt is the last modification time when available.
	UpdatedAt *Timestamp `json:"updated_at"`
}

// AccountTheme is the branding theme returned by GET /accounts/{id}/theme.
type AccountTheme struct {
	// AccountName is the display name shown in signer-facing branding.
	AccountName string `json:"account_name"`
	// PrimaryColor is a 6-character hex color without a leading "#".
	PrimaryColor string `json:"primary_color"`
	// SecondaryColor is a 6-character hex color without a leading "#", or nil.
	SecondaryColor *string `json:"secondary_color,omitempty"`
	// Logo is the URL to the account logo image, or nil when none is set.
	Logo *string `json:"logo,omitempty"`
}

// CreateAccountRequest is the body for POST /accounts.
type CreateAccountRequest struct {
	// Name is the required new workspace display name.
	Name string `json:"name"`
	// PrimaryColor is a 6-character hex color without "#". Nil omits it; an empty Nullable sends null.
	PrimaryColor *Nullable[string] `json:"primary_color,omitempty"`
	// SecondaryColor follows the same rules as PrimaryColor.
	SecondaryColor *Nullable[string] `json:"secondary_color,omitempty"`
	// NotificationSenderType controls whose name signers see as the sender.
	// Nil uses the API default, NotificationSenderUser.
	NotificationSenderType *NotificationSenderType `json:"notification_sender_type,omitempty"`
	// IdempotencyKey is an optional case-sensitive header, unique per intended
	// creation. Repeating it returns what the first request created. The API
	// ignores it for an OAuth token without the matching read scope.
	IdempotencyKey string `json:"-"`
}

// UpdateAccountRequest is the body for PUT /accounts/{account_id}. A nil field
// leaves the corresponding attribute unchanged.
type UpdateAccountRequest struct {
	// RequireMFA sets the workspace login policy. Enabling it requires MFA on the owner.
	RequireMFA *bool `json:"require_mfa,omitempty"`
	// Name renames the account. Nil leaves the name unchanged.
	Name *string `json:"name,omitempty"`
	// PrimaryColor is a 6-character hex color without "#". Nil leaves it unchanged; an empty Nullable sends null.
	PrimaryColor *Nullable[string] `json:"primary_color,omitempty"`
	// SecondaryColor follows the same rules as PrimaryColor.
	SecondaryColor *Nullable[string] `json:"secondary_color,omitempty"`
	// NotificationSenderType switches the notification sender shown to signers.
	// Nil leaves the current value unchanged.
	NotificationSenderType *NotificationSenderType `json:"notification_sender_type,omitempty"`
}

// AccountGetParams selects additional fields on a single-account read.
type AccountGetParams struct {
	// Expand accepts signing_features to include current signing entitlements.
	Expand string
}

// SigningFeatures lists the workspace's current signing entitlements. Credits
// and assignment rules still apply, and a subscription change can revoke access.
type SigningFeatures struct {
	// DigitalCertificate permits the DigitalCertificate verification method.
	DigitalCertificate bool `json:"DigitalCertificate"`
	// VerificationIdDocumentFaceMatchBasic permits ID document and face matching.
	VerificationIdDocumentFaceMatchBasic bool `json:"VerificationIdDocumentFaceMatchBasic"`
	// WhatsappNotification permits WhatsApp notifications and OTP verification.
	WhatsappNotification bool `json:"WhatsappNotification"`
	// VerificationBypass is retained for workspaces that return this entitlement.
	VerificationBypass bool `json:"VerificationBypass"`
	// Teams permits team management and filing content under a team.
	Teams bool `json:"Teams"`
	// Embed permits embedded signers, allowed origins and embed sessions.
	Embed bool `json:"Embed"`
}

// Balance describes a document or credit allowance for the current billing cycle.
type Balance struct {
	// Balance is the remaining quantity; nil means unlimited.
	Balance *float64 `json:"balance"`
	// Limit is the cycle allowance; nil means unlimited or not cycle-limited.
	Limit *float64 `json:"limit"`
	// Spent is the quantity consumed in the current cycle.
	Spent float64 `json:"spent"`
}

// AccountBalances contains the workspace's document and credit allowances.
type AccountBalances struct {
	// Documents is the document allowance.
	Documents Balance `json:"documents"`
	// Credits is the credit allowance.
	Credits Balance `json:"credits"`
}

// AccountUsage is the plan and remaining allowances, without payment information.
type AccountUsage struct {
	// Type is plan or custom_contract.
	Type string `json:"type"`
	// Features lists included subscription features.
	Features []Feature `json:"features"`
	// Plan is the plan name; nil means no plan or a retired plan.
	Plan *string `json:"plan"`
	// DocumentsRenewalDate is the next allowance date, or nil before the first
	// payment or on a contract with no billing day.
	DocumentsRenewalDate *string `json:"documents_renewal_date"`
	// Balances contains remaining documents and credits, preserving unlimited nulls.
	Balances AccountBalances `json:"balances"`
}

// NotificationPolicyEvents maps notification codes to workspace delivery rules.
// False suppresses that alert on every channel except the identity-review email.
type NotificationPolicyEvents map[NotificationPreference]bool

// NotificationPolicy is the workspace's owner-controlled notification policy.
type NotificationPolicy struct {
	// Editable reports whether the requesting user may change the policy.
	Editable bool `json:"editable"`
	// OwnersReceiveAll gives owners push alerts for all members' documents,
	// subject to each owner's preferences.
	OwnersReceiveAll bool `json:"owners_receive_all"`
	// Events contains every workspace notification rule; new codes may be added.
	Events NotificationPolicyEvents `json:"events"`
}

// UpdateNotificationPolicyRequest merges the supplied rules into the policy.
// Omitted fields stay unchanged; an empty body or unknown code is rejected.
type UpdateNotificationPolicyRequest struct {
	// Events contains only notification codes to change.
	Events NotificationPolicyEvents `json:"events,omitempty"`
	// OwnersReceiveAll changes owner push delivery for all members' documents.
	OwnersReceiveAll *bool `json:"owners_receive_all,omitempty"`
}

// Feature is an add-on included in the workspace subscription.
type Feature struct {
	// ID identifies the feature.
	ID string `json:"id"`
	// Code is the feature identifier used by integrations.
	Code string `json:"code"`
	// Name is the display label.
	Name string `json:"name"`
}

// AccountIdentity describes the workspace's legal identity. Before the first
// save, all values including the fields inside Address are null.
type AccountIdentity struct {
	// Resource identifies the API resource in single-resource responses.
	Resource string `json:"resource,omitempty"`
	// ID identifies the saved identity.
	ID *string `json:"id"`
	// TaxpayerID is a CPF or CNPJ.
	TaxpayerID *string `json:"taxpayer_id"`
	// Name is the legal name of the person or company.
	Name *string `json:"name"`
	// PhoneNumber is the contact number.
	PhoneNumber *string `json:"phone_number"`
	// Email is the contact address.
	Email *string `json:"email"`
	// MunicipalInscription is the municipal registration.
	MunicipalInscription *string `json:"municipal_inscription"`
	// StateInscription is the state registration.
	StateInscription *string `json:"state_inscription"`
	// Company is the optional company name.
	Company *string `json:"company"`
	// Address is the registered address.
	Address AccountIdentityAddress `json:"address"`
	// CreatedAt records the first save.
	CreatedAt *Timestamp `json:"created_at"`
	// UpdatedAt records the latest change.
	UpdatedAt *Timestamp `json:"updated_at"`
}

// AccountIdentityAddress contains the registered address. Each field is null
// until the owner saves a legal identity.
type AccountIdentityAddress struct {
	// Line1 is the street address.
	Line1 *string `json:"line1"`
	// Line2 supplies additional address details.
	Line2 *string `json:"line2"`
	// HouseNumber is the street number.
	HouseNumber *string `json:"house_number"`
	// Neighborhood is the district.
	Neighborhood *string `json:"neighborhood"`
	// City is the municipality.
	City *string `json:"city"`
	// State is the state abbreviation.
	State *string `json:"state"`
	// PostalCode is the postal code (CEP).
	PostalCode *string `json:"postal_code"`
}

// UpdateAccountIdentityAddress supplies address changes. Nil omits a field.
// The first save requires Line1, HouseNumber, Neighborhood and PostalCode.
type UpdateAccountIdentityAddress struct {
	// Line1 is the street address.
	Line1 *string `json:"line1,omitempty"`
	// Line2 supplies additional address details.
	Line2 *string `json:"line2,omitempty"`
	// HouseNumber is the street number.
	HouseNumber *string `json:"house_number,omitempty"`
	// Neighborhood is the district.
	Neighborhood *string `json:"neighborhood,omitempty"`
	// City is the municipality.
	City *string `json:"city,omitempty"`
	// State is the state abbreviation.
	State *string `json:"state,omitempty"`
	// PostalCode is the postal code (CEP).
	PostalCode *string `json:"postal_code,omitempty"`
}

// UpdateAccountIdentityRequest supplies legal identity fields. The first save
// requires Name, TaxpayerID, PhoneNumber, Email and Address. Later saves merge
// only supplied fields.
type UpdateAccountIdentityRequest struct {
	// Name is the legal name.
	Name *string `json:"name,omitempty"`
	// TaxpayerID is the CPF or CNPJ.
	TaxpayerID *string `json:"taxpayer_id,omitempty"`
	// PhoneNumber is the contact number.
	PhoneNumber *string `json:"phone_number,omitempty"`
	// Email is the contact address.
	Email *string `json:"email,omitempty"`
	// MunicipalInscription sets the municipal registration.
	MunicipalInscription *string `json:"municipal_inscription,omitempty"`
	// StateInscription sets the state registration.
	StateInscription *string `json:"state_inscription,omitempty"`
	// Company sets the optional company name.
	Company *string `json:"company,omitempty"`
	// Address supplies changes to the registered address.
	Address *UpdateAccountIdentityAddress `json:"address,omitempty"`
}

// DocumentRetentionSetting controls when finished documents are hidden.
type DocumentRetentionSetting struct {
	// Period is P3M, P6M, P12M, P24M or P60M. Nil sends null to disable retention.
	Period *string `json:"period"`
}
