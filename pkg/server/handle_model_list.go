package server

import (
	"net/http"

	"picotera/pkg/errorx"
)

// handleModelList handles requests to modelList-type endpoints by serving the
// model catalog (see model_catalog.go).
// auth is the API-key check the caller already ran.
func (h *gatewayHandler) handleModelList(w http.ResponseWriter, r *http.Request, auth clientAuth) {
	// 1. Only GET/HEAD allowed.
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeGatewayError(w, http.StatusNotFound, "route not found", errorx.RouteNotFound.Error())
		return
	}

	// 2. Close body.
	r.Body.Close()

	h.serveModelCatalog(w, r, auth)
}
