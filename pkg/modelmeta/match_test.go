package modelmeta

import (
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"testing"

	"picotera/pkg/contract"
)

func TestStripLastSlash(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"openai/gpt-5-5", "gpt-5-5"},
		{"gpt-5-5", "gpt-5-5"},
		{"openai/", "openai/"},
		{"/gpt-5-5", "gpt-5-5"},
		{"a/b/c", "c"},
	}
	for _, c := range cases {
		got := stripLastSlash(c.in)
		if got != c.want {
			t.Errorf("stripLastSlash(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestMatchExactIDFirst(t *testing.T) {
	got := matchEmbedded(t, "claude-haiku-4-5", 8)
	if len(got) == 0 {
		t.Fatal("expected candidates")
	}
	if got[0].ModelID != "claude-haiku-4-5" || got[0].Score != 0 {
		t.Fatalf("first candidate = %s score %d, want exact claude-haiku-4-5", got[0].ModelID, got[0].Score)
	}
}

func TestMatchStripTargetSlash(t *testing.T) {
	got := matchEmbedded(t, "openai/gpt-5-5", 8)
	if len(got) == 0 {
		t.Fatal("expected candidates")
	}
	if got[0].ModelID != "gpt-5-5" || got[0].Score != 0 {
		t.Fatalf("first candidate = %s score %d, want exact gpt-5-5", got[0].ModelID, got[0].Score)
	}
}

func TestMatchTrailingSlashDoesNotStrip(t *testing.T) {
	// "openai/" stripped stays "openai/" (no content after slash), so it should not
	// match anything exactly. Just verify it runs without panic and returns candidates.
	got := matchEmbedded(t, "openai/", 4)
	if len(got) == 0 {
		t.Fatal("expected some candidates")
	}
}

func TestConvertFlatPricing(t *testing.T) {
	got, ok := convertModelPricing(model{
		ID:       "m",
		Currency: "USD",
		Unit:     "per_1m_tokens",
		Prices: map[string]*priceDef{
			"input":  {Type: "flat", Price: 3},
			"output": {Type: "flat", Price: 15},
		},
	})
	if !ok {
		t.Fatal("expected flat pricing to convert")
	}
	want := contract.Pricing{
		Currency: "USD",
		Tiers: []contract.PricingTier{{
			MinInputTokens:    0,
			Input:             3,
			Output:            15,
			CacheRead:         3,
			CacheWrite:        3,
			CacheWrite1H:      3,
			ImplicitCacheRead: 3,
		}},
	}
	assertPricingEqual(t, got, want)
}

func TestConvertTieredPricing(t *testing.T) {
	got, ok := convertModelPricing(model{
		ID:       "m",
		Currency: "USD",
		Unit:     "per_1m_tokens",
		Prices: map[string]*priceDef{
			"input": {
				Type:  "tiered",
				Basis: "input_tokens",
				Tiers: []tier{
					{MinInputTokens: ptrInt64(0), Price: 1},
					{MinInputTokens: ptrInt64(100), Price: 2},
				},
			},
			"output": {
				Type:  "tiered",
				Basis: "input_tokens",
				Tiers: []tier{
					{MinInputTokens: ptrInt64(0), Price: 10},
					{MinInputTokens: ptrInt64(200), Price: 20},
				},
			},
		},
	})
	if !ok {
		t.Fatal("expected tiered pricing to convert")
	}
	want := contract.Pricing{
		Currency: "USD",
		Tiers: []contract.PricingTier{
			{MinInputTokens: 0, Input: 1, Output: 10, CacheRead: 1, CacheWrite: 1, CacheWrite1H: 1, ImplicitCacheRead: 1},
			{MinInputTokens: 100, Input: 2, Output: 10, CacheRead: 2, CacheWrite: 2, CacheWrite1H: 2, ImplicitCacheRead: 2},
			{MinInputTokens: 200, Input: 2, Output: 20, CacheRead: 2, CacheWrite: 2, CacheWrite1H: 2, ImplicitCacheRead: 2},
		},
	}
	assertPricingEqual(t, got, want)
}

func TestMissingCacheFieldsAreFilled(t *testing.T) {
	got, ok := convertModelPricing(model{
		ID:       "m",
		Currency: "USD",
		Unit:     "per_1m_tokens",
		Prices: map[string]*priceDef{
			"input":      {Type: "flat", Price: 5},
			"cache_read": {Type: "flat", Price: 0.5},
		},
	})
	if !ok {
		t.Fatal("expected pricing to convert")
	}
	tier := got.Tiers[0]
	if tier.CacheWrite != 5 || tier.CacheWrite1H != 5 {
		t.Fatalf("cache writes = %v/%v, want input fallback 5/5", tier.CacheWrite, tier.CacheWrite1H)
	}
	if tier.ImplicitCacheRead != 0.5 {
		t.Fatalf("implicit cache read = %v, want cache read fallback 0.5", tier.ImplicitCacheRead)
	}
}

func TestMissingLongCacheWriteUsesCacheWrite(t *testing.T) {
	got, ok := convertModelPricing(model{
		ID:       "m",
		Currency: "USD",
		Unit:     "per_1m_tokens",
		Prices: map[string]*priceDef{
			"input":       {Type: "flat", Price: 5},
			"cache_write": {Type: "flat", Price: 1.25},
		},
	})
	if !ok {
		t.Fatal("expected pricing to convert")
	}
	tier := got.Tiers[0]
	if tier.CacheWrite != 1.25 || tier.CacheWrite1H != 1.25 {
		t.Fatalf("cache writes = %v/%v, want cache write fallback 1.25/1.25", tier.CacheWrite, tier.CacheWrite1H)
	}
}

func TestGPT56LunaCacheWrite1HMatchesCacheWrite(t *testing.T) {
	candidates := matchEmbedded(t, "gpt-5.6-luna", 0)
	for _, candidate := range candidates {
		if candidate.ModelName != "gpt-5.6-luna" {
			continue
		}
		if candidate.Pricing == nil {
			t.Fatal("expected gpt-5.6-luna to carry pricing")
		}
		pricing := *candidate.Pricing
		if pricing.Currency != "USD" {
			t.Fatalf("currency = %q, want USD", pricing.Currency)
		}
		want := []contract.PricingTier{
			{MinInputTokens: 0, Input: 0.2, Output: 1.2, CacheRead: 0.02, CacheWrite: 0.25, CacheWrite1H: 0.25, ImplicitCacheRead: 0.02},
			{MinInputTokens: 272000, Input: 0.4, Output: 1.8, CacheRead: 0.04, CacheWrite: 0.5, CacheWrite1H: 0.5, ImplicitCacheRead: 0.04},
		}
		if len(pricing.Tiers) != len(want) {
			t.Fatalf("tiers = %+v, want %+v", pricing.Tiers, want)
		}
		for i := range want {
			if pricing.Tiers[i] != want[i] {
				t.Fatalf("tier %d = %+v, want %+v", i, pricing.Tiers[i], want[i])
			}
		}
		return
	}
	t.Fatal("expected gpt-5.6-luna candidate")
}

func TestRejectUnsupportedTierBasis(t *testing.T) {
	_, ok := convertModelPricing(model{
		ID:       "m",
		Currency: "USD",
		Unit:     "per_1m_tokens",
		Prices: map[string]*priceDef{
			"input": {
				Type:  "tiered",
				Basis: "input_output_tokens",
				Tiers: []tier{{MinInputTokens: ptrInt64(0), Price: 1}},
			},
		},
	})
	if ok {
		t.Fatal("expected unsupported tier basis to be rejected")
	}
}

func TestConvertModelMetadata(t *testing.T) {
	cases := []struct {
		name    string
		limits  limits
		modal   []string
		want    contract.ModelMetadata
		wantErr string
	}{
		{name: "limits missing", want: contract.ModelMetadata{}},
		{
			name:   "all set",
			limits: limits{ContextTokens: ptrInt64(200000), MaxInputTokens: ptrInt64(180000), MaxOutputTokens: ptrInt64(64000)},
			modal:  []string{"text", "image"},
			want: contract.ModelMetadata{
				ContextTokens:   ptrInt32(200000),
				MaxInputTokens:  ptrInt32(180000),
				MaxOutputTokens: ptrInt32(64000),
				InputModalities: []string{"text", "image"},
			},
		},
		{name: "zero limit", limits: limits{MaxOutputTokens: ptrInt64(0)}, wantErr: "limits.max_output_tokens must be between 1 and 2147483647"},
		{name: "limit over int32", limits: limits{ContextTokens: ptrInt64(math.MaxInt32 + 1)}, wantErr: "limits.context_tokens must be between 1 and 2147483647"},
		{name: "modalities null", modal: nil, want: contract.ModelMetadata{}},
		{name: "modalities empty", modal: []string{}, wantErr: "inputModalities must not be empty"},
		{name: "unknown modality", modal: []string{"text", "smell"}, wantErr: `inputModalities[1] "smell" is not a supported modality`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := convertModelMetadata(model{ID: "m", Limits: c.limits, InputModalities: c.modal})
			if c.wantErr != "" {
				if err == nil || err.Error() != c.wantErr {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Pricing != nil {
				t.Fatalf("pricing = %+v, want nil", got.Pricing)
			}
			assertInt32PtrEqual(t, "contextTokens", got.ContextTokens, c.want.ContextTokens)
			assertInt32PtrEqual(t, "maxInputTokens", got.MaxInputTokens, c.want.MaxInputTokens)
			assertInt32PtrEqual(t, "maxOutputTokens", got.MaxOutputTokens, c.want.MaxOutputTokens)
			if (got.InputModalities == nil) != (c.want.InputModalities == nil) || !slices.Equal(got.InputModalities, c.want.InputModalities) {
				t.Fatalf("inputModalities = %#v, want %#v", got.InputModalities, c.want.InputModalities)
			}
		})
	}
}

func TestConvertModelMetadataReasoningEffort(t *testing.T) {
	cases := []struct {
		name        string
		fields      string
		wantEfforts []string
		wantDefault string
		wantErr     string
	}{
		{name: "absent"},
		{name: "null", fields: `"reasoning_efforts":null,"default_reasoning_effort":null`},
		{name: "unsupported", fields: `"reasoning_efforts":[]`, wantEfforts: []string{}},
		{name: "supported", fields: `"reasoning_efforts":["low","high"],"default_reasoning_effort":"high"`, wantEfforts: []string{"low", "high"}, wantDefault: "high"},
		{name: "unordered", fields: `"reasoning_efforts":["medium","low"]`, wantErr: `reasoningEfforts[1] "low" must come after "medium"`},
		{name: "default not listed", fields: `"reasoning_efforts":["low"],"default_reasoning_effort":"high"`, wantErr: `defaultReasoningEffort "high" is not in reasoningEfforts`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := `{"id":"m"`
			if c.fields != "" {
				raw += "," + c.fields
			}
			raw += "}"
			var m model
			if err := json.Unmarshal([]byte(raw), &m); err != nil {
				t.Fatal(err)
			}
			got, err := convertModelMetadata(m)
			if c.wantErr != "" {
				if err == nil || err.Error() != c.wantErr {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if (got.ReasoningEfforts == nil) != (c.wantEfforts == nil) || (got.ReasoningEfforts != nil && !slices.Equal(*got.ReasoningEfforts, c.wantEfforts)) {
				t.Fatalf("reasoningEfforts = %v, want %#v", got.ReasoningEfforts, c.wantEfforts)
			}
			if c.wantEfforts != nil && *got.ReasoningEfforts == nil {
				t.Fatalf("reasoningEfforts points to a nil slice, want []")
			}
			if (got.DefaultReasoningEffort == nil) != (c.wantDefault == "") || (got.DefaultReasoningEffort != nil && *got.DefaultReasoningEffort != c.wantDefault) {
				t.Fatalf("defaultReasoningEffort = %v, want %q", got.DefaultReasoningEffort, c.wantDefault)
			}
		})
	}
}

func TestUnconvertiblePricingIsStillCandidate(t *testing.T) {
	raw := `{"schema_version":"1.2","providers":[{"id":"test","name":"Test","models":[{"id":"no-price","name":"No Price","aliases":[],"currency":"USD","unit":"per_image","prices":{},"limits":{"context_tokens":4096}}]}]}`
	cat, err := parseCatalog([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	got := cat.match("no-price", 1)
	if len(got) != 1 || got[0].ModelID != "no-price" {
		t.Fatalf("candidates = %+v, want no-price", got)
	}
	if got[0].Pricing != nil {
		t.Fatalf("pricing = %+v, want nil", got[0].Pricing)
	}
	assertInt32PtrEqual(t, "contextTokens", got[0].ContextTokens, ptrInt32(4096))
}

func ptrInt32(v int32) *int32 {
	return &v
}

func assertInt32PtrEqual(t *testing.T, field string, got, want *int32) {
	t.Helper()
	if (got == nil) != (want == nil) || (got != nil && *got != *want) {
		t.Fatalf("%s = %v, want %v", field, fmtInt32Ptr(got), fmtInt32Ptr(want))
	}
}

func fmtInt32Ptr(v *int32) string {
	if v == nil {
		return "nil"
	}
	return strconv.Itoa(int(*v))
}

func ptrInt64(v int64) *int64 {
	return &v
}

func assertPricingEqual(t *testing.T, got, want contract.Pricing) {
	t.Helper()
	if got.Currency != want.Currency {
		t.Fatalf("currency = %q, want %q", got.Currency, want.Currency)
	}
	if len(got.Tiers) != len(want.Tiers) {
		t.Fatalf("tiers = %+v, want %+v", got.Tiers, want.Tiers)
	}
	for i := range got.Tiers {
		if got.Tiers[i] != want.Tiers[i] {
			t.Fatalf("tier %d = %+v, want %+v", i, got.Tiers[i], want.Tiers[i])
		}
	}
}

func matchEmbedded(t *testing.T, target string, limit int) []contract.ModelMetadataMatchCandidate {
	t.Helper()
	cat, err := embeddedCatalog()
	if err != nil {
		t.Fatal(err)
	}
	return cat.match(target, limit)
}
