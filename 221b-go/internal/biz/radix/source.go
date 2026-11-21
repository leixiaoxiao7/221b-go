package radix

import "context"

// SearchQuery is a fixture lookup.
type SearchQuery struct {
	CaseID, Name, NameLang, IDNoHash, CompanyNo string
	Kinds                                       []string
}

// Hit is one external record.
type Hit struct {
	HitID, Kind, Title, Date, Counterparty, Relation, Source, SourceID string
}

// Source looks up hits. An outage returns RADIX_UNAVAILABLE, not an empty slice.
type Source interface {
	Search(ctx context.Context, req SearchQuery) ([]Hit, error)
	Get(ctx context.Context, hitID string) (Hit, bool, error)
}
