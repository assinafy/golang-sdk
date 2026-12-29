# Assinafy Go SDK

*[Leia em português](README.md) · English*

[![CI](https://github.com/assinafy/golang-sdk/actions/workflows/ci.yml/badge.svg)](https://github.com/assinafy/golang-sdk/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/assinafy/golang-sdk/v2.svg)](https://pkg.go.dev/github.com/assinafy/golang-sdk/v2)

Zero-dependency Go client for the 171 integration operations of the [Assinafy API v1](https://api.assinafy.com.br/v1/docs),
authenticated by API key or OAuth. Create credentials in the app.
It requires Go 1.26+ and TLS 1.2+. See [docs/API.md](docs/API.md) for every method,
request field, response, authentication mode, and declared error.

## Install and configure

```bash
go get github.com/assinafy/golang-sdk/v2
```

`NewClient` accepts `APIKey`, `Token`, or `TokenSource` in that precedence order.
`AccountID` is the default workspace and `Timeout` defaults to 30 seconds.
Use `SandboxBaseURL` for the test environment. External URLs must
use HTTPS; plain HTTP is accepted only for loopback development fixtures.

```go
client, err := assinafy.NewClient(assinafy.ClientOptions{
	APIKey: os.Getenv("ASSINAFY_API_KEY"), AccountID: os.Getenv("ASSINAFY_ACCOUNT_ID"),
	BaseURL: assinafy.SandboxBaseURL,
	AcceptLanguage: "en",
})
```

The client is safe for concurrent use. Methods accept `context.Context`, unwrap
`{status,message,data}`, return `*errors.APIError` for unsuccessful responses,
`*errors.NetworkError` for transport failures, and errors wrapping
`errors.ErrInvalidInput` for local rejection.

## Complete program: PDF to certified document

Set `ASSINAFY_API_KEY`, `ASSINAFY_ACCOUNT_ID`, `ASSINAFY_PDF_PATH`,
`ASSINAFY_SIGNER_NAME`, and `ASSINAFY_SIGNER_EMAIL`, then run `go run main.go`.
The program uses the test environment, sends a real notification, and waits up to 30 minutes
for signing. The address must be deliverable (400 `InvalidEmail` otherwise).

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	assinafy "github.com/assinafy/golang-sdk/v2"
	"github.com/assinafy/golang-sdk/v2/models"
)

func must[T any](value T, err error) T {
	if err != nil { log.Fatal(err) }
	return value
}

func findOrCreateSigner(ctx context.Context, client *assinafy.Client, email string) *models.Signer {
	for page := 1; ; page++ {
		result := must(client.Signers.List(ctx, "", &models.ListParams{Search: email, Page: page}))
		for i := range result.Data {
			signer := &result.Data[i]
			if signer.Email != nil && strings.EqualFold(*signer.Email, email) {
				return signer
			}
		}
		if page >= result.Pagination.PageCount { break }
	}
	return must(client.Signers.Create(ctx, "", &models.CreateSignerRequest{
		FullName: os.Getenv("ASSINAFY_SIGNER_NAME"), Email: &email,
	}))
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	client := must(assinafy.NewClient(assinafy.ClientOptions{
		APIKey: os.Getenv("ASSINAFY_API_KEY"), AccountID: os.Getenv("ASSINAFY_ACCOUNT_ID"),
		BaseURL: assinafy.SandboxBaseURL,
	}))
	pdf := must(os.ReadFile(os.Getenv("ASSINAFY_PDF_PATH")))
	document := must(client.Documents.Upload(ctx, "", pdf, "document.pdf", nil))
	fmt.Printf("document=%s\n", document.ID)

	signer := findOrCreateSigner(ctx, client, os.Getenv("ASSINAFY_SIGNER_EMAIL"))
	fmt.Printf("signer=%s\n", signer.ID)
	estimate := must(client.Assignments.EstimateCostWithRequest(ctx, document.ID,
		&models.EstimateAssignmentCostRequest{
			Method: models.MethodVirtual,
			Signers: []models.EstimateAssignmentCostSigner{{
				ID: signer.ID, VerificationMethod: models.VerificationMethodEmail,
			}},
		}))
	if !estimate.HasSufficientResources {
		if estimate.Message != nil { log.Fatal(*estimate.Message) }
		log.Fatal("Insufficient resources")
	}

	assignment := must(client.Assignments.Create(ctx, document.ID,
		&models.CreateAssignmentRequest{
			Method: models.MethodVirtual, MaxTotalCredits: &estimate.TotalCredits,
			IdempotencyKey: "sign-" + document.ID,
			Signers: []models.SignerReference{{
				ID: signer.ID, VerificationMethod: models.VerificationMethodEmail,
				NotificationMethods: []string{models.NotificationMethodEmail},
			}},
		}))
	fmt.Printf("assignment=%s\n", assignment.ID)

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		document = must(client.Documents.Get(ctx, document.ID))
		switch document.Status {
		case models.StatusCertificated:
			pdf = must(client.Documents.Download(ctx, document.ID, "certificated"))
			out := must(os.CreateTemp(".", "document-*-signed.pdf"))
			_, writeErr := out.Write(pdf)
			closeErr := out.Close()
			if writeErr != nil { log.Fatal(writeErr) }
			if closeErr != nil { log.Fatal(closeErr) }
			fmt.Printf("pdf=%s\n", out.Name())
			return
		case models.StatusExpired, models.StatusRejectedBySigner,
			models.StatusRejectedByUser, models.StatusFailed:
			log.Fatalf("signing ended with status %q", document.Status)
		}
		select {
		case <-ctx.Done(): log.Fatal(ctx.Err())
		case <-ticker.C:
		}
	}
}
```

Save each ID as soon as you receive it. After a lost response from `Assignments.Create`,
reuse the same document ID and `IdempotencyKey` to retrieve the assignment without a
second invitation or charge. OAuth needs both `documents:write` and `documents:read`.
Check the document before trying again without a key. Repeating the upload creates a new document.

Reuse an existing signer because email is unique within a workspace. `collect`
assignments require `metadata_ready`, page IDs and fields using 150-DPI coordinates.
The default method is `virtual`. For `collect`, check `HasSignature` and `HasInitial`
on `Signers.GetSelf`. Both images are required even without an initials field.
Upload missing files with `Signers.UploadSignatureWithReuse` using `"signature"`
and `"initial"`. After the signer confirms, set each image item's `Value` to its
field type. The document keeps the images used at signing.

For a `choice` field, supply 2–20 labels, such as
`Choices: &[]string{"Monthly", "Annual"}`. Use `Display: models.NullableValue("radio")`
for radio buttons. Submit the exact option text in `SignDocumentItem.Value`. For a
checked `checkbox`, use `JSONValue: new(json.RawMessage("true"))` with
`encoding/json`. Validate with `Fields.Validate` and the signer code.
[Fields and values](docs/API.md#choice-and-checkbox-fields).

Read tag usage with `client.Tags.WithExpand("in_use,documents_count").List(ctx, "", "")`.
To download the PAdES PDF with a completion link token, use
`client.SignerDocuments.DownloadByToken(ctx, token, true)`.

## Verification, notification, and signing

- `Email`: email notification and OTP.
- `Whatsapp`: WhatsApp notification and OTP; requires the plan feature (403 `PlanRestricted`).
- `IdDocumentFaceMatchBasic`: hosted biometric capture, a valid CPF, explicit consent,
  and workspace review when the result enters `InReview`.
- `DigitalCertificate`: ICP-Brasil A1/A3 through Web PKI, matching CPF or CNPJ, a virtual
  assignment, and the signer alone in its step; estimate the plan price before creation.

`Assignment.SigningURLs` lets email signers request their invitation; WhatsApp-only
and embedded signers may have null URLs (empty SDK strings). A signer experience uses
`GetSigningInfo`, `GetSelf`, `VerifyOTP`, `ConfirmData`, `AcceptTermsOnly`,
`UploadSignatureWithReuse`, and `Assignments.Sign`, always with the
`signer-access-code`. Biometrics use `GetIdentityVerification` and
`StartIdentityVerification`. Certificates use `StartCertificateSignature` and
`CompleteCertificateSignature`; their payloads are not in the published OpenAPI
description. `Documents.GetAsSigner`, `DownloadAsSigner`, `ThumbnailAsSigner`, and
`DownloadPageAsSigner` expose the renderings available to the signer. The SDK never
mixes signer codes with workspace credentials.

Set `RequireSignatureImage: true` on an assignment, envelope or template document
to require an image for virtual signing. This also applies to scheduled sends.
An existing image counts. On `SignatureMissing`, let the signer provide an image
through `Signers.UploadSignatureWithReuse`. Certificate signers need no image.

Set `RequireScrollToEnd: true` on an assignment to require scrolling. On a
custom page, call `GetSigningInfoWithParams` with `Expand: "require_scroll_to_end"`.
Only after the signer reaches the end, pass `models.SignOptions{ScrolledToEnd: true}`
to `Assignments.SignWithOptions`. See [batch and certificate signing](docs/API.md#scroll-requirement).

On paid plans, `HideSigners: true` hides the signers from each other and
`HideSignerCount: true` also hides how many there are. [Rules](docs/API.md#hidden-signers).
In `collect`, `FieldName` and `FieldRequired` change a field's name and requirement on that document only.

For one signer acting in two capacities, repeat the same ID with distinct
`SignAs` values in both the estimate and creation request. For `collect`, set the
capacity on each of that signer's fields. See [pricing rules](docs/API.md#one-contact-in-two-capacities).

On eligible plans, set `Reminder` to `models.ReminderDaily` or `models.ReminderWeekly` for
automatic email reminders. The signer can opt out with `Signers.StopReminders`;
manual reminders and deadline notices remain enabled.

Use `Documents.Search` with `Expand: "awaiting_certification"` to find fully signed
documents waiting for certification. In `SignerDocuments.List`, if `IsReadable` is
false, direct the signer to that document's own link. Use `PlanLimitNear` and
`PlanLimitReached` in `Users.UpdateNotificationPreferences` for plan usage emails.

Use `models.NotificationPreferenceSignerEmailFailed` for failed invitations in
user email preferences and workspace policy. Track each signature with
`signer_signed_document`. For email verification, a signer with a confirmed email
can sign from their Assinafy account without an OTP or a `signer_email_verified` event.

For one page of compact documents, use `SignerDocuments.Search` with the signer code
or `SearchPageAsWorkspace` with workspace credentials. [Filters and pagination](docs/API.md#document-filters-and-pagination).

## Approvals and signer changes

On paid plans, include `Approvers: []models.AssignmentApprover{{ID: reviewerID}}`
in the assignment estimate and creation request. Choose contacts outside the
signer list. After OTP verification, call `Signers.GetWorkflow`. For the
`approver` role, wait for the reviewer's decision and call `Signers.Approve` with
`models.SignOptions{}` or `Assignments.Decline` with a reason. Set `ScrolledToEnd: true`
only after the reviewer reaches the end. Signing starts once everyone approves.

With `AllowHandoff: true` on an assignment or envelope, offer `Signers.Handoff`
only when `Handoff` is non-nil. The signer can transfer once to a new contact.
The sender can call `Assignments.PreviewReplacement` and then
`Assignments.ReplaceSigner` with an existing contact and
`MaxTotalCredits: &preview.Credits`. In both cases, confirm the documents,
send every ID in the returned order and give a reason. On a 409, fetch and
confirm the list again. See [fields and rules](docs/API.md#approvals-handoffs-and-replacements).

## Envelopes and embedded signing

`client.Envelopes` groups up to 20 documents in one invitation, with cost estimates,
`MaxTotalCredits`, and `IdempotencyKey`. Upload, wait for `metadata_ready`, estimate,
create, and follow each document until `certificated`; download the envelope ZIP.
`client.Embed` registers HTTPS origins and creates five-minute iframe sessions for
signers with `Embedded: true` and Email or WhatsApp verification. OAuth cannot mint
these sessions. Load the returned URL without logging it; each opening needs a new session.
[Payloads and flows](docs/API.md#envelope-request-and-response-payloads).

Keyed template creation delegates validation and retry recovery to the API. `ScheduledSends`
schedules delivery, `Documents.SetWatchers` sets watchers, and `Documents.Cancel` cancels
a pending document and keeps it; see the [reference](docs/API.md#scheduled-sends-and-document-participants).

## Teams, workspace identity and contracts

`client.Teams.List` uses `teams:read`. Owners manage teams and members with
`teams:write`. To restrict visibility at upload, pass `map[string]string{"team_id": teamID}`
as metadata. Check `SigningFeatures.Teams`, then use `Documents.SetTeam`,
`Envelopes.SetTeam` or `Templates.SetTeam` (`templates:write`). Moving a template
changes the team only for documents generated from then on.
Passing `nil` as owner makes it visible workspace-wide. `Documents.DeleteIfUnassigned`
only deletes documents without an assignment, even during concurrent sends.

`Accounts.GetIdentity` and `UpdateIdentity` require the owner's key or user token.
`Accounts.Usage` reports the subscription type, features and balances.
`Users.GetSelfWithAccounts` returns the profile and each workspace's `RequireMFA` policy.
`Accounts.Update` accepts `RequireMFA: new(true)` when the owner already uses MFA.
`Accounts.UploadLogoAndGet` returns the file type, version and update time.
`AcceptLanguage` selects the API message language. With a signer code,
`Signers.SetLanguage` saves `pt-BR` or `en` for the signing page and future emails.

After upload, record terms with `Contracts.Set` and read them with `Get`. Send
`UpdatedAt` when editing and reread the terms on 409 `ContractChanged`. Use
`Related` to retrieve amendments. `Renew` and `Terminate` manage the term independently
of signing. See [teams and identity](docs/API.md#workspace-identity-and-team-payloads)
and [contracts](docs/API.md#contract-tracking-payloads).

## Document retention

Owners can read the period with `Accounts.GetDocumentRetention` and set it with
`Accounts.SetDocumentRetention`. The policy covers all eligible completed documents.
Check the hiding date with `Documents.GetRetention` and exempt a document with
`Documents.Keep`. Once hidden, use `Accounts.ListHiddenDocuments` and
`Accounts.RestoreHiddenDocument` before erasure, scheduled 30 days after hiding.
Turning off the policy leaves hidden documents scheduled for erasure.
See [periods and permissions](docs/API.md#document-retention).

## Marketplace OAuth

Use `oauth.Config` with authorization code, PKCE S256, and fresh `state` per attempt.
Validate `state` and `iss`, exchange the code immediately, save the token before use,
and connect `oauth.TokenSource` to `Client`. Refresh tokens rotate: save the new token
before exposing it, serialize refreshes per connection, and hold a storage lock across
instances. Each refresh starts a new 30-day window. Reusing a retired refresh token
ends the connection. `oauth.ErrRefreshIndeterminate` requires reconnection unless storage has a
different token saved since. To disconnect, stop calls, wait for refresh/save, revoke
the latest saved refresh token, then delete it. Validate RS256 `id_token` signatures
with the issuer JWKS; the SDK does not do that.

Request only required scopes. `offline_access` enables refresh; documents, templates,
account, webhooks, OpenID, profile, and email have separate constants. Discovery uses
`DiscoverProtectedResource` and `DiscoverAuthorizationServer`; they bind `resource`
and `issuer` without redirects. External endpoints must use HTTPS.

On a 403, `errors.InsufficientScope` can report a missing permission with an empty
scope name. Check the operation's scopes before reconnecting. `oauth.Config.UserInfo`
requires `openid` and can return `oauth.ErrCodeInsufficientScope` through `oauth.ErrorCode`.

## Webhooks and safe operation

Create an endpoint with `SigningEnabled`, persist the one-time `whsec_` secret, and
check the raw body with `NewWebhookVerifier(secret).VerifyRequest(headers, body)`.
Deduplicate by `webhook-id`, return `2xx` quickly, and process asynchronously. Rotation
invalidates the old secret; `KeepPrevious: true` allows a 24-hour overlap.
The API retries transient failures and retains seven days
of delivery history; see states, attempts, and payloads in
[docs/API.md#webhook-payloads](docs/API.md#webhook-payloads).

Do not automatically retry mutations, uploads, or notifications. Reads may use
backoff when `errors.IsRetryable` is true. Treat signing URLs, signer access codes,
tokens, and keys as credentials and never log them. Downloads return `[]byte`; write
them with restrictive permissions.

## Reference and development

- [docs/API.md](docs/API.md): 171 operations, full payloads, pagination, and binaries.
- [Go Reference](https://pkg.go.dev/github.com/assinafy/golang-sdk/v2): every exported symbol.
- [SECURITY.md](SECURITY.md): private vulnerability reporting.
- Models, contracts, fields, templates, activities, and preferences are in the
  complete reference; this README keeps the main executable flow.

```bash
go build ./... && go vet ./... && go test -race ./...
```

License: [MIT](LICENSE).
