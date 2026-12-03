package modelmeta

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"picotera/pkg/contract"

	"github.com/agnivade/levenshtein"
)

type catalog struct {
	SchemaVersion string     `json:"schema_version"`
	GeneratedAt   string     `json:"generated_at"`
	Providers     []provider `json:"providers"`

	// entries is every model converted once by parseCatalog.
	entries []entry
}

// entry is a catalog model with its metadata already converted.
type entry struct {
	providerID   string
	providerName string
	id           string
	name         string
	aliases      []string
	metadata     contract.ModelMetadata
}

type provider struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Models []model `json:"models"`
}

type model struct {
	ID       string               `json:"id"`
	Name     string               `json:"name"`
	Aliases  []string             `json:"aliases"`
	Currency string               `json:"currency"`
	Unit     string               `json:"unit"`
	Prices   map[string]*priceDef `json:"prices"`

	Limits          limits   `json:"limits"`
	InputModalities []string `json:"input_modalities"`
	// null and absent are both unknown; [] means no reasoning effort.
	ReasoningEfforts       *[]string `json:"reasoning_efforts"`
	DefaultReasoningEffort *string   `json:"default_reasoning_effort"`
}

type limits struct {
	ContextTokens   *int64 `json:"context_tokens"`
	MaxInputTokens  *int64 `json:"max_input_tokens"`
	MaxOutputTokens *int64 `json:"max_output_tokens"`
}

type priceDef struct {
	Type  string  `json:"type"`
	Price float64 `json:"price"`
	Basis string  `json:"basis"`
	Tiers []tier  `json:"tiers"`
}

type tier struct {
	MinInputTokens *int64  `json:"min_input_tokens"`
	Price          float64 `json:"price"`
}

type matchedCandidate struct {
	contract.ModelMetadataMatchCandidate
	exact bool
}

type priceField int

const (
	fieldInput priceField = iota
	fieldOutput
	fieldCacheRead
	fieldCacheWrite
	fieldCacheWriteLong
	fieldImplicitCacheRead
)

var fieldNames = map[priceField]string{
	fieldInput:             "input",
	fieldOutput:            "output",
	fieldCacheRead:         "cache_read",
	fieldCacheWrite:        "cache_write",
	fieldCacheWriteLong:    "cache_write_long",
	fieldImplicitCacheRead: "implicit_cache_read",
}

func stripLastSlash(s string) string {
	if i := strings.LastIndex(s, "/"); i >= 0 && i+1 < len(s) {
		return s[i+1:]
	}
	return s
}

func minScore(target string, candidates ...string) int {
	best := -1
	for _, c := range candidates {
		d := levenshtein.ComputeDistance(target, c)
		if best < 0 || d < best {
			best = d
		}
	}
	return best
}

// match returns the best candidates in c for target. Matching uses target
// exactly as provided.
func (c *catalog) match(target string, limit int) []contract.ModelMetadataMatchCandidate {
	var matches []matchedCandidate
	for _, e := range c.entries {
		score := minScore(target, e.id, stripLastSlash(e.id))
		for _, alias := range e.aliases {
			d := minScore(target, alias, stripLastSlash(alias))
			if d < score {
				score = d
			}
		}
		strippedTarget := stripLastSlash(target)
		if strippedTarget != target {
			d := minScore(strippedTarget, e.id, stripLastSlash(e.id))
			if d < score {
				score = d
			}
			for _, alias := range e.aliases {
				d := minScore(strippedTarget, alias, stripLastSlash(alias))
				if d < score {
					score = d
				}
			}
		}
		matches = append(matches, matchedCandidate{
			ModelMetadataMatchCandidate: contract.ModelMetadataMatchCandidate{
				ProviderID:    e.providerID,
				ProviderName:  e.providerName,
				ModelID:       e.id,
				ModelName:     e.name,
				Score:         score,
				ModelMetadata: e.metadata,
			},
			exact: e.id == target,
		})
	}

	sort.Slice(matches, func(i, j int) bool {
		a, b := matches[i], matches[j]
		if a.Score != b.Score {
			return a.Score < b.Score
		}
		if a.exact != b.exact {
			return a.exact
		}
		if a.ProviderID != b.ProviderID {
			return a.ProviderID < b.ProviderID
		}
		return a.ModelID < b.ModelID
	})

	if limit > 0 && len(matches) > limit {
		matches = matches[:limit]
	}
	out := make([]contract.ModelMetadataMatchCandidate, len(matches))
	for i := range matches {
		out[i] = matches[i].ModelMetadataMatchCandidate
	}
	return out
}

// convertModelMetadata converts a catalog model into its metadata. Pricing the
// conversion can't express leaves Pricing nil; out-of-range limits, invalid
// modalities and invalid reasoning efforts are errors.
func convertModelMetadata(m model) (contract.ModelMetadata, error) {
	var meta contract.ModelMetadata
	if pricing, ok := convertModelPricing(m); ok {
		meta.Pricing = &pricing
	}
	for _, f := range []struct {
		name string
		src  *int64
		dest **int32
	}{
		{"context_tokens", m.Limits.ContextTokens, &meta.ContextTokens},
		{"max_input_tokens", m.Limits.MaxInputTokens, &meta.MaxInputTokens},
		{"max_output_tokens", m.Limits.MaxOutputTokens, &meta.MaxOutputTokens},
	} {
		if f.src == nil {
			continue
		}
		if *f.src < 1 || *f.src > math.MaxInt32 {
			return contract.ModelMetadata{}, fmt.Errorf("limits.%s must be between 1 and %d", f.name, math.MaxInt32)
		}
		v := int32(*f.src)
		*f.dest = &v
	}
	meta.InputModalities = m.InputModalities
	meta.ReasoningEfforts = m.ReasoningEfforts
	meta.DefaultReasoningEffort = m.DefaultReasoningEffort
	if err := meta.Validate(); err != nil {
		return contract.ModelMetadata{}, err
	}
	return meta, nil
}

