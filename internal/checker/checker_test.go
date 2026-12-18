package checker

import (
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	models "niecke-it.de/uptime/internal/models"
)

func TestCertExpiryWithoutTLS(t *testing.T) {
	if got := certExpiry(&http.Response{}); got != nil {
		t.Errorf("certExpiry = %v, want nil", got)
	}
}

func TestCertExpiryTLS(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer ts.Close()

	resp, err := ts.Client().Get(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	got := certExpiry(resp)
	if got == nil {
		t.Fatal("certExpiry = nil, want a value")
	}
	if want := ts.Certificate().NotAfter.UTC(); !got.Equal(want) {
		t.Errorf("certExpiry = %v, want %v", got, want)
	}
}

func TestCheckCertExpiry(t *testing.T) {
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer secure.Close()
	plain := httptest.NewServer(http.RedirectHandler(secure.URL, http.StatusFound))
	defer plain.Close()

	check := func(url string) models.HealthResult {
		data := make(chan models.HealthResult, 1)
		Check(url, data, secure.Client(), nil)
		result := <-data
		if result.Err != nil {
			t.Fatalf("Check(%s): %v", url, result.Err)
		}
		return result
	}

	if got := check(secure.URL).CertExpiresAt; got == nil {
		t.Error("https endpoint: CertExpiresAt = nil, want a value")
	}
	if got := check(plain.URL).CertExpiresAt; got != nil {
		t.Errorf("http endpoint redirecting to https: CertExpiresAt = %v, want nil", got)
	}
}

func TestRefreshConnectionsForcesNewHandshake(t *testing.T) {
	var connections atomic.Int32
	ts := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	ts.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}
	ts.StartTLS()
	defer ts.Close()

	client := ts.Client()
	check := func() {
		data := make(chan models.HealthResult, 1)
		Check(ts.URL, data, client, nil)
		if result := <-data; result.Err != nil {
			t.Fatalf("Check: %v", result.Err)
		}
	}

	start := time.Now()
	check()

	last := RefreshConnections(client, start, start.Add(certRefreshInterval-time.Second))
	check()
	if got := connections.Load(); got != 1 || !last.Equal(start) {
		t.Fatalf("before the interval: %d connections, last = %v, want 1 and %v", got, last, start)
	}

	due := start.Add(certRefreshInterval)
	last = RefreshConnections(client, last, due)
	check()
	if got := connections.Load(); got != 2 || !last.Equal(due) {
		t.Errorf("after the interval: %d connections, last = %v, want 2 and %v", got, last, due)
	}
}

func TestExtractHeaders(t *testing.T) {
	defaultNames := []string{"cf-cache-status", "cf-ray", "server-timing", "age", "server"}
	got, err := extractHeaders(nil, defaultNames)
	if err != nil || len(got) != 0 {
		t.Errorf("nil header = %v, %v, want empty map", got, err)
	}

	h := http.Header{}
	h.Set("CF-Ray", "abc")
	h.Set("Server", "nginx")
	h.Set("X-Other", "dropped")
	got, err = extractHeaders(h, defaultNames)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["cf-ray"] != "abc" || got["server"] != "nginx" {
		t.Errorf("extractHeaders = %v, want only cf-ray and server", got)
	}
}

func TestExtractHeadersConfigured(t *testing.T) {
	h := http.Header{}
	h.Set("CF-Ray", "abc")
	h.Set("X-Other", "kept")

	got, err := extractHeaders(h, []string{"x-other"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got["x-other"] != "kept" {
		t.Errorf("custom list = %v, want only x-other", got)
	}

	got, err = extractHeaders(h, []string{})
	if err != nil || len(got) != 0 {
		t.Errorf("empty list = %v, %v, want empty map", got, err)
	}
}

func TestNewHTTPClient(t *testing.T) {
	if got := NewHTTPClient(7).Timeout; got != 7*time.Second {
		t.Errorf("Timeout = %v, want 7s", got)
	}
}
