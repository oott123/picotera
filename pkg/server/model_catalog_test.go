package server

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"picotera/pkg/contract"
	"picotera/pkg/db"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestEndpointBasePath(t *testing.T) {
	str := func(s string) *string { return &s }
	cases := []struct {
		name string
		ep   db.Endpoint
		want *string
	}{
		{"anthropic", db.Endpoint{Path: "/anthropic/v1/messages", ModelPath: "model", EndpointType: contract.EndpointType_AnthropicMessages}, str("/anthropic")},
		{"anthropic whole path", db.Endpoint{Path: "/v1/messages", ModelPath: "model", EndpointType: contract.EndpointType_AnthropicMessages}, str("")},
		{"anthropic wrong suffix", db.Endpoint{Path: "/anthropic/messages", ModelPath: "model", EndpointType: contract.EndpointType_AnthropicMessages}, nil},
		{"responses", db.Endpoint{Path: "/openai/v1/responses", ModelPath: "model", EndpointType: contract.EndpointType_OpenAIResponses}, str("/openai/v1")},
		{"responses wrong suffix", db.Endpoint{Path: "/openai/v1/response", ModelPath: "model", EndpointType: contract.EndpointType_OpenAIResponses}, nil},
		{"chat completions", db.Endpoint{Path: "/or/v1/chat/completions", ModelPath: "model", EndpointType: contract.EndpointType_OpenAIChatCompletions}, str("/or/v1")},
		{"chat completions wrong suffix", db.Endpoint{Path: "/or/v1/completions", ModelPath: "model", EndpointType: contract.EndpointType_OpenAIChatCompletions}, nil},
		{"model path not model", db.Endpoint{Path: "/or/v1/chat/completions", ModelPath: "params.model", EndpointType: contract.EndpointType_OpenAIChatCompletions}, nil},
		{"placeholder left in base", db.Endpoint{Path: "/{tenant}/v1/messages", ModelPath: "model", EndpointType: contract.EndpointType_AnthropicMessages}, nil},
		{"gemini", db.Endpoint{Path: "/gemini/v1beta/models/{model}:generateContent", ModelPath: "{model}", EndpointType: contract.EndpointType_GeminiGenerateContent}, str("/gemini/v1beta")},
		{"gemini stream", db.Endpoint{Path: "/gemini/v1beta/models/{m}:streamGenerateContent", ModelPath: "{m}", EndpointType: contract.EndpointType_GeminiStreamGenerateContent}, str("/gemini/v1beta")},
		{"gemini method mismatch", db.Endpoint{Path: "/gemini/v1beta/models/{model}:generateContent", ModelPath: "{model}", EndpointType: contract.EndpointType_GeminiStreamGenerateContent}, nil},
		{"gemini stream method mismatch", db.Endpoint{Path: "/gemini/v1beta/models/{model}:streamGenerateContent", ModelPath: "{model}", EndpointType: contract.EndpointType_GeminiGenerateContent}, nil},
		{"gemini placeholder mismatch", db.Endpoint{Path: "/gemini/v1beta/models/{model}:generateContent", ModelPath: "{name}", EndpointType: contract.EndpointType_GeminiGenerateContent}, nil},
		{"gemini placeholder in base", db.Endpoint{Path: "/{x}/models/{model}:generateContent", ModelPath: "{model}", EndpointType: contract.EndpointType_GeminiGenerateContent}, nil},
		{"prefix endpoint", db.Endpoint{Path: "/openai/v1", ModelPath: "model", EndpointType: contract.EndpointType_OpenAIResponses, PrefixMatch: true}, str("/openai/v1")},
		{"non-generation type", db.Endpoint{Path: "/v1/models", EndpointType: contract.EndpointType_ModelList}, nil},
		{"non-generation prefix", db.Endpoint{Path: "/codex", ModelPath: "model", EndpointType: contract.EndpointType_Codex, PrefixMatch: true}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := endpointBasePath(tc.ep)
			switch {
			case tc.want == nil && got != nil:
				t.Fatalf("got %q, want nil", *got)
			case tc.want != nil && got == nil:
				t.Fatalf("got nil, want %q", *tc.want)
			case tc.want != nil && *got != *tc.want:
				t.Fatalf("got %q, want %q", *got, *tc.want)
			}
		})
	}
}

