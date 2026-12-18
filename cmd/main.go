package main

import (
	"flag"
	"log/slog"
	"os"

	"niecke-it.de/uptime/internal/alerting"
	"niecke-it.de/uptime/internal/api"
	"niecke-it.de/uptime/internal/checker"
	"niecke-it.de/uptime/internal/config"
	"niecke-it.de/uptime/internal/db"
	"niecke-it.de/uptime/internal/logging"
	models "niecke-it.de/uptime/internal/models"
	"niecke-it.de/uptime/internal/poller"
	"niecke-it.de/uptime/internal/sse"
)

// @title			uptime API
// @version		1.0
// @description	Read-only API of the uptime checker.
// @BasePath		/
func main() {
	slog.SetDefault(logging.New("info"))
	slog.Info("Starting the uptime checker...")

	configPtr := flag.String("config", "", "The path of the config file.")
	flag.Parse()
	cfg, err := config.LoadConfig(*configPtr)
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	// logging can be fully setup once the config is loaded
	slog.SetDefault(logging.New(cfg.Global.LogLevel))

	broadcaster := sse.NewBroadcaster()
	go broadcaster.Run()

	// setup the notification if any alert is defined
	if cfg.Alertings != nil {
		slog.Debug("alerting config", "config", models.RedactAlertings(cfg.Alertings))
		// TODO: setup alerting
		go alerting.SetupNotifier(broadcaster, cfg)
	} else {
		slog.Info("No alerts defined, skipping alerting setup.")
	}

	database := db.SetupDatabase()
	go db.CompactDatabase(database, cfg.Global.RetentionDays)

	// setup http client
	httpClient := checker.NewHTTPClient(cfg.Global.TimeoutSeconds)

	go api.SetupAPI(database, broadcaster, cfg)

	endpointIDs := map[string]int64{}

	for _, url := range cfg.Endpoints {
		id, err := db.InsertEndpoint(database, url)
		if err != nil {
			slog.Error("URL could not be stored in the db and will be skipped.", "url", url)
		}
		endpointIDs[url] = id
	}

	poller.Run(cfg, database, endpointIDs, broadcaster, httpClient)
}
