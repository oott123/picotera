package jsx

import "encoding/json"

// EndpointSummary is the JS-visible projection of an endpoint (ctx.endpoint).
// Used for both database-backed gateway endpoints and unified route virtual
// endpoints. EndpointType is the format enum — distinct from ctx.endpointType
// ("gateway" | "unified"), which is the routing shape.
type EndpointSummary struct {
	Name                string `json:"name"`
	Path                string `json:"path"`
	ModelPath           string `json:"modelPath"`
	CredentialsResolver int32  `json:"credentialsResolver"`
	EndpointType        int32  `json:"endpointType"`
}

// ModelMetadata is the routed model's configured limits, modalities and
// reasoning efforts; null is unknown.
type ModelMetadata struct {
	ContextTokens   *int32   `json:"contextTokens"`
	MaxInputTokens  *int32   `json:"maxInputTokens"`
	MaxOutputTokens *int32   `json:"maxOutputTokens"`
	InputModalities []string `json:"inputModalities"`
	// ReasoningEfforts is null when unknown and [] when the model takes no
	// reasoning effort.
	ReasoningEfforts       []string `json:"reasoningEfforts"`
	DefaultReasoningEffort *string  `json:"defaultReasoningEffort"`
}

// ModelSummary is the JS-visible projection of the routed model (ctx.routedModel).
// Only the layer-specific annotation map, the canonical name and the metadata
// are exposed; pricing stays out, and the merged convenience map lives at
// ctx.annotations.
type ModelSummary struct {
	Name        string            `json:"name"`
	Annotations map[string]string `json:"annotations"`
	ModelMetadata
}

// RequestShape is the JS-visible shape of the incoming client request
// (ctx.request). It carries no body field: ctx.request.body is installed
// separately by the session as a lazy Proxy over the Go-side body tree (see
// Session.SetClientBody), so a large body a hook never reads never crosses into
// QuickJS.
type RequestShape struct {
	Path    string              `json:"path"`
	Method  string              `json:"method"`
	Headers map[string][]string `json:"headers"`
	Model   string              `json:"model"`
	// PathVars holds path variables extracted from the matched endpoint pattern
	// (e.g. {model} in /v1beta/models/{model}:generateContent). Omitted when
	// the endpoint has no variables.
	PathVars map[string]string `json:"pathVars,omitempty"`
}

// ApiKeySummary is the JS-visible shape of the API key that authorized the
// inbound request (ctx.apiKey). The raw key string is intentionally omitted.
type ApiKeySummary struct {
	ID          int32             `json:"id"`
	Name        string            `json:"name"`
	Annotations map[string]string `json:"annotations"`
	Disabled    bool              `json:"disabled"`
}

// UserSummary is the JS-visible shape of the authenticated user that owns the
// API key (ctx.user). Constant for the lifetime of the request. Credentials and
// other sensitive fields are intentionally omitted.
type UserSummary struct {
	ID          int64             `json:"id"`
	Name        string            `json:"name"`
	Annotations map[string]string `json:"annotations"`
	IsAdmin     bool              `json:"isAdmin"`
}

// ProviderSummary is the JS-visible shape of a provider (ctx.provider and
// CandidateView.Provider). Credentials are intentionally omitted for security.
type ProviderSummary struct {
	ID          int32             `json:"id"`
	Name        string            `json:"name"`
	Priority    int32             `json:"priority"`
	Annotations map[string]string `json:"annotations"`
	Disabled    bool              `json:"disabled"`
}

// ProviderModel is the resolved single-endpoint model configuration for the
// current candidate (ctx.providerModel and CandidateView.ProviderModel).
// Endpoint is the resolved single endpoint path (singular) — distinct from
// ProviderModelEntry, the configuration item with an Endpoints (plural) list.
type ProviderModel struct {
	Name              string            `json:"name"`
	UpstreamModelName string            `json:"upstreamModelName"`
	Endpoint          string            `json:"endpoint"`
	Priority          int32             `json:"priority"`
	Annotations       map[string]string `json:"annotations"`
	UpstreamFormat    string            `json:"upstreamFormat"` // only meaningful for unified
}

// LastError describes the outcome of the previous upstream attempt
// (ctx.attempt.lastError). Null on the first attempt.
type LastError struct {
	ProviderID int    `json:"providerId"`
	StatusCode int    `json:"statusCode"`
	Message    string `json:"message"`
}

// AttemptState is the per-attempt state (ctx.attempt). Re-patched before every
// attempt.
type AttemptState struct {
	CurrentRetryCount int        `json:"currentRetryCount"`
	TotalAttemptCount int        `json:"totalAttemptCount"`
	LastError         *LastError `json:"lastError"`
}

// CandidateView is the waterfall value element for the sortProviders hook: a
// (provider, providerModel) pair plus the per-candidate merged annotation map.
type CandidateView struct {
	Provider      ProviderSummary   `json:"provider"`
	ProviderModel ProviderModel     `json:"providerModel"`
	Annotations   map[string]string `json:"annotations"`
}

