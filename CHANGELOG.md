# Changelog

All notable changes to the Assinafy Go SDK are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [2.15.0] - 2026-12-31

### Added

- `EmbedOrigin.Resource` identifies the resource type on created and updated origins.

### Changed

- `PublicDocuments.Get` is the supported way to read a public document, including
  `PageCount` and `CreatedBy`. `GetDocument` fills only `Resource`, `ID` and `Name`.
- `oauth.Error.Code` is empty when the response carries no OAuth code, such as a
  rate-limit or gateway error.
- `Assignments.EstimateCost` requires `Signers`; `SignerIDs` alone returns
  `ErrInvalidInput` before a request.

### Fixed

- Keyed envelope creation and `Documents.CreateFromTemplate` are sent once per call
  and are never replayed automatically after a dropped connection.
- Template sends and estimates with a `DigitalCertificate` signer proceed when the
  template cannot be read, such as with an OAuth token limited to `templates:write`.
- `APIError.Message` holds the API's message when a route does not exist.
- `errors.IsRetryable` returns false for `FreePlanEmailLimitExceeded`.

## [2.14.0] - 2026-12-29

### Added

- `HideSigners` and `HideSignerCount` hide signers from each other on assignments,
  envelopes, scheduled sends and documents created from templates.
- `AssignmentField.FieldName` and `FieldRequired` set a field's name and requirement
  on one document. `AssignmentItem.FieldName` returns the name in use.
- `UpdateSignerRequest.CancelPreviousLinks` retires links that open without a code
  when a signer's email or WhatsApp number is replaced.
- `CreateAccountRequest` and `UpdateAccountRequest` accept `PrimaryColor` and `SecondaryColor`.
- `RequestOrigin.Location` describes where a document activity took place.

- `IdempotencyKey` on account, field, signer, tag and team creation, and on
  `Documents.UploadWithOptions`, recovers the created resource after a lost response.
- `Tags.ListWithParams` returns every page of tags with sorting and pagination metadata.
- `Documents.ListTagsWithExpand` returns tag usage, `Templates.List` accepts
  `Expand` for default document tags, and `WebhookDispatchListParams.Sort` orders deliveries.

### Fixed

- `SignerDocuments.RequestCertifiedCopy` and `Contracts.Renew` send an empty JSON
  object when the request body is nil.
- Template cost estimates send each signer's `Step` and `Embedded`, so the API
  applies the same signing-order and plan checks as creation.

## [2.13.0] - 2026-12-24

### Added

- `Assignments.Create` accepts a document-scoped `IdempotencyKey` to recover a
  signing request after a lost response without a second charge or invitation.
- `RequireSignatureImage` applies to virtual signing on assignments, envelopes,
  scheduled sends and documents created from templates. Use
  `Documents.EstimateCostFromTemplateWithOptions` to include it in a template estimate.
- `SignerDocuments.SearchPageAsWorkspace` returns one page with pagination metadata.
- `NotificationPreferenceSignerEmailFailed` controls invitation delivery alerts
  in user email preferences and workspace notification policy.

### Fixed

- Signer document searches honor status, method and sort. Workspace lists and
  searches accept tag filters. Slice methods follow all pages unless a page is specified.
- `errors.InsufficientScope` recognizes a 403 `InsufficientScope` response without
  a scope challenge. `oauth.Config.UserInfo` reports `oauth.ErrCodeInsufficientScope`
  when the access token lacks the required scope.

## [2.12.0] - 2026-12-22

### Added

- Assignment estimates, creation and scheduled sends accept `Approvers`.
  Verified reviewers can use `Signers.GetWorkflow` and `Signers.Approve` before signing begins.
- `AllowHandoff` on assignments and envelopes lets eligible signers transfer
  their pending invitations once through `Signers.Handoff`.
- Senders can review pending documents, channels and cost with
  `Assignments.PreviewReplacement` and choose another contact with `Assignments.ReplaceSigner`.

## [2.11.0] - 2026-12-18

### Added

- Workspace owners can read and set document retention, list and restore hidden
  documents, check hiding dates and exempt individual documents from retention.
- `Documents.Search` accepts `Expand: "awaiting_certification"`. Signer document
  lists expose `IsReadable` and hash verification returns `ErasedAt`.
