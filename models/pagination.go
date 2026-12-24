package models

const (
	defaultPage    = 1
	defaultPerPage = 20
	maxPerPage     = 50
)

// PaginationMeta is read from the X-Pagination-* response headers.
type PaginationMeta struct {
	// CurrentPage is the one-based page returned by the API.
	CurrentPage int
	// TotalCount is the number of matching records across all pages.
	TotalCount int
	// PageCount is the number of available pages.
	PageCount int
	// PerPage is the page size reported by the API.
	PerPage int
}

// ListParams covers the query parameters supported by paginated list endpoints.
// Not every field applies to every endpoint. Page/PerPage are shared; consult
// each resource method before using compatibility filters on another route.
type ListParams struct {
	// AccountID selects the workspace for AssignmentResource.List. Empty uses
	// the client's default, or the OAuth token's workspace when no default is set.
	// Other resource methods take their account ID as an argument and ignore it.
	AccountID string
	// Expand accepts awaiting_certification for Documents.Search.
	Expand string
	// EnvelopeID limits workspace or signer document lists/searches to members
	// of one envelope. Other resource methods ignore it.
	EnvelopeID string
	// Page is one-based. Zero starts at page 1 and lets signer document
	// searches that return slices follow all matching pages.
	Page int
	// PerPage defaults to 20. Most lists cap it at 50. ListHiddenDocuments accepts 100.
	PerPage int
	// Search is an optional endpoint-specific text query.
	Search string
	// Sort is an optional endpoint-specific sort expression.
	Sort string
	// Status filters documents or templates. Document lists and searches
	// accept comma-separated statuses and match any of them.
	Status string
	// Method is an optional assignment-method filter such as "virtual" or "collect".
	Method string
	// Tags filters by tag ID with AND semantics (a record must carry all of
	// them). Applies to documents and templates with workspace credentials.
	Tags []string
}

// SetDefaults normalises Page/PerPage and clamps PerPage to 50.
func (p *ListParams) SetDefaults() {
	p.Page, p.PerPage = paginationDefaults(p.Page, p.PerPage)
}

func paginationDefaults(page, perPage int) (int, int) {
	if perPage <= 0 {
		perPage = defaultPerPage
	}
	return max(page, defaultPage), min(perPage, maxPerPage)
}

// PaginatedResult bundles a list response with its pagination metadata.
type PaginatedResult[T any] struct {
	// Data contains the records in the current response page.
	Data []T
	// Pagination contains values decoded from the X-Pagination-* headers.
	Pagination PaginationMeta
}