// BeforeRequestDecision is the waterfall value for the beforeRequest hook.
// UpstreamModel, when non-empty, replaces the upstream model name for this
// attempt.
type BeforeRequestDecision struct {
	Next          bool   `json:"next"`
	Delay         int    `json:"delay"`
	UpstreamModel string `json:"upstreamModel"`
}

// PendingRequestShape is the waterfall value for the rewriteRequest hook: the
// upstream request about to be sent. Body never crosses the JSON boundary
// (json:"-"): on input it is always nil — the session installs pending.body as
// a lazy Proxy over the Go-side body tree — and on output it carries the final
// upstream body bytes directly (nil means "fall back to the pre-hook bytes").
type PendingRequestShape struct {
	URL     string              `json:"url"`
	Method  string              `json:"method"`
	Headers map[string][]string `json:"headers"`
	Body    []byte              `json:"-"`
}

// UpstreamErrorView is the waterfall input for the afterUpstreamError hook. It
// describes an upstream attempt that just failed. StatusCode is the upstream's
// original HTTP status (0 for connection/build failures with no response).
// Streamed is true when the client response already started streaming (an
// in-stream SSE error), in which case Break in the decision is ignored.
type UpstreamErrorView struct {
	Break      bool   `json:"break"`
	StatusCode int    `json:"statusCode"`
	Message    string `json:"message"`
	Streamed   bool   `json:"streamed"`
}

// AfterUpstreamErrorDecision is the waterfall output for the afterUpstreamError
// hook. Break (only honored when streamed=false) interrupts the gateway request
// and writes a downstream response: StatusCode<=0 follows the upstream's
// original status; Message=="" follows the upstream's original body.
type AfterUpstreamErrorDecision struct {
	Break      bool   `json:"break"`
	StatusCode int    `json:"statusCode"`
	Message    string `json:"message"`
}

// ResponseShape is the waterfall value for the beforeMetaRequest hook: a
// complete downstream response authored by a script, short-circuiting the
// upstream attempt loop. Body never crosses the JSON boundary (json:"-"): it is
// handed back out-of-band and carries the final response bytes (nil = empty
// body).
type ResponseShape struct {
	StatusCode int                 `json:"statusCode"`
	Headers    map[string][]string `json:"headers"`
	Body       []byte              `json:"-"`
	Tokens     *ResponseTokens     `json:"tokens"`
}

// ResponseTokens is the optional usage block of ResponseShape. A nil field means
// the script did not report that counter and the column stays NULL.
type ResponseTokens struct {
	InputTokens        *int32 `json:"inputTokens,omitempty"`
	OutputTokens       *int32 `json:"outputTokens,omitempty"`
	CacheReadTokens    *int32 `json:"cacheReadTokens,omitempty"`
	CacheWriteTokens   *int32 `json:"cacheWriteTokens,omitempty"`
	CacheWrite1hTokens *int32 `json:"cacheWrite1hTokens,omitempty"`
}

// OutboundProfile is the waterfall value for the beforeTransform hook: the
// axonhub outbound transformer selection for a unified gateway attempt.
type OutboundProfile struct {
	Type   string         `json:"type"`
	Config map[string]any `json:"config"`
}

// ProviderModelEntry is the waterfall value element for the
// rewriteProviderModels hook (the configuration item, Endpoints plural). It
// mirrors the JSON shape of contract.ProviderModelEntry. Declared here to
// avoid a reverse dependency from jsx → contract.
type ProviderModelEntry struct {
	Model             string            `json:"model"`
	UpstreamModelName string            `json:"upstreamModelName,omitempty"`
	Endpoints         []string          `json:"endpoints,omitempty"`
	Priority          int32             `json:"priority,omitempty"`
	Annotations       map[string]string `json:"annotations,omitempty"`
	Disabled          bool              `json:"disabled,omitempty"`
}

// ToolUsageEntry is one tool's usage as the getToolUsageCost hook sees it. It
// mirrors the JSON shape of server.ToolUsageEntry / contract.ToolUsageEntryView.
// Declared here to avoid a reverse dependency from jsx → server/contract.
type ToolUsageEntry struct {
	Name         string `json:"name"`
	Model        string `json:"model,omitempty"`
	NumRequests  int64  `json:"numRequests,omitempty"`
	InputTokens  int64  `json:"inputTokens,omitempty"`
	OutputTokens int64  `json:"outputTokens,omitempty"`
	NumImages    int64  `json:"numImages,omitempty"`
}

