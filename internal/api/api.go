package api

import (
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"niecke-it.de/uptime/internal/db"
	"niecke-it.de/uptime/internal/models"
	"niecke-it.de/uptime/internal/sse"
	"niecke-it.de/uptime/internal/version"
)

//go:embed web
var webFiles embed.FS

type APIHandler struct {
	database    *sql.DB
	broadcaster sse.Broadcaster
	config      models.Config
}

func SetupAPI(database *sql.DB, broadcaster sse.Broadcaster, config models.Config) {
	h := APIHandler{database: database, broadcaster: broadcaster, config: config}
	r := newRouter(&h)

	slog.Info("API started on http://0.0.0.0:3333")
	err := http.ListenAndServe(":3333", r)
	if err != nil {
		slog.Error("There was an error starting the api", "error", err.Error())
	}
}

func newRouter(h *APIHandler) http.Handler {
	r := chi.NewRouter()

	// TODO: CORS is disabled for now
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: []string{"*"},
		AllowedMethods: []string{"GET"},
	}))
	r.Use(slogLogger)

	r.Mount("/endpoints", endpointRouter(h))
	r.Mount("/events", eventRouter(h))
	r.Get("/version", h.version)

	// TODO: move to config setup
	var devMode = os.Getenv("DEV") == "true"

	var fileSystem http.FileSystem
	if devMode {
		fileSystem = http.Dir("internal/api/web")
	} else {
		subFS, _ := fs.Sub(webFiles, "web")
		fileSystem = http.FS(subFS)
	}

	r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
		http.FileServer(fileSystem).ServeHTTP(w, r)
	})

	return r
}

func endpointRouter(h *APIHandler) chi.Router {
	r := chi.NewRouter()

	r.Get("/", h.listEndpoints)

	r.Get("/{endpointId}/history", h.historyEndpoint)

	return r
}

func (h *APIHandler) version(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Version string `json:"version"`
		GitHash string `json:"git_hash"`
	}{Version: version.Version, GitHash: version.GitHash})
}

func (h *APIHandler) listEndpoints(w http.ResponseWriter, r *http.Request) {
	endpoints, err := db.ListEndpoints(h.config.Global.TracingLog, h.database, h.config.Global.RetentionDays)
	if err != nil {
		slog.Error("There was a db error", "error", err.Error())
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(endpoints)
}

func (h *APIHandler) historyEndpoint(w http.ResponseWriter, r *http.Request) {
	endpointId, err := strconv.Atoi(chi.URLParam(r, "endpointId"))
	if err != nil {
		slog.Error("There was a param parsing error", "error", err.Error())
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	endpointHistory, err := db.HistoryEndpoints(h.config.Global.TracingLog, h.database, int64(endpointId))
	if err != nil {
		if err == models.ErrNotFound {
			http.Error(w, "endpoint id unkown", http.StatusNotFound)
			return
		}
		slog.Error("There was a db error", "error", err.Error())
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(endpointHistory)
}

func slogLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := time.Now()
		next.ServeHTTP(ww, r)
		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", ww.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func eventRouter(h *APIHandler) chi.Router {
	r := chi.NewRouter()

	r.Get("/", h.event)

	return r
}

// sseKeepAlive is how often /events sends an SSE comment while idle, so
// proxies do not close the stream. A var so tests can shorten it.
var sseKeepAlive = 30 * time.Second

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