- `NotificationPreferencePlanLimitNear` and `NotificationPreferencePlanLimitReached`
  control the monthly document usage emails for Free workspace owners.

## [2.10.0] - 2026-12-17

### Added

- `Templates.SetTeam` assigns a template to a team or clears its team. Templates
  expose `TeamID`, team moves report template counts and signing features include Teams.
- `RequireScrollToEnd` on direct and scheduled assignments lets signing pages
  request and submit the scroll declaration with `models.SignOptions`.
- Assignment estimates support one contact in two capacities, signing steps
  and embedded signing. Collect fields, template roles and envelope signers
  accept `SignAs`.
- `Users.GetSelfWithAccounts` returns workspace memberships. `Accounts.Update`
  accepts `RequireMFA` and `UploadLogoAndGet` returns the stored logo's metadata.

### Fixed

- Template status names such as `Ready` decode to the SDK's lowercase constants.
  Unknown statuses keep their original spelling.

## [2.9.0] - 2026-12-14

### Added

- Choice fields accept option labels and menu or radio layouts. Assignment
  items expose the options offered to the signer.
- `SignDocumentItem.JSONValue` sends checkbox booleans, numbers and explicit
  nulls. Use `Value` for text and choice labels.
- `Tags.WithExpand` requests usage flags and document, template and default
  template counts for tag lists, creation and updates.
- User profiles expose `IsMFAEnabled`. Team and workspace identity responses
  retain the resource identifier.

## [2.8.0] - 2026-12-12

### Added

- `Teams` manages workspace teams, membership and visibility for existing
  credentials. OAuth applications can request `teams:read` and `teams:write`.
- Documents and envelopes expose their team and support `SetTeam`. Template
  creation accepts `TeamID`.
- `Accounts.GetIdentity` and `UpdateIdentity` read and save the workspace's
  legal identity. `Accounts.Usage` includes subscription type and features.
- `Documents.DeleteIfUnassigned` preserves documents with an assignment.
- `ClientOptions.AcceptLanguage` selects the API message language. Users and
  signers expose their language preference.

### Fixed

- Certificate assignments accept the default virtual method when omitted.

### Security

- `Signers.SetLanguage` saves the signing page and email language using only
  the signer access code. Blank codes are rejected before sending a request.

## [2.7.0] - 2026-12-08

### Added

- Assignment and envelope creation accept daily or weekly automatic e-mail
  reminders, including scheduled delivery requests.
- `Signers.StopReminders` lets a signer disable automatic reminders while keeping
  manual reminders and deadline notices enabled.
- `CreateAssignmentRequest.CopyReceiverIDs` sends the published
  `copy_receiver_ids` field.

### Security

- Reminder opt-out sends only the signer access code and rejects an empty code
  before any request.

## [2.6.0] - 2026-12-02

### Added

- `Documents.GetAsSigner`, `DownloadAsSigner`, `ThumbnailAsSigner` and
  `DownloadPageAsSigner` expose document details and renderings authenticated by a
  signer access code.

### Security

- Signer-facing document reads omit workspace credentials and reject empty signer
  access codes before sending a request.

## [2.5.0] - 2026-11-30

### Added

- `Documents.Cancel` cancels a document out for signature or held for an
  identity review and keeps the document, its files and its history.
- `ScheduledSend.NextAttemptAt` reports when a send held by the free plan's
  daily signer e-mail limit is tried again.
- Document upload accepts DOC, DOCX and ODT files, which the API converts to PDF.

### Changed

- List page sizes default to 20 and are capped at 50, matching the API.
- OAuth requests without a configured `HTTPClient` share one connection pool.
- `SignerDocuments.Download` documents that a signer can download only the
  original; the certified copy is delivered with `RequestCertifiedCopy`.

### Removed

- `Client.Authentication` and the two-factor methods of `Client.Users`: login,
  password, two-factor, social-login and API-key operations. The SDK
  authenticates with an API key or an OAuth client, both created in the
  Assinafy app.

### Deprecated

- `SignerDocuments.DownloadPublic`, `Signers.UploadSignatureWithContentType`
  and `PublicDocuments.SendTokenWithRequest`.

### Fixed

