package unifi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func hijackClose(w http.ResponseWriter) {
	conn, _, err := w.(http.Hijacker).Hijack()
	if err == nil {
		_ = conn.Close()
	}
}

func TestWritesAreNotReplayed(t *testing.T) {
	for _, tc := range []struct {
		name        string
		method      string
		answer      func(w http.ResponseWriter, n int32)
		wantHits    int32
		wantUnknown bool
		wantErr     bool
	}{
		{"create, answer lost", http.MethodPost, func(w http.ResponseWriter, _ int32) { hijackClose(w) }, 1, true, true},
		{"update, answer lost", http.MethodPut, func(w http.ResponseWriter, _ int32) { hijackClose(w) }, 1, true, true},
		{"delete, answer lost", http.MethodDelete, func(w http.ResponseWriter, _ int32) { hijackClose(w) }, 1, true, true},
		{"create, 502", http.MethodPost, func(w http.ResponseWriter, _ int32) { w.WriteHeader(502) }, 1, true, true},
		{"create, unreadable answer", http.MethodPost, func(w http.ResponseWriter, _ int32) { _, _ = w.Write([]byte("{")) }, 1, true, true},
		{"create, 400", http.MethodPost, func(w http.ResponseWriter, _ int32) { w.WriteHeader(400) }, 1, false, true},
		{"create, rate limited once", http.MethodPost, func(w http.ResponseWriter, n int32) {
			if n == 1 {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(429)
				return
			}
			_, _ = w.Write([]byte("{}"))
		}, 2, false, false},
		{"read, answer lost once", http.MethodGet, func(w http.ResponseWriter, n int32) {
			if n == 1 {
				hijackClose(w)
				return
			}
			_, _ = w.Write([]byte("{}"))
		}, 2, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/proxy/network/thing" {
					tc.answer(w, hits.Add(1))
					return
				}
				_, _ = w.Write([]byte(`{"meta":{"server_version":"11.0.0"}}`))
			}))
			defer srv.Close()
			c, err := New(context.Background(), &Config{BaseURL: srv.URL, APIKey: "k"})
			if err != nil {
				t.Fatal(err)
			}
			var out map[string]any
			err = c.do(context.Background(), tc.method, "thing", map[string]any{}, &out)
			var unknown *UnknownOutcomeError
			if (err != nil) != tc.wantErr || errors.As(err, &unknown) != tc.wantUnknown {
				t.Errorf("err = %v, want error %v, unknown outcome %v", err, tc.wantErr, tc.wantUnknown)
			}
			if got := hits.Load(); got != tc.wantHits {
				t.Errorf("controller got %d requests, want %d", got, tc.wantHits)
			}
		})
	}
}
