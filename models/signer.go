package models

import "encoding/json"

// Signer is the canonical signer object.
type Signer struct {
	// Role is "approver" when CurrentSigner reviews the document without signing.
	Role string `json:"role,omitempty"`
	// AllowHandoff is the sender's permission. Check GetWorkflow for current eligibility.
	AllowHandoff bool `json:"allow_handoff,omitempty"`
	// Language is the signing page and email language (pt-BR or en), or nil until selected.
	Language *string `json:"language"`
	// Resource is the API resource discriminator when present.
	Resource string `json:"resource,omitempty"`
	// ID is the signer identifier.
	ID string `json:"id"`
	// FullName is the signer's display name.
	FullName string `json:"full_name"`
	// Email is the nullable signer email address.
	Email *string `json:"email,omitempty"`
	// WhatsAppPhoneNumber is the nullable signer WhatsApp telephone number in E.164.
	WhatsAppPhoneNumber *string `json:"whatsapp_phone_number,omitempty"`
	// GovernmentID is the signer's nullable normalized CPF (11 digits) or CNPJ
	// (14 characters, possibly alphanumeric). DigitalCertificate verification
	// requires it to match the signer's certificate.
	GovernmentID *string `json:"government_id,omitempty"`
	// HasAcceptedTerms reports whether the signer accepted Assinafy's terms.
	HasAcceptedTerms bool `json:"has_accepted_terms"`
	// HasSignature reports whether GET /signers/self found a saved signature.
	HasSignature bool `json:"has_signature,omitempty"`
	// HasInitial reports whether GET /signers/self found saved initials.
	HasInitial bool `json:"has_initial,omitempty"`
	// IsSignatureReusable reports whether the saved signature may be reused.
	IsSignatureReusable bool `json:"is_signature_reusable,omitempty"`
	// VerificationMethod is the nullable API verification-method code on an assignment.
	VerificationMethod *string `json:"verification_method,omitempty"`
	// NotificationMethods contains API delivery-channel codes on an assignment.
	NotificationMethods []string `json:"notification_methods,omitempty"`
	// IdentityVerificationStatus is the nullable identity-document verification
	// state: Pending, InReview, Approved, Declined, Expired, or Abandoned.
	IdentityVerificationStatus *string `json:"identity_verification_status,omitempty"`
	// Completed reports whether this signer completed the assignment. The API
	// permits null; null and absence both decode to false for source compatibility.
	Completed bool `json:"completed,omitempty"`
	// Step is the nullable one-based sequential-signing step.
	Step *int `json:"step,omitempty"`
	// Notified is nullable and reports whether the invitation was dispatched.
	Notified *bool `json:"notified,omitempty"`
	// NotificationHistory contains tracked invitation delivery attempts.
	NotificationHistory []SignerNotification `json:"notification_history,omitempty"`
}

// SignerNotification is one tracked delivery attempt inside an assignment
// signer's NotificationHistory.
type SignerNotification struct {
	// Event is the machine-readable notification event code.
	Event string `json:"event"`
	// Status is sent, delivered, opened or failed.
	Status string `json:"status"`
	// ErrorCode is the nullable reason for a failed attempt: MailboxFull,
	// AddressNotFound, AddressSuppressed, ContentRejected, MarkedAsSpam,
	// NotOnWhatsapp, RecipientRestricted, NotSent or Unknown.
	ErrorCode *string `json:"error_code,omitempty"`
	// ErrorMessage is the nullable provider explanation for a failed attempt.
	ErrorMessage *string `json:"error_message,omitempty"`
	// SentAt is the nullable successful-send date-time.
	SentAt *Timestamp `json:"sent_at,omitempty"`
	// FailedAt is the nullable failure date-time.
	FailedAt *Timestamp `json:"failed_at,omitempty"`
}

// CreateSignerRequest is the body for POST /accounts/{id}/signers.
type CreateSignerRequest struct {
	// FullName is the required signer display name.
	FullName string `json:"full_name"`
	// Email is an optional email-formatted address; nil omits it.
	Email *string `json:"email,omitempty"`
	// WhatsAppPhoneNumber is an optional E.164 telephone number; nil omits it.
	WhatsAppPhoneNumber *string `json:"whatsapp_phone_number,omitempty"`
	// GovernmentID is an optional CPF or CNPJ, required later for
	// DigitalCertificate verification; nil omits it.
	GovernmentID *string `json:"government_id,omitempty"`
	// IdempotencyKey is an optional case-sensitive header, unique per intended
	// creation. Repeating it returns what the first request created. The API
	// ignores it for an OAuth token without the matching read scope.
	IdempotencyKey string `json:"-"`
}

