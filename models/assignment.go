// Package models contains the request and response types for the Assinafy API.
package models

import (
	"bytes"
	"encoding/json"
)

// AssignmentMethod selects between virtual signing without input fields and
// collect signing with input fields placed on document pages.
type AssignmentMethod string

// Documented values for AssignmentMethod.
const (
	// MethodVirtual creates a signing flow without input fields.
	MethodVirtual AssignmentMethod = "virtual"
	// MethodCollect creates a signing flow with input fields on specific pages.
	MethodCollect AssignmentMethod = "collect"
)

// ReminderFrequency selects automatic email reminders on eligible subscriptions.
type ReminderFrequency string

// Documented values for ReminderFrequency.
const (
	// ReminderDaily sends an automatic reminder each eligible weekday.
	ReminderDaily ReminderFrequency = "daily"
	// ReminderWeekly sends an automatic reminder after each eligible week.
	ReminderWeekly ReminderFrequency = "weekly"
)

// Assignment models the response of POST /documents/{id}/assignments and the
// embedded `assignment` field on document responses.
type Assignment struct {
	// Resource is the API resource discriminator when present.
	Resource string `json:"resource,omitempty"`
	// ID is the assignment identifier.
	ID string `json:"id"`
	// DocumentID is the assigned document identifier when included by the endpoint.
	DocumentID string `json:"document_id,omitempty"`
	// SenderEmail is the email address of the user who sent the assignment.
	SenderEmail string `json:"sender_email,omitempty"`
	// Method is the assignment flow, "virtual" or "collect".
	Method AssignmentMethod `json:"method"`
	// Status is the API assignment status code when included.
	Status string `json:"status,omitempty"`
	// Expiration is the legacy nullable expiration value returned by some endpoints.
	Expiration *string `json:"expiration,omitempty"`
	// ExpiresAt is the nullable ISO-8601 expiration date/time.
	ExpiresAt *string `json:"expires_at,omitempty"`
	// Message is the optional invitation message, or nil when none was supplied.
	Message *string `json:"message,omitempty"`
	// Signers contains the assignment's signing participants.
	Signers []Signer `json:"signers,omitempty"`
	// CopyReceivers contains recipients copied on the signing process.
	CopyReceivers []Signer `json:"copy_receivers,omitempty"`
	// Items contains field placements and their current values.
	Items []AssignmentItem `json:"items,omitempty"`
	// Summary contains aggregate signer completion data when returned.
	Summary *AssignmentSummary `json:"summary,omitempty"`
	// SigningURLs lists invitations for participants in active steps.
	SigningURLs []SigningURL `json:"signing_urls,omitempty"`
	// HideSigners is true when the signers are hidden from each other.
	HideSigners bool `json:"hide_signers,omitempty"`
	// HideSignerCount is true when signers are not told how many they are. A
	// signer's code then reads a Summary that counts only that signer.
	HideSignerCount bool `json:"hide_signer_count,omitempty"`
	// CompletedAt is the nullable assignment-completion date-time.
	CompletedAt *Timestamp `json:"completed_at,omitempty"`
	// CreatedAt is the creation date-time when included.
	CreatedAt Timestamp `json:"created_at,omitempty"`
	// UpdatedAt is the last-update date-time when included.
	UpdatedAt Timestamp `json:"updated_at,omitempty"`
}

// AssignmentItem is a single signer/field/page tuple inside an assignment.
type AssignmentItem struct {
	// ID is the assignment-item identifier used when submitting a signature value.
	ID string `json:"id"`
	// Page identifies the document page containing this item, or nil if omitted.
	Page *DocumentPage `json:"page,omitempty"`
	// Signer is the participant responsible for the item, or nil if omitted.
	Signer *Signer `json:"signer,omitempty"`
	// Field is the field definition for this item, or nil if omitted.
	Field *FieldDefinition `json:"field,omitempty"`
	// FieldName is the name this document gave the field, also in Field.Name.
	// Nil means the field has its definition's name.
	FieldName *string `json:"field_name,omitempty"`
	// DisplaySettings is the endpoint-provided placement object; it can be
	// decoded into DisplaySettings when the standard shape is returned.
	DisplaySettings any `json:"display_settings,omitempty"`
	// Value is the field's nullable JSON value.
	Value any `json:"value,omitempty"`
	// Completed reports whether the signer has completed this item.
	Completed bool `json:"completed"`
}

