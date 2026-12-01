package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"

	"pitv/inputproof/internal/state"
)

// Conservative until #57 defines and verifies per-profile capabilities.
var requiredStatusDomains = []state.Domain{
	state.Lifecycle, state.Display, state.Remote, state.Security,
	state.Config, state.Resources, state.Runtime, state.RuntimeTarget,
}

func newBootID() (string, error) {
	data, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		if runtime.GOOS == "linux" {
			return "", err
		}
		// shortcut: non-Linux development hosts use process-scoped IDs; keep them out of device acceptance.
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return "", err
		}
		return hex.EncodeToString(id[:]), nil
	}
	return parseBootID(data)
}

func parseBootID(data []byte) (string, error) {
	id := strings.TrimSpace(string(data))
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return "", errors.New("invalid kernel boot id")
	}
	id = strings.ReplaceAll(id, "-", "")
	if len(id) != 32 {
		return "", errors.New("invalid kernel boot id")
	}
	if _, err := hex.DecodeString(id); err != nil {
		return "", errors.New("invalid kernel boot id")
	}
	return id, nil
}

func registerStatusRoutes(mux *http.ServeMux, status *state.Store) {
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		if !isLoopback(r) || !statusLocalHost(r.Host) || !statusOriginAllowed(r) {
			http.Error(w, "loopback only", http.StatusForbidden)
			return
		}
		if status == nil {
			http.Error(w, "status unavailable", http.StatusServiceUnavailable)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status.Snapshot())
	})
}

func statusLocalHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	return strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())
}

func statusOriginAllowed(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return err == nil && u.Scheme == scheme && u.Host == r.Host && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == ""
}
