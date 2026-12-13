package db

import (
	"testing"
	"time"
)

func TestUpdateCertExpiry(t *testing.T) {
	database := newTestDB(t)

	withCert, err := InsertEndpoint(database, "https://cert.example")
	if err != nil {
		t.Fatalf("InsertEndpoint: %v", err)
	}
	withoutCert, err := InsertEndpoint(database, "http://plain.example")
	if err != nil {
		t.Fatalf("InsertEndpoint: %v", err)
	}

	first := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	// a non-UTC value with a fraction: stored as UTC, to the second
	second := time.Date(2027, 6, 7, 10, 9, 10, 500, time.FixedZone("CEST", 2*60*60))

	for _, want := range []time.Time{first, second} {
		if err := UpdateCertExpiry(database, withCert, want); err != nil {
			t.Fatalf("UpdateCertExpiry: %v", err)
		}

		endpoints, err := ListEndpoints(false, database, 30)
		if err != nil {
			t.Fatalf("ListEndpoints: %v", err)
		}
		if len(endpoints) != 2 {
			t.Fatalf("expected 2 endpoints, got %d", len(endpoints))
		}

		for _, e := range endpoints {
			switch e.ID {
			case withCert:
				if e.CertExpiresAt == nil {
					t.Fatal("CertExpiresAt is nil, want a value")
				}
				if expected := want.UTC().Truncate(time.Second); !e.CertExpiresAt.Equal(expected) {
					t.Errorf("CertExpiresAt = %v, want %v", e.CertExpiresAt, expected)
				}
			case withoutCert:
				if e.CertExpiresAt != nil {
					t.Errorf("CertExpiresAt = %v, want nil", e.CertExpiresAt)
				}
			}
		}
	}
}