// AssignmentSummary is the aggregate completion summary embedded in Assignment.
type AssignmentSummary struct {
	// SignerCount is the total number of assignment signers.
	SignerCount int `json:"signer_count"`
	// CompletedCount is the number of signers who completed their assignments.
	CompletedCount int `json:"completed_count"`
	// Signers contains the signer records represented by the counts.
	Signers []Signer `json:"signers"`
}

// SigningURL describes an active participant's invitation.
type SigningURL struct {
	// SignerID identifies the signer for whom URL was issued.
	SignerID string `json:"signer_id"`
	// URL is the invitation page; empty when the API sends null for WhatsApp-only
	// or embedded signers. It does not itself grant access to the document.
	URL string `json:"url"`
	// Embedded reports whether the signer requires an embed session.
	Embedded bool `json:"embedded"`
}

// AssignmentApprover reviews a document before signing begins on a paid plan.
type AssignmentApprover struct {
	// ID identifies a workspace contact distinct from every signer and other approver.
	ID string `json:"id"`
	// VerificationMethod selects Email (default) or Whatsapp for delivery and verification.
	VerificationMethod string `json:"verification_method,omitempty"`
}

// CreateAssignmentRequest is the body for POST /documents/{id}/assignments.
type CreateAssignmentRequest struct {
	// IdempotencyKey is a document-scoped header on immediate creation only.
	// OAuth needs documents:read to recover a previous result with the same key.
	IdempotencyKey string `json:"-"`
	// RequireSignatureImage requires a saved signature image for virtual signing.
	// Collect always requires an image. DigitalCertificate signers are exempt.
	RequireSignatureImage bool `json:"require_signature_image,omitempty"`
	// HideSigners hides the signers from each other on a paid plan. DigitalCertificate signers are refused.
	HideSigners bool `json:"hide_signers,omitempty"`
	// HideSignerCount also hides how many signers there are. It requires HideSigners.
	HideSignerCount bool `json:"hide_signer_count,omitempty"`
	// Approvers must all approve before the first signing step. A rejection stops the document.
	Approvers []AssignmentApprover `json:"approvers,omitempty"`
	// AllowHandoff lets a verified Email or Whatsapp signer transfer once on a paid plan.
	AllowHandoff bool `json:"allow_handoff,omitempty"`
	// MaxTotalCredits rejects a cost above this ceiling before charging. A
	// pointer to zero permits only zero-credit creation; nil omits the ceiling.
	MaxTotalCredits *float64 `json:"max_total_credits,omitempty"`
	// RequireScrollToEnd requires each signer to reach the end before signing.
	RequireScrollToEnd bool `json:"require_scroll_to_end,omitempty"`
	// Method defaults to MethodVirtual. MethodCollect requires Entries.
	Method AssignmentMethod `json:"method,omitempty"`
	// Signers is required for virtual. Collect can infer signers from Entries.
	Signers []SignerReference `json:"signers,omitempty"`
	// SignerIDs is the legacy alternative to Signers for signer UUIDs.
	SignerIDs []string `json:"signer_ids,omitempty"`
	// Entries positions fields by page and is conditionally required for collect assignments.
	Entries []AssignmentEntry `json:"entries,omitempty"`
	// Message is an optional invitation message; nil omits it.
	Message *string `json:"message,omitempty"`
	// Expiration is the optional legacy expiration value; nil omits it.
	Expiration *string `json:"expiration,omitempty"`
	// ExpiresAt is an optional ISO-8601 expiration date/time; nil omits it.
	ExpiresAt *string `json:"expires_at,omitempty"`
	// CopyReceiverIDs lists signer UUIDs that receive the certified copy.
	CopyReceiverIDs []string `json:"copy_receiver_ids,omitempty"`
	// CopyReceivers sends signer UUIDs under the copy_receivers request key.
	CopyReceivers []string `json:"copy_receivers,omitempty"`
	// Reminder enables automatic email reminders; empty disables them.
	Reminder ReminderFrequency `json:"reminder,omitempty"`
}

