package contract

import "testing"

func int32Ptr(v int32) *int32 { return &v }

func strPtr(v string) *string { return &v }

func TestModelMetadataValidate(t *testing.T) {
	cases := []struct {
		name string
		meta ModelMetadata
		want string
	}{
		{name: "all nil", meta: ModelMetadata{}},
		{
			name: "all set",
			meta: ModelMetadata{
				Pricing:                &Pricing{Currency: "USD", Tiers: []PricingTier{{Input: 1}}},
				ContextTokens:          int32Ptr(200000),
				MaxInputTokens:         int32Ptr(1),
				MaxOutputTokens:        int32Ptr(64000),
				InputModalities:        []string{"text", "image", "pdf", "video", "audio"},
				ReasoningEfforts:       &[]string{"none", "low", "high"},
				DefaultReasoningEffort: strPtr("low"),
			},
		},
		{name: "no reasoning effort", meta: ModelMetadata{ReasoningEfforts: &[]string{}}},
		{name: "zero context", meta: ModelMetadata{ContextTokens: int32Ptr(0)}, want: "contextTokens must be >= 1"},
		{name: "negative output", meta: ModelMetadata{MaxOutputTokens: int32Ptr(-1)}, want: "maxOutputTokens must be >= 1"},
		{name: "empty modalities", meta: ModelMetadata{InputModalities: []string{}}, want: "inputModalities must not be empty"},
		{name: "unknown modality", meta: ModelMetadata{InputModalities: []string{"text", "smell"}}, want: `inputModalities[1] "smell" is not a supported modality`},
		{name: "duplicated modality", meta: ModelMetadata{InputModalities: []string{"text", "image", "text"}}, want: `inputModalities[2] "text" is duplicated`},
		{name: "unknown reasoning effort", meta: ModelMetadata{ReasoningEfforts: &[]string{"low", "ultra"}}, want: `reasoningEfforts[1] "ultra" is not a supported reasoning effort`},
		{name: "unordered reasoning efforts", meta: ModelMetadata{ReasoningEfforts: &[]string{"medium", "low"}}, want: `reasoningEfforts[1] "low" must come after "medium"`},
		{name: "duplicated reasoning effort", meta: ModelMetadata{ReasoningEfforts: &[]string{"low", "low"}}, want: `reasoningEfforts[1] "low" must come after "low"`},
		{name: "unknown default reasoning effort", meta: ModelMetadata{ReasoningEfforts: &[]string{"low"}, DefaultReasoningEffort: strPtr("ultra")}, want: `defaultReasoningEffort "ultra" is not a supported reasoning effort`},
		{name: "default without reasoning efforts", meta: ModelMetadata{DefaultReasoningEffort: strPtr("low")}, want: "defaultReasoningEffort requires reasoningEfforts"},
		{name: "default not listed", meta: ModelMetadata{ReasoningEfforts: &[]string{"low", "medium"}, DefaultReasoningEffort: strPtr("high")}, want: `defaultReasoningEffort "high" is not in reasoningEfforts`},
		{name: "default with no reasoning effort", meta: ModelMetadata{ReasoningEfforts: &[]string{}, DefaultReasoningEffort: strPtr("high")}, want: `defaultReasoningEffort "high" is not in reasoningEfforts`},
		{name: "invalid pricing", meta: ModelMetadata{Pricing: &Pricing{Tiers: []PricingTier{{}}}}, want: "pricing.currency is required"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.meta.Validate()
			if c.want == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}
			if err == nil || err.Error() != c.want {
				t.Fatalf("Validate() = %v, want %q", err, c.want)
			}
		})
	}
}
