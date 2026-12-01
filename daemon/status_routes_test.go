package main

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"pitv/inputproof/internal/state"
)

func TestStatusRouteReportsUnknownUntilObserved(t *testing.T) {
	store, err := state.NewStore("boot-a", []state.Domain{state.Display})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerStatusRoutes(mux, store)

	r := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	r.RemoteAddr = "127.0.0.1:54321"
	r.Host = "127.0.0.1:28190"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)

	var got state.Snapshot
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil {
		t.Fatalf("response = %d %q", w.Code, w.Body.String())
	}
	if got.SchemaVersion != 1 || got.Overall != state.AwaitingHardware || got.Operation != nil {
		t.Fatalf("snapshot = %+v", got)
	}
	for domain, observed := range got.Domains {
		if observed.State != "unknown" || observed.ReasonCode != "unobserved" {
			t.Fatalf("%s state = %+v, want unobserved", domain, observed)
		}
	}
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("security headers = %v", w.Header())
	}
}

func TestDisplayAloneCannotMakeApplianceReady(t *testing.T) {
	store, err := state.NewStore("boot-a", requiredStatusDomains)
	if err != nil {
		t.Fatal(err)
	}
	err = store.Apply(state.Event{BootID: "boot-a", Sequence: 1, Domain: state.Display, From: "unknown", To: "usable", ReasonCode: "observed", Readiness: state.Ready})
	if err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Overall; got != state.AwaitingHardware {
		t.Fatalf("display alone yielded %q", got)
	}
}

func TestSecurityFailureBlocksWithUnobservedHardware(t *testing.T) {
	store, err := state.NewStore("boot-a", requiredStatusDomains)
	if err != nil {
		t.Fatal(err)
	}
	err = store.Apply(state.Event{BootID: "boot-a", Sequence: 1, Domain: state.Security, From: "unknown", To: "invalid", ReasonCode: "certificate_invalid", Readiness: state.Blocked})
	if err != nil {
		t.Fatal(err)
	}
	if got := store.Snapshot().Overall; got != state.Blocked {
		t.Fatalf("security failure yielded %q", got)
	}
}

func TestStatusRouteIsLoopbackGETOnly(t *testing.T) {
	store, err := state.NewStore("boot-a", []state.Domain{state.Display})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerStatusRoutes(mux, store)

	for _, tc := range []struct {
		name, method, remote string
		want                 int
	}{
		{"remote", http.MethodGet, "192.0.2.1:54321", http.StatusForbidden},
		{"write", http.MethodPost, "127.0.0.1:54321", http.StatusMethodNotAllowed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "/api/status", nil)
			r.RemoteAddr = tc.remote
			r.Host = "127.0.0.1:28190"
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
		})
	}
}

func TestStatusRouteRejectsUntrustedBrowserOrigins(t *testing.T) {
	store, _ := state.NewStore("boot-a", []state.Domain{state.Display})
	mux := http.NewServeMux()
	registerStatusRoutes(mux, store)
	for _, tc := range []struct {
		host, origin string
		want         int
	}{
		{"127.0.0.1:28190", "http://127.0.0.1:28190", http.StatusOK},
		{"127.0.0.1:28190", "https://provider.example", http.StatusForbidden},
		{"127.0.0.1:28190", "https://127.0.0.1:28190", http.StatusForbidden},
		{"attacker.example:28190", "", http.StatusForbidden},
		{"127.0.0.1:28190", "null", http.StatusForbidden},
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/status", nil)
		r.RemoteAddr, r.Host = "127.0.0.1:1234", tc.host
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("host %q origin %q: got %d want %d", tc.host, tc.origin, w.Code, tc.want)
		}
	}
}

func TestStatusRouteRejectsCrossSiteFetchWithoutOrigin(t *testing.T) {
	store, _ := state.NewStore("boot-a", []state.Domain{state.Display})
	mux := http.NewServeMux()
	registerStatusRoutes(mux, store)
	r := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	r.RemoteAddr, r.Host = "127.0.0.1:1234", "127.0.0.1:28190"
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-site request returned %d", w.Code)
	}
}

func TestParseBootID(t *testing.T) {
	id, err := parseBootID([]byte("123e4567-e89b-12d3-a456-426614174000\n"))
	if err != nil {
		t.Fatal(err)
	}
	if id != "123e4567e89b12d3a456426614174000" {
		t.Fatalf("boot id = %q", id)
	}
	for _, invalid := range []string{"", "123e4567-e89b-12d3-a456", "123e4567-e89b-12d3-a456-42661417400z", "123e-567-e89b-12d3-a456-42661417400-"} {
		if _, err := parseBootID([]byte(invalid)); err == nil {
			t.Errorf("parseBootID(%q) accepted malformed value", invalid)
		}
	}
}

func TestNewBootID(t *testing.T) {
	id, err := newBootID()
	if err != nil {
		t.Fatal(err)
	}
	if len(id) != 32 {
		t.Fatalf("boot id length = %d, want 32", len(id))
	}
	if _, err := hex.DecodeString(id); err != nil {
		t.Fatalf("boot id is not hex: %v", err)
	}
}