// EstimateAssignmentCostRequest is the body for
// POST /documents/{id}/assignments/estimate-cost. Include the same contact IDs
// and capacities as creation when a signer acts in two capacities.
type EstimateAssignmentCostRequest struct {
	// HideSigners checks the plan and signer rules for hidden signers. It does not change the price.
	HideSigners bool `json:"hide_signers,omitempty"`
	// HideSignerCount requires HideSigners and does not change the price.
	HideSignerCount bool `json:"hide_signer_count,omitempty"`
	// Approvers lists reviewers whose invitations contribute to the estimate. Include signer IDs in Signers.
	Approvers []AssignmentApprover `json:"approvers,omitempty"`
	// AllowHandoff checks the plan's eligibility for signer transfers.
	AllowHandoff bool `json:"allow_handoff,omitempty"`
	// Method optionally selects the "virtual" or "collect" flow. Set it to
	// the method you will use when creating the assignment for a matching estimate.
	Method AssignmentMethod `json:"method,omitempty"`
	// Signers describes the prospective signers' verification and delivery channels.
	Signers []EstimateAssignmentCostSigner `json:"signers,omitempty"`
	// Entries supplies the API's open object entries for a collect-flow estimate.
	Entries []any `json:"entries,omitempty"`
}

// EstimateAssignmentCostSigner describes verification and notification costs
// for one prospective signer. An empty object selects the API's Email defaults.
type EstimateAssignmentCostSigner struct {
	// ID links two explicit capacities to one contact for pricing.
	ID string `json:"id,omitempty"`
	// Step selects the signing order. A certificate signer must be alone in their step.
	Step *int `json:"step,omitempty"`
	// Embedded checks eligibility for iframe signing.
	Embedded bool `json:"embedded,omitempty"`
	// SignAs declares a capacity. Supply both distinct values for a dual-capacity signer.
	SignAs SignerCapacity `json:"sign_as,omitempty"`
	// VerificationMethod is optionally "Email", "Whatsapp", or
	// "DigitalCertificate", or "IdDocumentFaceMatchBasic"; empty selects Email.
	VerificationMethod string `json:"verification_method,omitempty"`
	// NotificationMethods optionally contains one of "Email" or "Whatsapp".
	// An omitted value is inferred from VerificationMethod, defaulting to Email
	// when neither is supplied.
	NotificationMethods []string `json:"notification_methods,omitempty"`
}

// ResetAssignmentExpirationRequest is the body for
// PUT /documents/{id}/assignments/{aid}/reset-expiration:
//
//	{"expires_at": string | null}
//
// The expires_at key is always sent, as the API requires it.
type ResetAssignmentExpirationRequest struct {
	// ExpiresAt is the new ISO-8601 expiration date-time, at least one hour in
	// the future. Nil sends null, which removes the assignment's expiration.
	ExpiresAt *string `json:"expires_at"`
}

// AssignmentEntry positions a set of fields on a specific document page.
type AssignmentEntry struct {
	// PageID identifies the document page receiving the fields.
	PageID string `json:"page_id"`
	// Fields contains the placements on that page.
	Fields []AssignmentField `json:"fields"`
}

