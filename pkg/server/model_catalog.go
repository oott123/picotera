package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"picotera/pkg/contract"
	"picotera/pkg/db"
	"picotera/pkg/errorx"
	"picotera/pkg/logx"
)

// modelCatalog is the document served by GET /api/unified/v1/models and by
// modelList-type endpoints: the available models with their metadata, pricing
// and the endpoints able to serve them, plus a description of each referenced
// endpoint and the exchange rates the prices need.
type modelCatalog struct {
	Object        string                 `json:"object"`
	Data          []modelCatalogEntry    `json:"data"`
	Endpoints     []modelCatalogEndpoint `json:"endpoints"`
	ExchangeRates map[string]float64     `json:"exchange_rates"`
}

// modelCatalogEntry's metadata keys follow the catalog's naming; an unknown one
// is omitted.
type modelCatalogEntry struct {
	ID              string   `json:"id"`
	Object          string   `json:"object"`
	ContextTokens   *int32   `json:"context_tokens,omitempty"`
	MaxInputTokens  *int32   `json:"max_input_tokens,omitempty"`
	MaxOutputTokens *int32   `json:"max_output_tokens,omitempty"`
	InputModalities []string `json:"input_modalities,omitempty"`
	// ReasoningEfforts keeps [] (no reasoning effort) apart from unknown.
	ReasoningEfforts       *[]string            `json:"reasoning_efforts,omitempty"`
	DefaultReasoningEffort *string              `json:"default_reasoning_effort,omitempty"`
	Pricing                *modelCatalogPricing `json:"pricing,omitempty"`
	// Endpoints lists the paths serving this model in gateway candidate order
	// (see orderModelEndpoints).
	Endpoints []string `json:"endpoints"`
}

type modelCatalogPricing struct {
	Currency string                    `json:"currency"`
	Tiers    []modelCatalogPricingTier `json:"tiers"`
}

// modelCatalogPricingTier mirrors contract.PricingTier in snake_case.
type modelCatalogPricingTier struct {
	MinInputTokens    int64   `json:"min_input_tokens"`
	Input             float64 `json:"input"`
	Output            float64 `json:"output"`
	CacheRead         float64 `json:"cache_read"`
	CacheWrite        float64 `json:"cache_write"`
	CacheWrite1H      float64 `json:"cache_write_1h"`
	ImplicitCacheRead float64 `json:"implicit_cache_read"`
}

