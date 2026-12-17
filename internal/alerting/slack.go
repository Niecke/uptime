package alerting

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	neturl "net/url"
	"strings"

	"niecke-it.de/uptime/internal/logging"
)

func Notify(slack_api string, url string, url_status_code int, url_error string, threshold uint8) {
	slog.Debug("Notify Slack channel", "slack_api", logging.RedactURL(slack_api))
	//TODO: use json.Marshal here; otherwise we can not add url_error here
	body := fmt.Sprintf(`{"text":"%s is down for %d retries: %d"}`, url, threshold, url_status_code)
	resp, err := http.Post(slack_api, "application/json", strings.NewReader(body))
	if err != nil {
		// *url.Error includes the full request URL in its message, log only the cause
		var urlErr *neturl.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		slog.Error("There was an error while sending slack notification", "error", err, "slack_api", logging.RedactURL(slack_api))
		return
	}
	defer resp.Body.Close()

	slog.Debug("response from slack", "status_code", resp.StatusCode, "resp", resp.Body)
	slog.Info("Sent notify to slack", "url", url)
}