// AssignmentField pairs a signer with a field definition and visual placement.
type AssignmentField struct {
	// SignerID identifies the signer responsible for this field.
	SignerID string `json:"signer_id"`
	// SignAs links the field to one of the contact's two signing capacities.
	SignAs SignerCapacity `json:"sign_as,omitempty"`
	// FieldID identifies the field definition being placed.
	FieldID string `json:"field_id"`
	// FieldName renames the field on this document only, up to 255 characters
	// without HTML. Empty keeps the definition's name. Signature, initial and
	// signatureDate fields ignore it.
	FieldName string `json:"field_name,omitempty"`
	// FieldRequired overrides the definition's IsRequired on this document only.
	// Nil keeps it. Signature, initial and signatureDate fields are always required.
	FieldRequired *bool `json:"field_required,omitempty"`
	// DisplaySettings is the required placement object for collect fields.
	DisplaySettings any `json:"display_settings,omitempty"`
}

// CostEstimate is shared by the assignment, template-document, and resend
// estimate-cost endpoints. The documented fields are always encoded so a zero
// value such as has_sufficient_resources:false survives a JSON round trip.
// Total and HasSufficientCredits describe a resend estimate.
type CostEstimate struct {
	// Documents is the number of document units consumed by assignment creation.
	Documents float64 `json:"documents"`
	// Credits is the number of notification or verification credits consumed.
	Credits float64 `json:"credits"`
	// NeedsExtraDocument reports whether an additional document unit is required.
	NeedsExtraDocument bool `json:"needs_extra_document"`
	// ExtraDocumentCost is the additional cost for the required document unit.
	ExtraDocumentCost float64 `json:"extra_document_cost"`
	// TotalCredits is Credits plus ExtraDocumentCost when NeedsExtraDocument is true.
	TotalCredits float64 `json:"total_credits"`
	// Breakdown itemizes the operation's priced components.
	Breakdown []CostBreakdownItem `json:"breakdown"`
	// DocumentBalance is the account's available document-unit balance.
	DocumentBalance float64 `json:"document_balance"`
	// DocumentBalanceUnlimited distinguishes a null document balance from zero.
	DocumentBalanceUnlimited bool `json:"-"`
	// CreditBalance is the account's available credit balance. A null balance
	// decodes to zero; check CreditBalanceUnlimited to distinguish unlimited credits.
	CreditBalance float64 `json:"credit_balance"`
	// CreditBalanceUnlimited is true when the API explicitly sends a null
	// credit_balance, indicating unlimited credits.
	CreditBalanceUnlimited bool `json:"-"`
	// HasSufficientResources reports whether creation passes its balance checks;
	// a contract permitting overage can pass even with low balances.
	HasSufficientResources bool `json:"has_sufficient_resources"`
	// BlockingReason is set when the operation cannot proceed (e.g. PendingPayment,
	// InsufficientDocuments, InsufficientCredits) and is null otherwise.
	BlockingReason *string `json:"blocking_reason"`
	// Message is the human-readable explanation for the current block state, or null.
	Message *string `json:"message"`
	// Total is the resend endpoint's total credit cost.
	Total float64 `json:"total"`
	// HasSufficientCredits reports whether the resend can be funded.
	HasSufficientCredits bool `json:"has_sufficient_credits"`
}