func convertModelPricing(m model) (contract.Pricing, bool) {
	if m.Unit != "per_1m_tokens" {
		return contract.Pricing{}, false
	}

	if pricing, ok := convertFlatPricing(m); ok {
		return pricing, true
	}
	pricing, ok := convertTieredPricing(m)
	if !ok {
		return contract.Pricing{}, false
	}
	return pricing, true
}

func convertFlatPricing(m model) (contract.Pricing, bool) {
	seen := false
	for _, name := range fieldNames {
		p := m.Prices[name]
		if p == nil {
			continue
		}
		seen = true
		if p.Type != "flat" {
			return contract.Pricing{}, false
		}
	}
	if !seen {
		return contract.Pricing{}, false
	}

	t := contract.PricingTier{MinInputTokens: 0}
	inputSet := setFlatField(m.Prices[fieldNames[fieldInput]], &t.Input)
	setFlatField(m.Prices[fieldNames[fieldOutput]], &t.Output)
	cacheReadSet := setFlatField(m.Prices[fieldNames[fieldCacheRead]], &t.CacheRead)
	cacheWriteSet := setFlatField(m.Prices[fieldNames[fieldCacheWrite]], &t.CacheWrite)
	cacheWriteLongSet := setFlatField(m.Prices[fieldNames[fieldCacheWriteLong]], &t.CacheWrite1H)
	implicitSet := setFlatField(m.Prices[fieldNames[fieldImplicitCacheRead]], &t.ImplicitCacheRead)
	fillTierDefaults(&t, inputSet, cacheReadSet, cacheWriteSet, cacheWriteLongSet, implicitSet)

	return validPricing(contract.Pricing{Currency: m.Currency, Tiers: []contract.PricingTier{t}})
}

func setFlatField(p *priceDef, dest *float64) bool {
	if p == nil {
		return false
	}
	*dest = p.Price
	return true
}

func convertTieredPricing(m model) (contract.Pricing, bool) {
	mins := map[int64]struct{}{}
	usable := map[priceField]*priceDef{}
	for field, name := range fieldNames {
		p := m.Prices[name]
		if p == nil {
			continue
		}
		if p.Type != "tiered" || p.Basis != "input_tokens" {
			return contract.Pricing{}, false
		}
		if len(p.Tiers) == 0 {
			return contract.Pricing{}, false
		}
		for _, t := range p.Tiers {
			if t.MinInputTokens == nil {
				return contract.Pricing{}, false
			}
			mins[*t.MinInputTokens] = struct{}{}
		}
		usable[field] = p
	}
	if len(usable) == 0 || len(mins) == 0 {
		return contract.Pricing{}, false
	}

	orderedMins := make([]int64, 0, len(mins))
	for min := range mins {
		orderedMins = append(orderedMins, min)
	}
	sort.Slice(orderedMins, func(i, j int) bool { return orderedMins[i] < orderedMins[j] })

	tiers := make([]contract.PricingTier, 0, len(orderedMins))
	for _, min := range orderedMins {
		t := contract.PricingTier{MinInputTokens: min}
		inputSet := setTieredField(usable[fieldInput], min, &t.Input)
		setTieredField(usable[fieldOutput], min, &t.Output)
		cacheReadSet := setTieredField(usable[fieldCacheRead], min, &t.CacheRead)
		cacheWriteSet := setTieredField(usable[fieldCacheWrite], min, &t.CacheWrite)
		cacheWriteLongSet := setTieredField(usable[fieldCacheWriteLong], min, &t.CacheWrite1H)
		implicitSet := setTieredField(usable[fieldImplicitCacheRead], min, &t.ImplicitCacheRead)
		fillTierDefaults(&t, inputSet, cacheReadSet, cacheWriteSet, cacheWriteLongSet, implicitSet)
		tiers = append(tiers, t)
	}

	return validPricing(contract.Pricing{Currency: m.Currency, Tiers: tiers})
}

func setTieredField(p *priceDef, min int64, dest *float64) bool {
	if p == nil {
		return false
	}
	set := false
	var bestMin int64
	for _, t := range p.Tiers {
		if t.MinInputTokens == nil {
			return false
		}
		if *t.MinInputTokens <= min && (!set || *t.MinInputTokens >= bestMin) {
			*dest = t.Price
			bestMin = *t.MinInputTokens
			set = true
		}
	}
	return set
}

func fillTierDefaults(t *contract.PricingTier, inputSet, cacheReadSet, cacheWriteSet, cacheWriteLongSet, implicitSet bool) {
	if !inputSet {
		t.Input = 0
	}
	if !cacheReadSet {
		t.CacheRead = t.Input
	}
	if !cacheWriteSet {
		t.CacheWrite = t.Input
	}
	if !cacheWriteLongSet {
		t.CacheWrite1H = t.CacheWrite
	}
	if !implicitSet {
		t.ImplicitCacheRead = t.CacheRead
	}
}

func validPricing(p contract.Pricing) (contract.Pricing, bool) {
	if err := p.Validate(); err != nil {
		return contract.Pricing{}, false
	}
	return p, true
}
