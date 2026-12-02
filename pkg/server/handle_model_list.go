package server

import (
	"encoding/json"
	"net/http"

	"picotera/pkg/errorx"
)

// handleModelList handles requests to modelList-type endpoints.
// It returns the models that have at least one available upstream, with their
// known metadata.
// auth is the API-key check the caller already ran.
func (h *gatewayHandler) handleModelList(w http.ResponseWriter, r *http.Request, auth clientAuth) {
	// 1. Only GET/HEAD allowed.
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeGatewayError(w, http.StatusNotFound, "route not found", errorx.RouteNotFound.Error())
		return
	}

	// 2. Close body.
	r.Body.Close()

	// 3. Reject an unauthenticated client.
	if !auth.ok() {
		handleGatewayErr(w, auth.Err)
		return
	}

	// 4. Query available models.
	rows, err := h.queries.ListAvailableModels(r.Context())
	if err != nil {
		writeGatewayError(w, http.StatusInternalServerError, "failed to query models", errorx.InternalError.Error())
		return
	}

	// 5. Build response.
	// The metadata keys follow the catalog's naming; an unknown one is omitted.
	type modelEntry struct {
		ID              string   `json:"id"`
		Object          string   `json:"object"`
		ContextTokens   *int32   `json:"context_tokens,omitempty"`
		MaxInputTokens  *int32   `json:"max_input_tokens,omitempty"`
		MaxOutputTokens *int32   `json:"max_output_tokens,omitempty"`
		InputModalities []string `json:"input_modalities,omitempty"`
	}
	data := make([]modelEntry, len(rows))
	for i, row := range rows {
		data[i] = modelEntry{
			ID:              row.Name,
			Object:          "model",
			ContextTokens:   pgInt4ToPtr(row.ContextTokens),
			MaxInputTokens:  pgInt4ToPtr(row.MaxInputTokens),
			MaxOutputTokens: pgInt4ToPtr(row.MaxOutputTokens),
			InputModalities: row.InputModalities,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]any{
		"object": "list",
		"data":   data,
	})
}
