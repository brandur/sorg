package ssearch

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
)

// Handler serves the search API over HTTP. It's mounted behind CloudFront at
// /api/* via a Lambda function URL in production, and run directly by
// `sorg search-serve` in development.
//
//	GET .../search?q=<query>&types=article,fragment&mode=fast|rerank
//	GET .../warm
type Handler struct {
	Searcher *Searcher
	Logger   *slog.Logger

	// AllowOrigin, if set, is returned as Access-Control-Allow-Origin and
	// Timing-Allow-Origin (which lets the page see whether a response came
	// from the browser's cache). It's only needed in development where the
	// site and API are served from different ports. In production they share
	// an origin via CloudFront.
	AllowOrigin string
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.AllowOrigin != "" {
		w.Header().Set("Access-Control-Allow-Origin", h.AllowOrigin)
		w.Header().Set("Timing-Allow-Origin", h.AllowOrigin)
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	switch {
	case strings.HasSuffix(r.URL.Path, "/search"):
		h.search(w, r)
	case strings.HasSuffix(r.URL.Path, "/warm"):
		h.warm(w, r)
	default:
		h.writeError(w, http.StatusNotFound, "not found")
	}
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	params := &SearchParams{
		Query: query.Get("q"),
		Mode:  Mode(query.Get("mode")),
	}
	if types := query.Get("types"); types != "" {
		params.Types = strings.Split(types, ",")
	}

	if err := params.Validate(); err != nil {
		h.writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.Searcher.Search(r.Context(), params)
	if err != nil {
		status, message := http.StatusBadGateway, "search failed"
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			switch apiErr.StatusCode {
			case http.StatusTooManyRequests:
				// Most likely the reranker's rate limit.
				status = http.StatusTooManyRequests
			case http.StatusNotFound:
				// The namespace doesn't exist yet. In development, this is
				// the first index run still being in progress.
				status, message = http.StatusServiceUnavailable, "search index not built yet; try again shortly"
			}
		}
		h.logger().Error("search error", "query", params.Query, "mode", params.Mode, "error", err)
		h.writeError(w, status, message)
		return
	}

	attrs := []any{
		"query", params.Query,
		"mode", params.Mode,
		"types", strings.Join(params.Types, ","),
		"results", len(resp.Results),
		"fusion", resp.Fusion,
	}
	// Turbopuffer's time for each request, and its round trip as seen from
	// here (e.g. search_turbopuffer_ms and search_round_trip_ms).
	for _, req := range resp.Timing.Requests {
		attrs = append(attrs,
			req.Name+"_turbopuffer_ms", req.ServerTotalMS,
			req.Name+"_round_trip_ms", req.RoundTripMS,
		)
	}
	attrs = append(attrs,
		"cache_temperature", resp.Timing.Search.CacheTemperature,
		"fusion_ms", resp.Timing.FusionMS,
		"total_ms", resp.Timing.TotalMS,
	)
	h.logger().Info("search", attrs...)

	// Identical queries return identical results until the next deploy, so
	// let CloudFront absorb repeats.
	w.Header().Set("Cache-Control", "public, max-age=300")
	h.writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) warm(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	if err := h.Searcher.Client.HintCacheWarm(r.Context(), h.Searcher.Namespace); err != nil {
		h.logger().Error("cache warm error", "error", err)
		h.writeError(w, http.StatusBadGateway, "cache warm failed")
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) logger() *slog.Logger {
	if h.Logger != nil {
		return h.Logger
	}
	return slog.Default()
}

func (h *Handler) writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Cache-Control", "no-store")
	h.writeJSON(w, status, map[string]string{"error": message})
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		h.logger().Error("error encoding response", "error", err)
	}
}
