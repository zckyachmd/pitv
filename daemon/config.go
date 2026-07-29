package main

// Appliance configuration + Jellyfin discovery.
//
// The daemon needs the user's Jellyfin server URL at launch time (to point the
// Jellyfin tile at their own server instead of the public demo). It's persisted
// as JSON next to devices.json in the state dir and edited from the TV Settings
// screen over LOOPBACK ONLY (/api/config). Two helper endpoints back the setup
// UX: /api/jellyfin/test (probe one URL) and /api/jellyfin/discover (scan the
// LAN so the user picks their server instead of typing an IP).

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// Config is the persisted appliance configuration (currently just Jellyfin).
type Config struct {
	JellyfinURL string `json:"jellyfinUrl"`
}

// ConfigStore is a tiny thread-safe JSON file store.
type ConfigStore struct {
	path string
	mu   sync.RWMutex
	data Config
}

// NewConfigStore loads the config file if present (a missing/corrupt file just
// starts empty — the Settings screen will prompt for setup).
func NewConfigStore(path string) *ConfigStore {
	cs := &ConfigStore{path: path}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &cs.data)
	}
	return cs
}

func (cs *ConfigStore) Get() Config {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	return cs.data
}

// Set validates/normalizes the URL then atomically persists the config.
func (cs *ConfigStore) Set(c Config) (Config, error) {
	if c.JellyfinURL != "" {
		norm, err := normalizeServerURL(c.JellyfinURL)
		if err != nil {
			return Config{}, err
		}
		c.JellyfinURL = norm
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.data = c
	b, _ := json.MarshalIndent(c, "", "  ")
	// Atomic write: temp + rename so a crash mid-write can't corrupt the file.
	tmp := cs.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return Config{}, err
	}
	if err := os.Rename(tmp, cs.path); err != nil {
		return Config{}, err
	}
	return c, nil
}

// normalizeServerURL parses a user-entered address, defaults the scheme to
// http:// and Jellyfin's port to 8096 when a bare host is given, and strips any
// trailing slash / path / query so we can safely append /web/ and
// /System/Info/Public.
func normalizeServerURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty url")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("scheme must be http or https")
	}
	if u.Hostname() == "" {
		return "", fmt.Errorf("missing host")
	}
	// Bare http host with no port → assume Jellyfin's default 8096. (https is
	// left on 443 since that's the usual reverse-proxy case.)
	if u.Port() == "" && u.Scheme == "http" {
		u.Host = u.Host + ":8096"
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

// jellyfinInfo is the subset of /System/Info/Public we surface to the user.
type jellyfinInfo struct {
	ServerName string `json:"ServerName"`
	Version    string `json:"Version"`
	ID         string `json:"Id"`
}

var probeClient = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}

// probeJellyfin GETs <base>/System/Info/Public and decodes it within ctx's
// deadline. A non-Jellyfin responder (missing ServerName+Id) is an error.
func probeJellyfin(ctx context.Context, base string) (*jellyfinInfo, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", base+"/System/Info/Public", nil)
	if err != nil {
		return nil, err
	}
	resp, err := probeClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	var info jellyfinInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&info); err != nil {
		return nil, err
	}
	if info.ServerName == "" && info.ID == "" {
		return nil, fmt.Errorf("not a jellyfin server")
	}
	return &info, nil
}

// localSubnetBase returns the first three octets (with trailing dot) of the
// daemon's primary private IPv4, e.g. "192.168.1.". "" if undetermined — which
// disables discovery (manual entry still works).
func localSubnetBase() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() {
			continue
		}
		ip4 := ipnet.IP.To4()
		if ip4 == nil || !ip4.IsPrivate() {
			continue
		}
		return fmt.Sprintf("%d.%d.%d.", ip4[0], ip4[1], ip4[2])
	}
	return ""
}

// localIPv4 returns the daemon's primary private IPv4 as a string (e.g.
// "192.168.1.122"), or "" if undetermined. Used to build the phone-facing
// pairing URL shown in the on-TV QR.
func localIPv4() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok || ipnet.IP.IsLoopback() {
			continue
		}
		ip4 := ipnet.IP.To4()
		if ip4 == nil || !ip4.IsPrivate() {
			continue
		}
		return ip4.String()
	}
	return ""
}

// discoverJellyfin scans the local /24 for servers answering on :8096. Bounded
// concurrency + per-host timeout; best-effort within the overall deadline.
func discoverJellyfin(overall time.Duration) []map[string]string {
	found := []map[string]string{}
	base := localSubnetBase()
	if base == "" {
		return found
	}
	ctx, cancel := context.WithTimeout(context.Background(), overall)
	defer cancel()

	type hit struct{ url, name string }
	results := make(chan hit)
	sem := make(chan struct{}, 48)
	var wg sync.WaitGroup
	for i := 1; i <= 254; i++ {
		host := fmt.Sprintf("%s%d", base, i)
		wg.Add(1)
		go func(h string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			hctx, hcancel := context.WithTimeout(ctx, 900*time.Millisecond)
			defer hcancel()
			u := "http://" + h + ":8096"
			if info, err := probeJellyfin(hctx, u); err == nil {
				select {
				case results <- hit{u, info.ServerName}:
				case <-ctx.Done():
				}
			}
		}(host)
	}
	go func() { wg.Wait(); close(results) }()
	for r := range results {
		found = append(found, map[string]string{"url": r.url, "name": r.name})
	}
	sort.Slice(found, func(i, j int) bool { return found[i]["url"] < found[j]["url"] })
	return found
}

// registerConfigRoutes wires the loopback config + Jellyfin-setup endpoints.
func registerConfigRoutes(mux *http.ServeMux, cs *ConfigStore) {
	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			http.Error(w, "loopback only", http.StatusForbidden)
			return
		}
		switch r.Method {
		case "GET":
			writeJSON(w, 200, cs.Get())
		case "POST":
			var in Config
			if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&in); err != nil {
				http.Error(w, "bad json", http.StatusBadRequest)
				return
			}
			saved, err := cs.Set(in)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			writeJSON(w, 200, saved)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/api/jellyfin/test", func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			http.Error(w, "loopback only", http.StatusForbidden)
			return
		}
		norm, err := normalizeServerURL(r.URL.Query().Get("url"))
		if err != nil {
			writeJSON(w, 200, map[string]interface{}{"ok": false, "error": err.Error()})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		info, err := probeJellyfin(ctx, norm)
		if err != nil {
			writeJSON(w, 200, map[string]interface{}{"ok": false, "error": err.Error(), "url": norm})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "url": norm, "name": info.ServerName, "version": info.Version})
	})

	mux.HandleFunc("/api/jellyfin/discover", func(w http.ResponseWriter, r *http.Request) {
		if !isLoopback(r) {
			http.Error(w, "loopback only", http.StatusForbidden)
			return
		}
		writeJSON(w, 200, map[string]interface{}{"servers": discoverJellyfin(6 * time.Second)})
	})
}
