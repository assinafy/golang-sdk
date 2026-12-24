package models

// UserWithAccounts contains the current user and workspace memberships.
type UserWithAccounts struct {
	// User is the authenticated profile.
	User User `json:"user"`
	// Accounts includes roles and the login policy for each workspace.
	Accounts []Account `json:"accounts"`
}

// User describes an account holder. Users.GetSelf returns it, and it appears as
// the subject of some webhook events. Fields vary by context.
type User struct {
	// Language is the preferred message, email and push language (pt-BR or en), or nil until selected.
	Language *string `json:"language"`
	// ID is the user identifier.
	ID string `json:"id"`
	// Name is the user's display name.
	Name string `json:"name"`
	// Email is the user's email-formatted account address.
	Email string `json:"email"`
	// Telephone is nullable in the API; JSON null decodes to the empty string. It
	// remains a string rather than *string for v1.0.0 source compatibility.
	Telephone string `json:"telephone,omitempty"`
	// GovernmentID is the nullable government identifier represented as an
	// empty string when the API returns null; see Telephone above.
	GovernmentID string `json:"government_id,omitempty"`
	// IsEmailVerified reports whether the account email has been verified.
	IsEmailVerified bool `json:"is_email_verified"`
	// IsMFAEnabled reports whether the user has enabled multi-factor authentication.
	IsMFAEnabled bool `json:"is_mfa_enabled"`
	// HasAcceptedTerms reports whether the user accepted Assinafy's terms.
	HasAcceptedTerms bool `json:"has_accepted_terms"`
	// IsPasswordSet reports whether the user has a password configured.
	IsPasswordSet bool `json:"is_password_set,omitempty"`
	// CreatedAt is the account creation date-time.
	CreatedAt Timestamp `json:"created_at"`
	// ToBeDeletedAt is the nullable scheduled account-deletion date-time.
	ToBeDeletedAt *Timestamp `json:"to_be_deleted_at,omitempty"`
}

// NotificationPreference identifies one configurable owner-facing email notification.
type NotificationPreference string

// Documented notification preference codes.
const (
	// NotificationPreferenceDocumentCompleted controls document-completion email.
	NotificationPreferenceDocumentCompleted NotificationPreference = "DocumentCompleted"
	// NotificationPreferenceSignerDeclined controls signer-declined email.
	NotificationPreferenceSignerDeclined NotificationPreference = "SignerDeclined"
	// NotificationPreferenceDocumentCancelled controls document-cancelled email.
	NotificationPreferenceDocumentCancelled NotificationPreference = "DocumentCancelled"
	// NotificationPreferenceDocumentAboutToExpire controls pre-expiration email.
	NotificationPreferenceDocumentAboutToExpire NotificationPreference = "DocumentAboutToExpire"
	// NotificationPreferenceDocumentExpired controls document-expired email.
	NotificationPreferenceDocumentExpired NotificationPreference = "DocumentExpired"
	// NotificationPreferenceDocumentExpirationReset controls expiration-reset email.
	NotificationPreferenceDocumentExpirationReset NotificationPreference = "DocumentExpirationReset"
	// NotificationPreferenceDocumentProcessingFailed controls document-failure email.
	NotificationPreferenceDocumentProcessingFailed NotificationPreference = "DocumentProcessingFailed"
	// NotificationPreferenceTemplateProcessingFailed controls template-failure email.
	NotificationPreferenceTemplateProcessingFailed NotificationPreference = "TemplateProcessingFailed"
	// NotificationPreferenceSignerEmailFailed alerts the sender when a signing invitation email fails.
	NotificationPreferenceSignerEmailFailed NotificationPreference = "SignerEmailFailed"
	// NotificationPreferenceSignerWhatsAppFailed controls WhatsApp-failure email.
	NotificationPreferenceSignerWhatsAppFailed NotificationPreference = "SignerWhatsappFailed"
	// NotificationPreferenceContractRenewalNotice controls contract notice-period email.
	NotificationPreferenceContractRenewalNotice NotificationPreference = "ContractRenewalNotice"
	// NotificationPreferenceContractExpiring controls 45-day and 30-day contract expiry notices.
	NotificationPreferenceContractExpiring NotificationPreference = "ContractExpiring"
	// NotificationPreferenceContractExpired controls contract-expired email.
	NotificationPreferenceContractExpired NotificationPreference = "ContractExpired"
	// NotificationPreferenceContractRenewed controls automatic contract-renewal email.
	NotificationPreferenceContractRenewed NotificationPreference = "ContractRenewed"
	// NotificationPreferencePlanLimitNear alerts owners nearing the monthly free document limit.
	NotificationPreferencePlanLimitNear NotificationPreference = "PlanLimitNear"
	// NotificationPreferencePlanLimitReached alerts owners when the monthly free document limit is spent.
	NotificationPreferencePlanLimitReached NotificationPreference = "PlanLimitReached"
)

// NotificationPreferences maps notification codes to whether their email is enabled.
// Update requests may contain only the keys to change; responses contain all preferences.
type NotificationPreferences map[NotificationPreference]bool

// PushPreferences maps notification codes to phone push delivery settings.
// Responses include every code; updates merge only supplied keys and do not
// change email preferences. Unknown response codes are retained.
type PushPreferences map[NotificationPreference]bool

const (
	// NotificationPreferenceSignerViewed controls first-view push alerts.
	NotificationPreferenceSignerViewed NotificationPreference = "SignerViewed"
	// NotificationPreferenceSignerSigned controls signer-completion push alerts.
	NotificationPreferenceSignerSigned NotificationPreference = "SignerSigned"
	// NotificationPreferenceSignerIdentityReviewRequired controls identity-review
	// push alerts. Identity-review email remains enabled independently.
	NotificationPreferenceSignerIdentityReviewRequired NotificationPreference = "SignerIdentityReviewRequired"
)