// ToolUsageCostView is both the input and the output of the getToolUsageCost
// hook: extracted tool usage plus the cost to record for it. A nil ToolCost
// (which requires an empty ToolCostCurrency) writes both cost columns as NULL.
type ToolUsageCostView struct {
	ToolUsage []ToolUsageEntry `json:"toolUsage"`
	// UsageRaw / ToolUsageRaw are the upstream's own usage / tool_usage objects,
	// verbatim. Read-only: the hook's result is rebuilt from toolUsage /
	// toolCost / toolCostCurrency alone, so returning them changes nothing.
	// null when the upstream reported none.
	UsageRaw         json.RawMessage `json:"usageRaw"`
	ToolUsageRaw     json.RawMessage `json:"toolUsageRaw"`
	ToolCost         *float64        `json:"toolCost"`
	ToolCostCurrency string          `json:"toolCostCurrency"`
}

// RequestRef is the JS-visible identity of a request row (ctx.metaRequest and
// ctx.upstreamRequest). It carries no annotation map — scripts write annotations
// through picotera.request.setAnnotation(id, key, value) instead.
type RequestRef struct {
	ID     string `json:"id"`
	SpanID string `json:"spanId"`
	// ParentSpanID is the inbound session header; null when absent.
	ParentSpanID *string `json:"parentSpanId"`
	// TraceID is traces.id; null when no trace exists (no parentSpanId, or the
	// upsert failed).
	TraceID *string `json:"traceId"`
}

// RequestFinishedView is the input to the requestFinished hook: the meta row's
// terminal state, accumulated in memory (never read back from the database).
// Fields that never happened are zero (e.g. a pure-failure path has no tokens,
// cost, or providerId). ToolUsage is the one exception to "zero": it is always
// an array, empty when the upstream reported no tool usage, so a script can
// iterate it unconditionally.
//
// ToolUsage / ToolCost / ToolCostCurrency are whatever getToolUsageCost
// committed — it runs before the row is written and this hook after.
type RequestFinishedView struct {
	RequestID          string  `json:"requestId"`
	StatusCode         int32   `json:"statusCode"`
	FinishReason       int32   `json:"finishReason"`
	ErrorMessage       string  `json:"errorMessage"`
	TimeSpentMs        int32   `json:"timeSpentMs"`
	TtftMs             int32   `json:"ttftMs"`
	InputTokens        int32   `json:"inputTokens"`
	OutputTokens       int32   `json:"outputTokens"`
	CacheReadTokens    int32   `json:"cacheReadTokens"`
	CacheWriteTokens   int32   `json:"cacheWriteTokens"`
	CacheWrite1hTokens int32   `json:"cacheWrite1hTokens"`
	ModelCost          float64 `json:"modelCost"`
	ModelCostCurrency  string  `json:"modelCostCurrency"`
	ToolCost           float64 `json:"toolCost"`
	ToolCostCurrency   string  `json:"toolCostCurrency"`
	ProviderID         int32   `json:"providerId"`
	Model              string  `json:"model"`
	UpstreamModel      string  `json:"upstreamModel"`
	// ToolUsage carries the exact bytes written to the request row's tool_usage
	// column, inlined verbatim into the hook's initializer — so the script sees
	// a real JS array and this layer needs no entry type of its own.
	ToolUsage json.RawMessage `json:"toolUsage"`
	// UsageRaw / ToolUsageRaw are the upstream's own usage / tool_usage objects
	// as recorded on the row, inlined the same way. Unlike ToolUsage they are
	// null rather than empty when the upstream reported none — the raw columns
	// are only written on the success paths, so a failed request always sees
	// null. Both come from the same in-memory snapshot as the rest of the view.
	UsageRaw     json.RawMessage `json:"usageRaw"`
	ToolUsageRaw json.RawMessage `json:"toolUsageRaw"`
}

// ContextPatch is the Go-side patch applied to globalThis.ctx. Only non-nil
// pointer fields are shallow-merged (Object.assign) onto the persistent ctx,
// preserving any custom fields the scripts attached.
type ContextPatch struct {
	EndpointType     *string            `json:"endpointType,omitempty"`
	Endpoint         *EndpointSummary   `json:"endpoint,omitempty"`
	RequestModel     *string            `json:"requestModel,omitempty"`
	RoutedModel      *ModelSummary      `json:"routedModel,omitempty"`
	Request          *RequestShape      `json:"request,omitempty"`
	ApiKey           *ApiKeySummary     `json:"apiKey,omitempty"`
	User             *UserSummary       `json:"user,omitempty"`
	Provider         *ProviderSummary   `json:"provider,omitempty"`
	ProviderModel    *ProviderModel     `json:"providerModel,omitempty"`
	Attempt          *AttemptState      `json:"attempt,omitempty"`
	MetaRequest      *RequestRef        `json:"metaRequest,omitempty"`
	Annotations      *map[string]string `json:"annotations,omitempty"`
	Stream           *bool              `json:"stream,omitempty"`
	SourceFormat     *string            `json:"sourceFormat,omitempty"`
	Format           *string            `json:"format,omitempty"`
	UpstreamResponse json.RawMessage    `json:"upstreamResponse,omitempty"` // only rewriteProviderModels
}
