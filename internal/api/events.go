package api

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
)

func eventRouter(h *APIHandler) chi.Router {
	r := chi.NewRouter()

	r.Get("/", h.event)

	return r
}

// sseKeepAlive is how often /events sends an SSE comment while idle, so
// proxies do not close the stream. A var so tests can shorten it.
var sseKeepAlive = 30 * time.Second

// event streams check results as server-sent events.
//
//	@Summary		Event stream
//	@Description	Server-sent events stream. Each data: line is one JSON-encoded SSEEvent; idle keep-alive comments every 30 s.
//	@Tags			events
//	@Produce		text/event-stream
//	@Success		200	{object}	models.SSEEvent
//	@Router			/events [get]
func (h *APIHandler) event(w http.ResponseWriter, r *http.Request) {
	// buffered so a brief stall in this handler does not block the broadcaster,
	// which sends to every client from a single goroutine
	client := make(chan string, 8)

	h.broadcaster.Register <- client

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	// send status and headers at once, so clients and proxies do not see a
	// hanging request until the first event
	flusher, _ := w.(http.Flusher)
	w.WriteHeader(http.StatusOK)
	if flusher != nil {
		flusher.Flush()
	}

	ticker := time.NewTicker(sseKeepAlive)
	defer ticker.Stop()

	for {
		select {
		case event := <-client:
			// process event
			slog.Debug("sending data via sse", "event", event)
			// event is single-line JSON from json.Marshal, so it needs no
			// splitting across multiple data: lines
			fmt.Fprintf(w, "data: %s\n\n", event)
			if flusher != nil {
				flusher.Flush()
			}
		case <-ticker.C:
			// SSE comment: ignored by EventSource, keeps proxies from closing
			// an idle stream
			fmt.Fprint(w, ": ping\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		case <-r.Context().Done():
			h.broadcaster.Unregister <- client
			return
		}
	}
}