// UpdateSignerRequest is the body for PUT /accounts/{id}/signers/{sid}.
type UpdateSignerRequest struct {
	// FullName optionally replaces the display name; nil leaves it unchanged.
	FullName *string `json:"full_name,omitempty"`
	// Email optionally replaces the email-formatted address; nil leaves it unchanged.
	Email *string `json:"email,omitempty"`
	// WhatsAppPhoneNumber optionally replaces the E.164 number; nil leaves it unchanged.
	WhatsAppPhoneNumber *string `json:"whatsapp_phone_number,omitempty"`
	// GovernmentID optionally replaces the government identifier; nil leaves it unchanged.
	GovernmentID *string `json:"government_id,omitempty"`
	// CancelPreviousLinks retires links that open a document without a code
	// (DigitalCertificate and IdDocumentFaceMatchBasic) when Email or
	// WhatsAppPhoneNumber is replaced. Nothing is sent: resend the invitation to
	// deliver the new link. The API answers 400 when the contact is being cleared.
	CancelPreviousLinks bool `json:"cancel_previous_links,omitempty"`
}

// ConfirmSignerDataRequest is the body for PUT /documents/{id}/signers/confirm-data.
// Email and WhatsAppPhoneNumber are required for their corresponding verification
// or notification channel. A missing contact is saved; an existing one must match.
// Nil fields are omitted. FullName and GovernmentID are retained legacy fields
// ignored by this operation; use Signers.Update to set them.
type ConfirmSignerDataRequest struct {
	// FullName is a retained legacy field; the API ignores it.
	FullName *string `json:"full_name,omitempty"`
	// Email supplies the signing email, which must match an existing address.
	Email *string `json:"email,omitempty"`
	// GovernmentID is a retained legacy field; the API ignores it.
	GovernmentID *string `json:"government_id,omitempty"`
	// WhatsAppPhoneNumber supplies the signing phone, which must match an existing number.
	WhatsAppPhoneNumber *string `json:"whatsapp_phone_number,omitempty"`
	// HasAcceptedTerms optionally records terms acceptance for this signing session.
	HasAcceptedTerms *bool `json:"has_accepted_terms,omitempty"`
}

// StartCertificateSignatureResult is the data payload of
// POST /signers/certificate/start. It opens the ICP-Brasil handshake for a
// signer whose verification method is VerificationMethodDigitalCertificate.
type StartCertificateSignatureResult struct {
	// Token identifies the Web PKI signing operation. Hand it to the browser
	// extension, which signs it with the signer's A1 or A3 certificate, then
	// return it in CompleteCertificateSignatureRequest.
	Token string `json:"token"`
}

// CompleteCertificateSignatureRequest is the body for
// POST /signers/certificate/complete, sent once the browser extension has
// signed the token from the start call.
//
// Assinafy has not published a schema for this route, so the fields below are
// the ones its signing flow uses. Extra carries any further field a deployment
// expects, without waiting for an SDK release.
type CompleteCertificateSignatureRequest struct {
	// Token is the value returned by StartCertificateSignatureResult.
	Token string `json:"token"`
	// Signature is the value produced by the Web PKI extension, when the
	// deployment expects the signature to be posted back separately. Empty omits it.
	Signature string `json:"signature,omitempty"`
	// Extra adds fields to the request body. Its keys override Token and
	// Signature, so it can also correct them.
	Extra map[string]any `json:"-"`
}

// MarshalJSON emits the known fields and merges Extra over them.
func (r CompleteCertificateSignatureRequest) MarshalJSON() ([]byte, error) {
	body := map[string]any{"token": r.Token}
	if r.Signature != "" {
		body["signature"] = r.Signature
	}
	for key, value := range r.Extra {
		body[key] = value
	}
	return json.Marshal(body)
}

// CompleteCertificateSignatureResult is the data payload of
// POST /signers/certificate/complete.
type CompleteCertificateSignatureResult struct {
	// SignerName is the name read from the certificate that signed the document.
	SignerName string `json:"signerName"`
}

// SignerReference identifies an assignment participant. For two capacities,
// repeat the exact ID with distinct, explicit SignAs values and identical
// verification, notifications, step and embedding. The signer signs once.
type SignerReference struct {
	// ID is the required existing signer identifier.
	ID string `json:"id"`
	// SignAs is the sender-declared signing capacity. Empty selects Sign.
	// It is fixed at creation and read with Assignments.SignerCapacities.
	SignAs SignerCapacity `json:"sign_as,omitempty"`
	// VerificationMethod is an optional API verification-method code.
	VerificationMethod string `json:"verification_method,omitempty"`
	// NotificationMethods contains optional API delivery-channel codes.
	NotificationMethods []string `json:"notification_methods,omitempty"`
	// Embedded enables iframe signing with a short-lived embed session. Requires
	// the Embed feature and Email or Whatsapp verification; invitations still send.
	Embedded bool `json:"embedded,omitempty"`
	// Step controls sequential signing order. Signers sharing a step sign in
	// parallel; a step is activated only after every signer in the previous
	// step has signed. When supplied, every signer must supply it and the
	// values must form a contiguous sequence starting at 1.
	Step *int `json:"step,omitempty"`
}
