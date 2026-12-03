package modelmeta

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

const onlineModelID = "picotera-online-only-model"

const onlineCatalog = `{"schema_version":"1.2","generated_at":"2026-10-09T00:00:00Z","providers":[{"id":"test","name":"Test","models":[{"id":"` + onlineModelID + `","name":"Online Only","aliases":[],"currency":"USD","unit":"per_1m_tokens","prices":{"input":{"type":"flat","price":1},"output":{"type":"flat","price":2}},"limits":{"context_tokens":131072,"max_output_tokens":8192},"input_modalities":["text","audio"],"reasoning_efforts":["low","medium","high"],"default_reasoning_effort":"medium"}]}]}`

func serveBody(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func topModelID(s *Source, target string) string {
	got := s.Match(target, 1)
	if len(got) == 0 || got[0].Score != 0 {
		return ""
	}
	return got[0].ModelID
}

func TestRefreshFallsThroughToNextURL(t *testing.T) {
	failing := serveBody(t, http.StatusInternalServerError, "boom")
	ok := serveBody(t, http.StatusOK, onlineCatalog)

	s, err := NewSource([]string{failing, ok})
	if err != nil {
		t.Fatal(err)
	}
	if id := topModelID(s, onlineModelID); id != "" {
		t.Fatalf("embedded catalog unexpectedly contains %s", id)
	}

	res, err := s.Refresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.URL != ok {
		t.Fatalf("URL = %q, want %q", res.URL, ok)
	}
	if res.GeneratedAt != "2026-10-09T00:00:00Z" {
		t.Fatalf("GeneratedAt = %q", res.GeneratedAt)
	}
	got := s.Match(onlineModelID, 1)
	if len(got) == 0 || got[0].ModelID != onlineModelID || got[0].Score != 0 {
		t.Fatalf("top match = %+v, want %q", got, onlineModelID)
	}
	assertInt32PtrEqual(t, "contextTokens", got[0].ContextTokens, ptrInt32(131072))
	assertInt32PtrEqual(t, "maxInputTokens", got[0].MaxInputTokens, nil)
	assertInt32PtrEqual(t, "maxOutputTokens", got[0].MaxOutputTokens, ptrInt32(8192))
	if !slices.Equal(got[0].InputModalities, []string{"text", "audio"}) {
		t.Fatalf("inputModalities = %#v, want [text audio]", got[0].InputModalities)
	}
	if got[0].ReasoningEfforts == nil || !slices.Equal(*got[0].ReasoningEfforts, []string{"low", "medium", "high"}) {
		t.Fatalf("reasoningEfforts = %v, want [low medium high]", got[0].ReasoningEfforts)
	}
	if got[0].DefaultReasoningEffort == nil || *got[0].DefaultReasoningEffort != "medium" {
		t.Fatalf("defaultReasoningEffort = %v, want medium", got[0].DefaultReasoningEffort)
	}
}

func TestRefreshAllFailedKeepsCurrent(t *testing.T) {
	urls := []string{
		serveBody(t, http.StatusNotFound, onlineCatalog),
		serveBody(t, http.StatusOK, "{not json"),
		serveBody(t, http.StatusOK, strings.Replace(onlineCatalog, `"1.2"`, `"2.0"`, 1)),
		serveBody(t, http.StatusOK, `{"schema_version":"1.2","providers":[]}`),
	}
	s, err := NewSource(urls)
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.Refresh(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	for _, u := range urls {
		if !strings.Contains(err.Error(), u) {
			t.Errorf("error %q does not mention %s", err, u)
		}
	}
	for _, want := range []string{"unexpected status 404", "parse model metadata catalog", `unsupported model metadata schema_version "2.0"`, "model metadata catalog has no providers"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
	if id := topModelID(s, "claude-haiku-4-5"); id != "claude-haiku-4-5" {
		t.Fatalf("top match = %q, want embedded claude-haiku-4-5", id)
	}
}

func TestRefreshRejectsSchemaVersion11(t *testing.T) {
	s, err := NewSource([]string{serveBody(t, http.StatusOK, strings.Replace(onlineCatalog, `"1.2"`, `"1.1"`, 1))})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Refresh(context.Background())
	if err == nil || !strings.Contains(err.Error(), `unsupported model metadata schema_version "1.1"`) {
		t.Fatalf("err = %v, want schema version error", err)
	}
	if id := topModelID(s, onlineModelID); id != "" {
		t.Fatalf("1.1 catalog was installed")
	}
}

func TestRefreshRejectsCatalogWithInvalidModel(t *testing.T) {
	body := strings.Replace(onlineCatalog, `["text","audio"]`, `["text","smell"]`, 1)
	s, err := NewSource([]string{serveBody(t, http.StatusOK, body)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Refresh(context.Background())
	want := `provider "test" model "` + onlineModelID + `": inputModalities[1] "smell" is not a supported modality`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if id := topModelID(s, onlineModelID); id != "" {
		t.Fatalf("invalid catalog was installed")
	}
	if id := topModelID(s, "claude-haiku-4-5"); id != "claude-haiku-4-5" {
		t.Fatalf("top match = %q, want embedded claude-haiku-4-5", id)
	}
}

func TestRefreshRejectsOversizedCatalog(t *testing.T) {
	prev := maxCatalogSize
	maxCatalogSize = int64(len(onlineCatalog) - 1)
	t.Cleanup(func() { maxCatalogSize = prev })

	s, err := NewSource([]string{serveBody(t, http.StatusOK, onlineCatalog)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Refresh(context.Background())
	if err == nil || !strings.Contains(err.Error(), "catalog exceeds") {
		t.Fatalf("err = %v, want size error", err)
	}
	if id := topModelID(s, onlineModelID); id != "" {
		t.Fatalf("oversized catalog was installed")
	}
}

func TestNewSourceRequiresURLs(t *testing.T) {
	if _, err := NewSource(nil); err == nil {
		t.Fatal("expected error")
	}
}

func TestEmbeddedCatalogValid(t *testing.T) {
	if _, err := embeddedCatalog(); err != nil {
		t.Fatal(err)
	}
}
