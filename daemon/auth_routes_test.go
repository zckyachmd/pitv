package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuthRoutesReportRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "devices.json")
	if err := os.WriteFile(path+".pending", nil, 0600); err != nil {
		t.Fatal(err)
	}
	auth := NewAuth(path)
	mux := http.NewServeMux()
	registerAuthRoutes(mux, auth)
	mux.HandleFunc("/ws", serveWS(&Supervisor{}, auth, false))

	for _, route := range []struct{ method, path, body string }{
		{http.MethodPost, "/api/pair/new", ""},
		{http.MethodGet, "/api/pair/active", ""},
		{http.MethodGet, "/api/pair/qr.png", ""},
		{http.MethodGet, "/api/devices", ""},
		{http.MethodPost, "/api/devices/revoke", `{"deviceId":"fixture"}`},
		{http.MethodPost, "/api/enroll/challenge", `{"enrollId":"fixture"}`},
		{http.MethodPost, "/api/enroll", `{}`},
		{http.MethodGet, "/ws", ""},
	} {
		t.Run(route.path, func(t *testing.T) {
			r := httptest.NewRequest(route.method, route.path, strings.NewReader(route.body))
			r.RemoteAddr = "127.0.0.1:54321"
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			var result struct {
				Error string `json:"error"`
			}
			if w.Code != http.StatusServiceUnavailable || json.Unmarshal(w.Body.Bytes(), &result) != nil ||
				result.Error != authStoreUnavailable {
				t.Fatalf("response = %d, want recovery status", w.Code)
			}
		})
	}
}
