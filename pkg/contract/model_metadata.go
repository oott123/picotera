package contract

import (
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"
)

// InputModalities is every supported input modality, kept in step with the
// enum tag on ModelMetadata.InputModalities.
var InputModalities = []string{"text", "image", "pdf", "video", "audio"}

// ReasoningEfforts is every supported reasoning effort in ascending order,
// kept in step with the enum tags on ModelMetadata.
var ReasoningEfforts = []string{"none", "instant", "minimal", "low", "medium", "high", "xhigh", "max"}

// ModelMetadata is the catalog-sourced description of a model. A nil field is
// unknown.
type ModelMetadata struct {
	Pricing         *Pricing `json:"pricing,omitempty"`
	ContextTokens   *int32   `json:"contextTokens,omitempty" minimum:"1"`
	MaxInputTokens  *int32   `json:"maxInputTokens,omitempty" minimum:"1"`
	MaxOutputTokens *int32   `json:"maxOutputTokens,omitempty" minimum:"1"`
	InputModalities []string `json:"inputModalities,omitempty" enum:"text,image,pdf,video,audio" minItems:"1" uniqueItems:"true"`
	// ReasoningEfforts: nil is unknown, an empty list means the model takes no
	// reasoning effort.
	ReasoningEfforts       *[]string `json:"reasoningEfforts,omitempty" enum:"none,instant,minimal,low,medium,high,xhigh,max" uniqueItems:"true"`
	DefaultReasoningEffort *string   `json:"defaultReasoningEffort,omitempty" enum:"none,instant,minimal,low,medium,high,xhigh,max"`
}

// Validate checks the pricing and the metadata fields. A non-nil but empty
// InputModalities is invalid: unknown is nil. ReasoningEfforts must ascend in
// the order of the ReasoningEfforts variable, and DefaultReasoningEffort must
// be one of them.
func (m *ModelMetadata) Validate() error {
	if err := m.Pricing.Validate(); err != nil {
		return err
	}
	for _, f := range []struct {
		name string
		v    *int32
	}{
		{"contextTokens", m.ContextTokens},
		{"maxInputTokens", m.MaxInputTokens},
		{"maxOutputTokens", m.MaxOutputTokens},
	} {
		if f.v != nil && *f.v < 1 {
			return fmt.Errorf("%s must be >= 1", f.name)
		}
	}
	if m.InputModalities != nil && len(m.InputModalities) == 0 {
		return errors.New("inputModalities must not be empty")
	}
	for i, v := range m.InputModalities {
		if !slices.Contains(InputModalities, v) {
			return fmt.Errorf("inputModalities[%d] %q is not a supported modality", i, v)
		}
		if slices.Contains(m.InputModalities[:i], v) {
			return fmt.Errorf("inputModalities[%d] %q is duplicated", i, v)
		}
	}
	if m.ReasoningEfforts != nil {
		efforts := *m.ReasoningEfforts
		for i, v := range efforts {
			rank := slices.Index(ReasoningEfforts, v)
			if rank < 0 {
				return fmt.Errorf("reasoningEfforts[%d] %q is not a supported reasoning effort", i, v)
			}
			if i > 0 && rank <= slices.Index(ReasoningEfforts, efforts[i-1]) {
				return fmt.Errorf("reasoningEfforts[%d] %q must come after %q", i, v, efforts[i-1])
			}
		}
	}
	if d := m.DefaultReasoningEffort; d != nil {
		if !slices.Contains(ReasoningEfforts, *d) {
			return fmt.Errorf("defaultReasoningEffort %q is not a supported reasoning effort", *d)
		}
		if m.ReasoningEfforts == nil {
			return errors.New("defaultReasoningEffort requires reasoningEfforts")
		}
		if !slices.Contains(*m.ReasoningEfforts, *d) {
			return fmt.Errorf("defaultReasoningEffort %q is not in reasoningEfforts", *d)
		}
	}
	return nil
}

type MatchModelMetadataRequest struct {
	Body struct {
		TargetModel string `json:"targetModel" example:"claude-sonnet-4-6"`
	}
}

type ModelMetadataMatchCandidate struct {
	ProviderID   string `json:"providerId" example:"anthropic"`
	ProviderName string `json:"providerName" example:"Anthropic"`
	ModelID      string `json:"modelId" example:"claude-sonnet-4-6"`
	ModelName    string `json:"modelName" example:"Claude Sonnet 4.6"`
	Score        int    `json:"score" example:"0"`
	ModelMetadata
}

type MatchModelMetadataResponse struct {
	Body struct {
		Candidates []ModelMetadataMatchCandidate `json:"candidates"`
	}
}

var OperationMatchModelMetadata = huma.Operation{
	OperationID: "matchModelMetadata",
	Method:      http.MethodPost,
	Path:        "/model-metadata/matches",
	Summary:     "Match model metadata candidates for a model against the current catalog",
}

type RefreshModelMetadataResponse struct {
	Body struct {
		// The url the installed catalog was fetched from.
		SourceURL string `json:"sourceUrl" example:"https://raw.githubusercontent.com/oott123/picotera/refs/heads/master/pkg/modelmeta/models.json"`
		// The catalog's own generated_at field, verbatim.
		GeneratedAt string `json:"generatedAt" example:"2026-10-08T07:54:49.447687Z"`
	}
}

var OperationRefreshModelMetadata = huma.Operation{
	OperationID: "refreshModelMetadata",
	Method:      http.MethodPost,
	Path:        "/model-metadata/refresh",
	Summary:     "Fetch the online model metadata catalog and replace the in-memory one",
}
