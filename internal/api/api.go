package api

import (
	"database/sql"
	"embed"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	httpSwagger "github.com/swaggo/http-swagger/v2"
	_ "niecke-it.de/uptime/internal/api/docs"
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

	r.Get("/swagger/*", httpSwagger.Handler(httpSwagger.URL("/swagger/doc.json")))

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

// version returns the build version and git hash.
//
//	@Summary		Build information
//	@Description	Returns the version and git hash this binary was built from.
//	@Tags			meta
//	@Produce		json
//	@Success		200	{object}	models.VersionInfo
//	@Router			/version [get]
func (h *APIHandler) version(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(models.VersionInfo{Version: version.Version, GitHash: version.GitHash})
}

// listEndpoints returns the latest status of every endpoint.
//
//	@Summary		List endpoints
//	@Description	Returns the latest check result and the uptime percentage of every configured endpoint.
//	@Tags			endpoints
//	@Produce		json
//	@Success		200	{array}		models.EndpointStatus
//	@Failure		500	{string}	string	"internal server error"
//	@Router			/endpoints [get]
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

// historyEndpoint returns the hourly check history of one endpoint.
//
//	@Summary		Endpoint history
//	@Description	Returns the checks of one endpoint, aggregated per hour.
//	@Tags			endpoints
//	@Produce		json
//	@Param			endpointId	path		int	true	"Endpoint ID"
//	@Success		200			{object}	models.EndpointHistory
//	@Failure		400			{string}	string	"bad request"
//	@Failure		404			{string}	string	"endpoint id unkown"
//	@Failure		500			{string}	string	"internal server error"
//	@Router			/endpoints/{endpointId}/history [get]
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