- `errors.IsRetryable` reports false for `oauth.ErrRefreshIndeterminate`, the
  same value as `errors.ErrRefreshIndeterminate`.
- `SignerDocuments.DownloadPublic` returns the API's 302 redirect to the
  expired-link page as an `*errors.APIError` and never follows it.
- `CostEstimate.Total` keeps a zero total when encoded.
- `oauth.Token` leaves out a zero `expiry` when encoded.

### Security

- OAuth discovery rejects a URL that is not HTTPS or loopback without repeating
  it, credentials included, in the error.

## [2.4.0] - 2026-11-24

### Added

- Scheduled assignment and envelope delivery, listing, immediate execution and
  cancellation through `Client.ScheduledSends`.
- Document watchers, signing capacities, notification delivery history and
  envelope reminder cost estimates.
- `Assignments.SignAndGet` for the signer-facing assignment response.
- Request and response documentation for every operation, including
  scheduling, delivery limits and signing capacities.

### Fixed

- Data confirmation accepts the API's empty-list success while preserving legacy signer payloads.
- Signature and initial uploads accept PNG and JPEG and send the detected media type.
- Certificate pricing guidance uses the workspace's cost estimate.

### Security

- Signing-result requests use only the signer access code and reject blank codes.

## [2.3.1] - 2026-11-11

### Fixed

- Template creation with an idempotency key reaches the API without a template
  preflight, allowing recovery after template fields change.
- Certified-document integration checks accept historical records without a
  certification timestamp or signing activity history.

## [2.3.0] - 2026-11-11

### Added

- `Client.Envelopes` for multi-document invitations, estimates, idempotent creation,
  lifecycle management, activity history and ZIP downloads.
- `Client.Embed` for allowed origins and single-use embedded signing sessions.
- Workspace usage, signing-feature expansion, notification policies, push
  preferences, webhook test deliveries and secret rotation with a grace period.
- Signer branding, certified-copy requests, token downloads and resend operations.
- Credit spending ceilings, template idempotency keys, embedded signer settings,
  envelope filters and expansions, signed page renders and certification timestamps.
- Typed credit-ceiling error amounts, closed signer-session details and unlimited
  document balances. The API reference describes all 147 published operations.

### Fixed

- Client construction supports applications that wrap the default HTTP transport.
- Unlimited document balances retain JSON null and distinguish it from zero.

### Security

- Single-use embed exchanges disable HTTP body replay, including after a stream reset.
- Transport errors redact embed and download tokens carried in URL paths.
- Token downloads retain redirect status without following expired-link pages or
  exposing their bearer tokens in error messages or Location headers.
- Signer branding and certified-copy methods send only the signer access code;
  token-based operations omit workspace credentials.

## [2.2.0] - 2026-11-02

### Added

- `Signers.VerifyOTP` submits the one-time code delivered by email or WhatsApp.
  `VerifyEmail` remains available as a deprecated alias.

### Changed

- The Portuguese and English integration guides provide a compact executable
  PDF-to-certified-document flow and direct detailed payload users to `docs/API.md`.

### Fixed

- WhatsApp notification timestamps are documented as date-time values while the
  decoder continues to accept numeric timestamps sent by some deployments.

### Security

- API and OAuth request origins require HTTPS, with plain HTTP limited to loopback
  development fixtures.
- Protected-resource discovery requires the returned resource identifier to match
  the requested API root.
- OAuth discovery refuses redirects before accepting authorization-server metadata.
- Missing URLs in discovered OAuth metadata cannot inherit production endpoints.
- Standard Webhooks verification requires the documented `whsec_` secret prefix.

## [2.1.0] - 2026-10-28

### Added

- Contract lifecycle management through `Client.Contracts`: list, read, set,
  related instruments, renewal and termination, with nullable updates, exact
  decimal amounts, concurrency preconditions and typed contract/amendment payloads.
- `APIError.Code` and `APIError.Errors` retain conflict and field-validation details.
- `Documents.ActivitiesWithParams` exposes activity pagination and sort order.
- Template signer contact fields, document verification links and contract presence,
  account webhook limits, webhook hold/retry details and contract email preferences.

### Fixed

- Assignment listing selects the workspace using `ListParams.AccountID` or the
  configured account ID.
