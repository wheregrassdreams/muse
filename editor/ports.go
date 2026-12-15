package editor

import "github.com/wheregrassdreams/tarn/editor/ports"

// Public aliases for the optional domain extension contracts in
// [github.com/wheregrassdreams/tarn/editor/ports]. Hosts may use either
// package; the contracts themselves contain no Tarn domain types.
type (
	SourceFilter        = ports.SourceFilter
	SourceSpan          = ports.SourceSpan
	WikiLinkProvider    = ports.WikiLinkProvider
	WikiSuggestion      = ports.WikiSuggestion
	LinkResolver        = ports.LinkResolver
	LinkTargetState     = ports.LinkTargetState
	SuggestionRanker    = ports.SuggestionRanker
	SuggestionCandidate = ports.SuggestionCandidate
	RankedSuggestion    = ports.RankedSuggestion
	FileKindResolver    = ports.FileKindResolver
)

// Link target states accepted by LinkResolver.TargetState.
const (
	LinkTargetUnknown = ports.LinkTargetUnknown
	LinkTargetValid   = ports.LinkTargetValid
	LinkTargetInvalid = ports.LinkTargetInvalid
)