func TestOrderModelEndpoints(t *testing.T) {
	endpoints := map[string]db.Endpoint{
		"/a/v1/messages":         {Path: "/a/v1/messages", EndpointType: contract.EndpointType_AnthropicMessages},
		"/a/v1/chat/completions": {Path: "/a/v1/chat/completions", EndpointType: contract.EndpointType_OpenAIChatCompletions},
		"/a/v1/responses":        {Path: "/a/v1/responses", EndpointType: contract.EndpointType_OpenAIResponses},
		"/b/v1/chat/completions": {Path: "/b/v1/chat/completions", EndpointType: contract.EndpointType_OpenAIChatCompletions},
		"/c/v1/chat/completions": {Path: "/c/v1/chat/completions", EndpointType: contract.EndpointType_OpenAIChatCompletions},
		"/z/general":             {Path: "/z/general", EndpointType: contract.EndpointType_General},
	}
	route := func(model string, provider, entry, prio int32, path string) db.ListAvailableModelRoutesRow {
		return db.ListAvailableModelRoutesRow{ModelName: model, ProviderID: provider, EndpointPath: path, EntryPriority: entry, ProviderPriority: prio}
	}

	t.Run("best provider per path decides order", func(t *testing.T) {
		got := orderModelEndpoints([]db.ListAvailableModelRoutesRow{
			// /b is served by a low provider and by a high one; the high one wins.
			route("m", 1, 0, 0, "/b/v1/chat/completions"),
			route("m", 2, 5, 5, "/b/v1/chat/completions"),
			route("m", 3, 0, 8, "/c/v1/chat/completions"),
		}, endpoints)
		want := []string{"/b/v1/chat/completions", "/c/v1/chat/completions"}
		if !slices.Equal(got["m"], want) {
			t.Fatalf("got %v, want %v", got["m"], want)
		}
	})

	t.Run("score tie prefers higher provider id", func(t *testing.T) {
		got := orderModelEndpoints([]db.ListAvailableModelRoutesRow{
			route("m", 1, 3, 0, "/b/v1/chat/completions"),
			route("m", 2, 0, 3, "/c/v1/chat/completions"),
		}, endpoints)
		want := []string{"/c/v1/chat/completions", "/b/v1/chat/completions"}
		if !slices.Equal(got["m"], want) {
			t.Fatalf("got %v, want %v", got["m"], want)
		}
	})

	t.Run("same provider sorts by type then path", func(t *testing.T) {
		got := orderModelEndpoints([]db.ListAvailableModelRoutesRow{
			route("m", 1, 0, 0, "/z/general"),
			route("m", 1, 0, 0, "/a/v1/chat/completions"),
			route("m", 1, 0, 0, "/a/v1/responses"),
			route("m", 1, 0, 0, "/a/v1/messages"),
		}, endpoints)
		want := []string{"/a/v1/messages", "/a/v1/responses", "/a/v1/chat/completions", "/z/general"}
		if !slices.Equal(got["m"], want) {
			t.Fatalf("got %v, want %v", got["m"], want)
		}
	})

	t.Run("unknown path skipped and models kept apart", func(t *testing.T) {
		got := orderModelEndpoints([]db.ListAvailableModelRoutesRow{
			route("m", 9, 100, 100, "/gone/v1/messages"),
			route("m", 1, 0, 0, "/a/v1/messages"),
			route("n", 1, 0, 0, "/gone/v1/messages"),
		}, endpoints)
		if !slices.Equal(got["m"], []string{"/a/v1/messages"}) {
			t.Fatalf("m: got %v", got["m"])
		}
		if _, ok := got["n"]; ok {
			t.Fatalf("n: got %v, want absent", got["n"])
		}
	})
}

func TestNewModelCatalogEntry(t *testing.T) {
	cases := []struct {
		name    string
		row     db.ListAvailableModelsRow
		want    []string
		missing []string
	}{
		{
			name:    "reasoning unknown",
			row:     db.ListAvailableModelsRow{Name: "m"},
			missing: []string{`"reasoning_efforts"`, `"default_reasoning_effort"`},
		},
		{
			name:    "reasoning unsupported",
			row:     db.ListAvailableModelsRow{Name: "m", ReasoningEfforts: []string{}},
			want:    []string{`"reasoning_efforts":[]`},
			missing: []string{`"default_reasoning_effort"`},
		},
		{
			name: "reasoning supported",
			row: db.ListAvailableModelsRow{
				Name:                   "m",
				ReasoningEfforts:       []string{"low", "high"},
				DefaultReasoningEffort: pgtype.Text{String: "high", Valid: true},
			},
			want: []string{`"reasoning_efforts":["low","high"]`, `"default_reasoning_effort":"high"`},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := json.Marshal(newModelCatalogEntry(c.row, []string{}))
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range c.want {
				if !strings.Contains(string(out), w) {
					t.Errorf("entry %s does not contain %s", out, w)
				}
			}
			for _, m := range c.missing {
				if strings.Contains(string(out), m) {
					t.Errorf("entry %s unexpectedly contains %s", out, m)
				}
			}
		})
	}
}
