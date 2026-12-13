package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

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

func TestRunGetCertExpiry(t *testing.T) {
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer secure.Close()
	plain := httptest.NewServer(http.RedirectHandler(secure.URL, http.StatusFound))
	defer plain.Close()

	check := func(url string) models.HealthResult {
		data := make(chan models.HealthResult, 1)
		runGet(url, data, secure.Client())
		result := <-data
		if result.Err != nil {
			t.Fatalf("runGet(%s): %v", url, result.Err)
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
