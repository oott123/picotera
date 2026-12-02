package contract

import "testing"

func int32Ptr(v int32) *int32 { return &v }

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
				Pricing:         &Pricing{Currency: "USD", Tiers: []PricingTier{{Input: 1}}},
				ContextTokens:   int32Ptr(200000),
				MaxInputTokens:  int32Ptr(1),
				MaxOutputTokens: int32Ptr(64000),
				InputModalities: []string{"text", "image", "pdf", "video", "audio"},
			},
		},
		{name: "zero context", meta: ModelMetadata{ContextTokens: int32Ptr(0)}, want: "contextTokens must be >= 1"},
		{name: "negative output", meta: ModelMetadata{MaxOutputTokens: int32Ptr(-1)}, want: "maxOutputTokens must be >= 1"},
		{name: "empty modalities", meta: ModelMetadata{InputModalities: []string{}}, want: "inputModalities must not be empty"},
		{name: "unknown modality", meta: ModelMetadata{InputModalities: []string{"text", "smell"}}, want: `inputModalities[1] "smell" is not a supported modality`},
		{name: "duplicated modality", meta: ModelMetadata{InputModalities: []string{"text", "image", "text"}}, want: `inputModalities[2] "text" is duplicated`},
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
