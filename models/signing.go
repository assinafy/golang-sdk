package models

// EnvelopeReference identifies the envelope containing a document.
type EnvelopeReference struct {
	// ID is the envelope identifier.
	ID string `json:"id"`
	// Name is the envelope display name.
	Name string `json:"name"`
}

// DocumentGetParams selects optional workspace document detail expansions.
type DocumentGetParams struct {
	// Expand is a comma-separated selection of envelope_id and envelope.
	Expand string
}

// SigningDocumentParams selects a signer-facing document and its expansions.
type SigningDocumentParams struct {
	// Expand accepts envelope and, on GET /sign, require_scroll_to_end, comma-separated.
	Expand string
	// DocumentID selects another document in the code's envelope on GET /sign.
	DocumentID string
	// HasAcceptedTerms records terms acceptance on GET /sign when supplied.
	HasAcceptedTerms *bool
}

// SignOptions carries the signing page's declaration for one submission.
type SignOptions struct {
	// ScrolledToEnd may be true only after the participant reaches the end of
	// every submitted document. False omits the declaration.
	ScrolledToEnd bool
}

// SigningWorkflow describes the verified participant for the current document.
type SigningWorkflow struct {
	// Role is "signer" or "approver".
	Role string `json:"role"`
	// Handoff is nil when this participant cannot transfer the invitation.
	Handoff *SignerReplacementPreview `json:"handoff"`
}

// SignerReplacementPreview describes the scope of a sender replacement or signer handoff.
type SignerReplacementPreview struct {
	// Documents lists all pending documents in the order required by the transfer.
	Documents []PendingDocument `json:"documents"`
	// Channels lists the contact methods required for the new recipient.
	Channels []string `json:"channels"`
	// Credits is the sender's immediate invitation cost. Signer previews report zero.
	Credits float64 `json:"credits"`
}

// PendingDocument identifies a document included in a transfer.
type PendingDocument struct {
	// ID is the document identifier to include in DocumentIDs.
	ID string `json:"id"`
	// Name is the document title shown for confirmation.
	Name string `json:"name"`
}

// SignerHandoffRequest transfers a verified signer's invitation to a new contact.
type SignerHandoffRequest struct {
	// DocumentIDs must match GetWorkflow's complete handoff list in order.
	DocumentIDs []string `json:"document_ids"`
	// FullName is the new recipient's name.
	FullName string `json:"full_name"`
	// Reason is required plain text of up to 255 characters recorded in the activity.
	Reason string `json:"reason"`
	// Email is required for the Email channel.
	Email string `json:"email,omitempty"`
	// WhatsAppPhoneNumber is required for the Whatsapp channel.
	WhatsAppPhoneNumber string `json:"whatsapp_phone_number,omitempty"`
}

// ReplaceSignerRequest selects an existing workspace contact for the sender's pending invitations.
type ReplaceSignerRequest struct {
	// DocumentIDs must match PreviewReplacement's complete document list in order.
	DocumentIDs []string `json:"document_ids"`
	// SignerID identifies the new signer outside the document or envelope.
	SignerID string `json:"signer_id"`
	// Reason is required plain text of up to 255 characters recorded in the activity.
	Reason string `json:"reason"`
	// MaxTotalCredits caps the invitation cost. Nil omits the cap and a pointer to zero forbids spending.
	MaxTotalCredits *float64 `json:"max_total_credits,omitempty"`
}

// CertifiedCopyStatus describes whether a signer can request another certified copy.
type CertifiedCopyStatus struct {
	// Available reports whether another copy can be requested.
	Available bool `json:"available"`
	// NotificationMethod is Email or Whatsapp, or nil when neither is available.
	NotificationMethod *string `json:"notification_method"`
	// ResendsLeft is the remaining WhatsApp resend count; nil for email.
	ResendsLeft *int `json:"resends_left"`
}

// CertifiedCopyRequest optionally selects a document from the signer's envelope.
type CertifiedCopyRequest struct {
	// DocumentID selects a document the signer is on within the same envelope.
	DocumentID string `json:"document_id,omitempty"`
}

// CertifiedCopyResult describes the copy delivery and remaining availability.
type CertifiedCopyResult struct {
	CertifiedCopyStatus
	// SentTo is the masked original signing contact used for delivery.
	SentTo string `json:"sent_to"`
}
