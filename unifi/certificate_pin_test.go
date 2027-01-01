package unifi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestPinnedCertificate(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(`{"meta":{"server_version":"11.0.0"}}`))
	}))
	defer srv.Close()
	sum := sha256.Sum256(srv.Certificate().Raw)
	right := hex.EncodeToString(sum[:])

	if _, err := New(context.Background(), &Config{BaseURL: srv.URL, APIKey: "k", CertificateSHA256: right}); err != nil {
		t.Fatalf("pinned certificate refused: %v", err)
	}
	if hits.Load() == 0 {
		t.Fatal("no request reached the controller with the right pin")
	}

	hits.Store(0)
	wrong := hex.EncodeToString(make([]byte, sha256.Size))
	_, err := New(context.Background(), &Config{
		BaseURL: srv.URL, Username: "u", Password: "p", CertificateSHA256: wrong,
	})
	var mismatch *CertificateMismatchError
	if !errors.As(err, &mismatch) {
		t.Errorf("err = %v, want a certificate mismatch", err)
	}
	if hits.Load() != 0 {
		t.Error("a request was sent to a controller with the wrong certificate")
	}

	for name, cfg := range map[string]*Config{
		"malformed":     {BaseURL: srv.URL, APIKey: "k", CertificateSHA256: "abcd"},
		"with insecure": {BaseURL: srv.URL, APIKey: "k", CertificateSHA256: right, AllowInsecure: true},
		"plain http":    {BaseURL: "http://127.0.0.1", APIKey: "k", CertificateSHA256: right},
	} {
		if _, err := New(context.Background(), cfg); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