// UnmarshalJSON preserves the distinction between a numeric credit balance and
// the null balance returned for unlimited resend credits.
func (e *CostEstimate) UnmarshalJSON(data []byte) error {
	type plain CostEstimate
	var decoded struct {
		plain
		CreditBalance   json.RawMessage `json:"credit_balance"`
		DocumentBalance json.RawMessage `json:"document_balance"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if len(decoded.CreditBalance) > 0 {
		if bytes.Equal(bytes.TrimSpace(decoded.CreditBalance), []byte("null")) {
			decoded.CreditBalanceUnlimited = true
		} else if err := json.Unmarshal(decoded.CreditBalance, &decoded.plain.CreditBalance); err != nil {
			return err
		}
	}
	if len(decoded.DocumentBalance) > 0 {
		if bytes.Equal(bytes.TrimSpace(decoded.DocumentBalance), []byte("null")) {
			decoded.DocumentBalanceUnlimited = true
		} else if err := json.Unmarshal(decoded.DocumentBalance, &decoded.plain.DocumentBalance); err != nil {
			return err
		}
	}
	*e = CostEstimate(decoded.plain)
	return nil
}

// MarshalJSON emits a null credit_balance for unlimited credits and preserves
// numeric balances, including zero.
func (e CostEstimate) MarshalJSON() ([]byte, error) {
	type plain CostEstimate
	var balance *float64
	var documents *float64
	if !e.CreditBalanceUnlimited {
		balance = &e.CreditBalance
	}
	if !e.DocumentBalanceUnlimited {
		documents = &e.DocumentBalance
	}
	return json.Marshal(struct {
		plain
		CreditBalance   *float64 `json:"credit_balance"`
		DocumentBalance *float64 `json:"document_balance"`
	}{plain: plain(e), CreditBalance: balance, DocumentBalance: documents})
}

// CostBreakdownItem is a single line in CostEstimate.Breakdown.
type CostBreakdownItem struct {
	// Code is the machine-readable priced-component code.
	Code string `json:"code"`
	// Name is the human-readable priced-component label.
	Name string `json:"name"`
	// Cost is the total cost for this line.
	Cost float64 `json:"cost"`
	// Quantity is the number of charged units when the endpoint itemizes it.
	Quantity float64 `json:"quantity"`
	// UnitCost is the cost per unit when the endpoint itemizes it.
	UnitCost float64 `json:"unit_cost"`
}

// ResendNotificationResult is returned by the assignment resend endpoint.
type ResendNotificationResult struct {
	// IsSent reports whether the replacement invitation was dispatched.
	IsSent bool `json:"is_sent"`
	// DocumentID identifies the affected document.
	DocumentID string `json:"document_id"`
	// SignerID identifies the notified signer.
	SignerID string `json:"signer_id"`
}

// SignDocumentItem is one filled field submitted to POST .../assignments/{aid}.
type SignDocumentItem struct {
	// ItemID is the required assignment-item identifier.
	ItemID string `json:"itemId"`
	// FieldID is the required field-definition identifier.
	FieldID string `json:"fieldId"`
	// PageID is the required document-page identifier.
	PageID string `json:"pageId"`
	// Value supplies text or an exact choice label. For a signature or initial,
	// send a nonempty value such as "signature" or "initial" after the signer
	// confirms the image. Omit signatureDate items to use the signing time.
	Value string `json:"value"`
	// JSONValue overrides Value for a checkbox boolean, number or explicit null.
	JSONValue *json.RawMessage `json:"-"`
}

// MarshalJSON sends one value per item, preserving JSON false, zero and null.
func (i SignDocumentItem) MarshalJSON() ([]byte, error) {
	type plain SignDocumentItem
	if i.JSONValue == nil {
		return json.Marshal(plain(i))
	}
	return json.Marshal(struct {
		plain
		Value json.RawMessage `json:"value"`
	}{plain(i), *i.JSONValue})
}

// WhatsAppNotification is a row from
// GET /documents/{id}/assignments/{aid}/whatsapp-notifications.
type WhatsAppNotification struct {
	// SentAt is the date-time at which the delivery was attempted. Timestamp
	// also accepts numeric values returned by some deployments.
	SentAt Timestamp `json:"sent_at"`
	// Header is the rendered WhatsApp message header.
	Header string `json:"header"`
	// Body is the rendered WhatsApp message body.
	Body string `json:"body"`
	// Buttons contains the rendered call-to-action buttons.
	Buttons []WhatsAppButton `json:"buttons"`
	// PhoneNumber is the destination telephone number returned by the API.
	PhoneNumber string `json:"phone_number"`
	// SignerID identifies the destination signer.
	SignerID string `json:"signer_id"`
}

// WhatsAppButton is one of the call-to-action buttons in a WhatsAppNotification.
type WhatsAppButton struct {
	// Text is the button label.
	Text string `json:"text"`
	// URL is the nullable target URL; nil denotes a non-link button.
	URL *string `json:"url,omitempty"`
}