type modelCatalogEndpoint struct {
	Path        string `json:"path"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	PrefixMatch bool   `json:"prefix_match"`
	// BasePath is the path part of the base URL an official SDK needs to reach
	// this endpoint; nil when the endpoint can't be reached that way.
	BasePath *string `json:"base_path"`
}

// handleUnifiedModels serves the model catalog on the fixed unified route.
func (s *Server) handleUnifiedModels(w http.ResponseWriter, r *http.Request) {
	r.Body.Close()
	s.serveModelCatalog(w, r, s.authenticateGatewayClient(r.Context(), r))
}

// serveModelCatalog writes the model catalog document. auth is the API-key
// check the caller already ran. No request row is recorded.
func (s *Server) serveModelCatalog(w http.ResponseWriter, r *http.Request, auth clientAuth) {
	if !auth.ok() {
		handleGatewayErr(w, auth.Err)
		return
	}

	catalog, err := buildModelCatalog(r.Context(), s.queries)
	if err != nil {
		logx.WithContext(r.Context()).WithError(err).Error("model catalog query failed")
		writeGatewayError(w, http.StatusInternalServerError, "failed to query models", errorx.InternalError.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(catalog)
}

func buildModelCatalog(ctx context.Context, q db.Querier) (*modelCatalog, error) {
	models, err := q.ListAvailableModels(ctx)
	if err != nil {
		return nil, fmt.Errorf("list available models: %w", err)
	}
	routes, err := q.ListAvailableModelRoutes(ctx)
	if err != nil {
		return nil, fmt.Errorf("list available model routes: %w", err)
	}
	endpointRows, err := q.GetEndpoints(ctx)
	if err != nil {
		return nil, fmt.Errorf("get endpoints: %w", err)
	}
	rateRows, err := q.GetExchangeRates(ctx)
	if err != nil {
		return nil, fmt.Errorf("get exchange rates: %w", err)
	}

	endpoints := make(map[string]db.Endpoint, len(endpointRows))
	for _, e := range endpointRows {
		endpoints[e.Path] = e
	}
	modelEndpoints := orderModelEndpoints(routes, endpoints)

	catalog := &modelCatalog{
		Object:        "list",
		Data:          make([]modelCatalogEntry, len(models)),
		Endpoints:     []modelCatalogEndpoint{},
		ExchangeRates: map[string]float64{},
	}
	referenced := map[string]bool{}
	currencies := map[string]bool{}
	for i, m := range models {
		pricing, err := contract.PricingFromJSONB(m.Pricing)
		if err != nil {
			return nil, fmt.Errorf("model %q: decode pricing: %w", m.Name, err)
		}
		paths := modelEndpoints[m.Name]
		if paths == nil {
			paths = []string{}
		}
		for _, p := range paths {
			referenced[p] = true
		}
		entry := newModelCatalogEntry(m, paths)
		if pricing != nil {
			entry.Pricing = toCatalogPricing(pricing)
			currencies[pricing.Currency] = true
		}
		catalog.Data[i] = entry
	}

	for path := range referenced {
		e := endpoints[path]
		catalog.Endpoints = append(catalog.Endpoints, modelCatalogEndpoint{
			Path:        e.Path,
			Name:        e.Name,
			Type:        contract.FromEndpointType(e.EndpointType),
			PrefixMatch: e.PrefixMatch,
			BasePath:    endpointBasePath(e),
		})
	}
	slices.SortFunc(catalog.Endpoints, func(a, b modelCatalogEndpoint) int {
		return strings.Compare(a.Path, b.Path)
	})

	for i := range rateRows {
		if !currencies[rateRows[i].Code] {
			continue
		}
		view, err := contract.ToExchangeRateView(&rateRows[i])
		if err != nil {
			return nil, err
		}
		catalog.ExchangeRates[view.Code] = view.UnitsPerUsd
	}
	return catalog, nil
}

// newModelCatalogEntry builds a model's entry without its pricing.
func newModelCatalogEntry(m db.ListAvailableModelsRow, paths []string) modelCatalogEntry {
	entry := modelCatalogEntry{
		ID:                     m.Name,
		Object:                 "model",
		ContextTokens:          pgInt4ToPtr(m.ContextTokens),
		MaxInputTokens:         pgInt4ToPtr(m.MaxInputTokens),
		MaxOutputTokens:        pgInt4ToPtr(m.MaxOutputTokens),
		InputModalities:        m.InputModalities,
		DefaultReasoningEffort: pgTextToPtr(m.DefaultReasoningEffort),
		Endpoints:              paths,
	}
	if m.ReasoningEfforts != nil {
		entry.ReasoningEfforts = &m.ReasoningEfforts
	}
	return entry
}

func toCatalogPricing(p *contract.Pricing) *modelCatalogPricing {
	tiers := make([]modelCatalogPricingTier, len(p.Tiers))
	for i, t := range p.Tiers {
		tiers[i] = modelCatalogPricingTier{
			MinInputTokens:    t.MinInputTokens,
			Input:             t.Input,
			Output:            t.Output,
			CacheRead:         t.CacheRead,
			CacheWrite:        t.CacheWrite,
			CacheWrite1H:      t.CacheWrite1H,
			ImplicitCacheRead: t.ImplicitCacheRead,
		}
	}
	return &modelCatalogPricing{Currency: p.Currency, Tiers: tiers}
}

// catalogEndpointTypeRank orders the protocols one provider exposes for the
// same model: the more capable protocol first. Unlisted types sort last. Its
// keys are also the generation types endpointBasePath considers.
var catalogEndpointTypeRank = map[int32]int{
	contract.EndpointType_AnthropicMessages:           0,
	contract.EndpointType_OpenAIResponses:             1,
	contract.EndpointType_OpenAIChatCompletions:       2,
	contract.EndpointType_GeminiStreamGenerateContent: 3,
	contract.EndpointType_GeminiGenerateContent:       4,
}

func catalogTypeRank(t int32) int {
	if rank, ok := catalogEndpointTypeRank[t]; ok {
		return rank
	}
	return len(catalogEndpointTypeRank)
}

// orderModelEndpoints groups routes by model and returns each model's endpoint
// paths in gateway candidate order. A path served by several providers takes
// the provider the gateway would try first; paths are then sorted by that
// provider (compareCandidateOrder), endpoint type (catalogEndpointTypeRank)
// and path. Paths missing from endpoints are skipped.
func orderModelEndpoints(routes []db.ListAvailableModelRoutesRow, endpoints map[string]db.Endpoint) map[string][]string {
	type key struct{ model, path string }
	best := map[key]db.ListAvailableModelRoutesRow{}
	for _, r := range routes {
		if _, ok := endpoints[r.EndpointPath]; !ok {
			continue
		}
		k := key{r.ModelName, r.EndpointPath}
		cur, ok := best[k]
		if !ok || compareCandidateOrder(r.ProviderID, r.EntryPriority, r.ProviderPriority, cur.ProviderID, cur.EntryPriority, cur.ProviderPriority) < 0 {
			best[k] = r
		}
	}

	grouped := map[string][]db.ListAvailableModelRoutesRow{}
	for _, r := range best {
		grouped[r.ModelName] = append(grouped[r.ModelName], r)
	}
	out := make(map[string][]string, len(grouped))
	for model, rows := range grouped {
		slices.SortFunc(rows, func(a, b db.ListAvailableModelRoutesRow) int {
			if c := compareCandidateOrder(a.ProviderID, a.EntryPriority, a.ProviderPriority, b.ProviderID, b.EntryPriority, b.ProviderPriority); c != 0 {
				return c
			}
			ta := catalogTypeRank(endpoints[a.EndpointPath].EndpointType)
			tb := catalogTypeRank(endpoints[b.EndpointPath].EndpointType)
			if ta != tb {
				return ta - tb
			}
			return strings.Compare(a.EndpointPath, b.EndpointPath)
		})
		paths := make([]string, len(rows))
		for i, r := range rows {
			paths[i] = r.EndpointPath
		}
		out[model] = paths
	}
	return out
}

// catalogSDKSuffixes maps the generation types an SDK reaches by appending a
// fixed suffix to its base URL, with the model carried in the body.
var catalogSDKSuffixes = map[int32]string{
	contract.EndpointType_AnthropicMessages:     "/v1/messages",
	contract.EndpointType_OpenAIResponses:       "/responses",
	contract.EndpointType_OpenAIChatCompletions: "/chat/completions",
}

// geminiEndpointPathRe matches `<base>/models/{x}:<method>`.
var geminiEndpointPathRe = regexp.MustCompile(`^(.*)/models/\{([A-Za-z_][A-Za-z0-9_]*)\}:(generateContent|streamGenerateContent)$`)

// endpointBasePath returns the path part of the base URL an official SDK would
// use to reach e, or nil when e is not a generation endpoint or its path does
// not follow the SDK's layout. "" is the origin root.
func endpointBasePath(e db.Endpoint) *string {
	if _, ok := catalogEndpointTypeRank[e.EndpointType]; !ok {
		return nil
	}
	if e.PrefixMatch {
		return &e.Path
	}

	var base string
	switch e.EndpointType {
	case contract.EndpointType_GeminiGenerateContent, contract.EndpointType_GeminiStreamGenerateContent:
		m := geminiEndpointPathRe.FindStringSubmatch(e.Path)
		if m == nil {
			return nil
		}
		method := "generateContent"
		if e.EndpointType == contract.EndpointType_GeminiStreamGenerateContent {
			method = "streamGenerateContent"
		}
		if m[3] != method || e.ModelPath != "{"+m[2]+"}" {
			return nil
		}
		base = m[1]
	default:
		suffix := catalogSDKSuffixes[e.EndpointType]
		if e.ModelPath != "model" || !strings.HasSuffix(e.Path, suffix) {
			return nil
		}
		base = strings.TrimSuffix(e.Path, suffix)
	}
	if strings.ContainsAny(base, "{}") {
		return nil
	}
	return &base
}