- Certificate cost estimates accept the optional method when omitted.
- Certificate template validation permits editor-only fields and ignores
  verification settings on copy-receiver roles.
- Unlimited resend credit balances retain JSON null and expose
  `CostEstimate.CreditBalanceUnlimited`.

### Security

- OAuth userinfo calls refuse redirects to keep bearer tokens on their endpoint.
- Transport errors redact query credentials from malformed redirect messages
  while preserving their underlying causes for error inspection.

## [2.0.1] - 2026-10-19

### Fixed

- `DigitalCertificate` signers require virtual assignments. Direct assignment
  creation and estimates reject another method locally, while template creation
  and estimates reject templates with placed fields. Callers can match the stable
  `errors.ErrDigitalCertificateRequiresVirtual` sentinel, which also wraps
  `errors.ErrInvalidInput`.

## [2.0.0] - 2026-10-16

### Changed

- The module path is `github.com/assinafy/golang-sdk/v2`. Use `/v2` in all
  SDK imports and install with `go get github.com/assinafy/golang-sdk/v2`.

## [1.11.0] - 2026-10-16

### Added

- Identity-document verification with `IdDocumentFaceMatchBasic`: signer status
  and consent-based capture sessions, account review summaries, evidence image
  downloads, and approval or rejection decisions, with typed request and response
  payloads. `StatusPendingIdentityReview` identifies documents awaiting review.
- `WebhookEndpoint.Secret` retains the signing secret returned when creating a
  signed endpoint. OAuth applications must store it from that response.
- `Webhooks.ListEndpointsByURL` and `DeleteEndpointByURL` select an endpoint by
  its exact registered URL.

### Fixed

- `UpdateWebhookEndpointRequest.Events` sends an empty non-nil slice as `[]` to
  clear the event selection; nil leaves it unchanged.
- Certificate verification documentation states the 0.5-credit signature fee
  plus the notification cost.

### Security

- OAuth discovery rejects a missing or mismatched metadata issuer with
  `ErrIssuerMismatch` before returning authorization-server endpoints.

## [1.10.1] - 2026-10-11

### Added

- `(*errors.APIError).RateLimit()` and `errors.ParseRateLimit` return the
  `X-Rate-Limit-Limit`, `X-Rate-Limit-Remaining` and `X-Rate-Limit-Reset` quota and
  the `Retry-After` delay of a `429 Too Many Requests` as `errors.RateLimit`.
  `oauth.Error` has the same `RateLimit()` method.
- `SignerDocuments.ListAsWorkspace` and `SignerDocuments.SearchAsWorkspace` read a
  signer's documents with the workspace API key or bearer token.
- `SignerDocuments.DownloadPublic` downloads a signer's document artifact with no
  credential, as the API contract declares for that operation.
- `models.Signer.GovernmentID` and `models.CreateSignerRequest.GovernmentID`
  (`government_id`, a CPF or CNPJ).
- `models.SendTokenChannelEmail`.

### Changed

- `PublicDocuments.SendToken`, `SendTokenWithRequest` and `SendTokenByEmail` send
  the required `{"channel": "email", "recipient": "<signer email>"}` body.
  `SendToken` returns the `{document, channel, recipient}` result. A nil body, an
  empty recipient or a channel other than `email` is rejected with
  `errors.ErrInvalidInput`. `SendDocumentTokenRequest.Email` is an alias for
  `Recipient` and is sent as `recipient`, never as the `email` property the API
  rejects.
- `Assignments.ResetExpirationWithRequest` always sends `expires_at`, which the API
  requires: a nil `ExpiresAt` sends `null` and removes the expiration.
  `ResetExpiration` behaves the same way and is supported.
- `models.PublicDocumentInfo.PageCount` decodes `page_count` from a JSON integer,
  as the contract declares, or from a string.

### Security

- Every method that takes a signer access code sends only that code, never the API
  key or bearer token, and rejects an empty code with `errors.ErrInvalidInput`
  before any request is sent:
  - `Fields.Validate` and `Fields.ValidateMultiple` with an empty code return
    `errors.ErrInvalidInput`; use `ValidateAuthenticated` and
    `ValidateMultipleAuthenticated` for workspace access.
  - `SignerDocuments.Download` requires a code; call `DownloadPublic` to download
    without one.
