package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestConfigStoreFailedWriteKeepsEffectiveState(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	store := NewConfigStore(path)
	first, err := store.Set(Config{JellyfinURL: "old.example"})
	if err != nil {
		t.Fatal(err)
	}
	moved := dir + "-unmounted"
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Set(Config{JellyfinURL: "new.example"}); err == nil {
		t.Fatal("Set succeeded with state directory unavailable")
	}
	if got := store.Get(); got != first {
		t.Errorf("effective configuration changed after failed write: %v", got)
	}
	if got := NewConfigStore(filepath.Join(moved, "config.json")).Get(); got != first {
		t.Errorf("configuration changed on restart: %v", got)
	}
}

func TestConfigStoreRollback(t *testing.T) {
	injected := errors.New("injected filesystem failure")
	for _, stage := range []string{"file sync", "rename", "guard sync", "directory sync"} {
		t.Run(stage, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.json")
			store := NewConfigStore(path)
			first, err := store.Set(Config{JellyfinURL: "old.example"})
			if err != nil {
				t.Fatal(err)
			}
			failed := false
			directorySyncs := 0
			syncFile := func(file *os.File) error {
				if file.Name() == dir {
					directorySyncs++
				}
				if !failed && ((file.Name() == dir && directorySyncs == 1 && stage == "guard sync") ||
					(file.Name() == dir && directorySyncs == 2 && stage == "directory sync") ||
					(file.Name() != dir && stage == "file sync")) {
					failed = true
					return injected
				}
				return file.Sync()
			}
			rename := func(from, to string) error {
				if stage == "rename" {
					return injected
				}
				return os.Rename(from, to)
			}
			if _, err := store.set(Config{JellyfinURL: "new.example"}, syncFile, rename); !errors.Is(err, injected) {
				t.Fatalf("Set error = %v, want injected error", err)
			}
			if got := store.Get(); got != first || store.revision != 1 {
				t.Fatalf("effective configuration changed: %v, revision %d", got, store.revision)
			}
			reopened := NewConfigStore(path)
			if got := reopened.Get(); got != first || reopened.revision != 1 || reopened.recoveryErr != nil {
				t.Fatalf("reopened configuration changed: %v, revision %d, error %v", got, reopened.revision, reopened.recoveryErr)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 {
				t.Fatalf("unexpected temporary files: %v, error %v", entries, err)
			}
		})
	}
}

func TestConfigStoreFailedRollbackRequiresRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	store := NewConfigStore(path)
	first, err := store.Set(Config{JellyfinURL: "old.example"})
	if err != nil {
		t.Fatal(err)
	}
	directorySyncs := 0
	syncFile := func(file *os.File) error {
		if file.Name() == dir {
			directorySyncs++
			if directorySyncs == 2 {
				return errors.New("injected directory sync failure")
			}
		}
		return file.Sync()
	}
	renames := 0
	rename := func(from, to string) error {
		renames++
		if renames == 2 {
			return errors.New("injected rollback failure")
		}
		return os.Rename(from, to)
	}
	if _, err := store.set(Config{JellyfinURL: "new.example"}, syncFile, rename); !errors.Is(err, errConfigRecovery) {
		t.Fatalf("Set error = %v, want recovery error", err)
	}
	if got := store.Get(); got != first || store.revision != 1 {
		t.Fatalf("uncommitted state was published: %v, revision %d", got, store.revision)
	}
	if _, err := store.Set(Config{}); !errors.Is(err, errConfigRecovery) {
		t.Fatalf("Set after failed rollback error = %v, want recovery error", err)
	}
	reopened := NewConfigStore(path)
	if _, err := reopened.snapshot(); !errors.Is(err, errConfigRecovery) {
		t.Fatalf("restart read error = %v, want recovery error", err)
	}
	if _, err := reopened.Set(Config{}); !errors.Is(err, errConfigRecovery) {
		t.Fatalf("restart write error = %v, want recovery error", err)
	}
	if got := NewConfigStore(path + ".previous").Get(); got != first {
		t.Fatalf("retained rollback file lost committed configuration: %v", got)
	}
}

func TestConfigStoreRecoveryFromInvalidFiles(t *testing.T) {
	for name, payload := range map[string]string{
		"truncated":        `{"jellyfinUrl":"http://old.example:8096",`,
		"unknown version":  `{"schemaVersion":2,"revision":1,"jellyfinUrl":"old.example"}`,
		"invalid version":  `{"schemaVersion":null,"revision":null,"jellyfinUrl":"old.example"}`,
		"invalid revision": `{"schemaVersion":1,"revision":0,"jellyfinUrl":"old.example"}`,
		"invalid URL":      `{"jellyfinUrl":"ftp://old.example"}`,
		"invalid type":     `{"jellyfinUrl":17}`,
		"null URL":         `{"jellyfinUrl":null}`,
		"null payload":     `null`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(payload), 0o600); err != nil {
				t.Fatal(err)
			}
			store := NewConfigStore(path)
			mux := http.NewServeMux()
			registerConfigRoutes(mux, store)
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				request := httptest.NewRequest(method, "/api/config", strings.NewReader(`{"jellyfinUrl":"new.example"}`))
				request.RemoteAddr = "127.0.0.1:32145"
				response := httptest.NewRecorder()
				mux.ServeHTTP(response, request)
				if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), errConfigRecovery.Error()) {
					t.Fatalf("%s returned %d %s, want recovery response", method, response.Code, response.Body)
				}
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != payload {
				t.Fatalf("invalid input file changed: %q, error %v", got, err)
			}
		})
	}
}

func TestConfigStoreLegacyAndConcurrentRevisions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"jellyfinUrl":"legacy.example"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewConfigStore(path)
	if got := store.Get().JellyfinURL; got != "http://legacy.example:8096" || store.revision != 0 {
		t.Fatalf("legacy configuration = %q, revision %d", got, store.revision)
	}
	const writes = 16
	var wg sync.WaitGroup
	for i := 0; i < writes; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := store.Set(Config{JellyfinURL: fmt.Sprintf("host-%d.example", i)}); err != nil {
				t.Errorf("Set %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	reopened := NewConfigStore(path)
	if reopened.revision != writes || !strings.HasSuffix(reopened.Get().JellyfinURL, ".example:8096") || reopened.Get() != store.Get() {
		t.Fatalf("reopened revision = %d, configuration = %v, effective = %v", reopened.revision, reopened.Get(), store.Get())
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("expected a private configuration file, got %v, error %v", info, err)
	}
}

func TestConfigStoreRestartIgnoresIncompleteTempFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	old := `{"schemaVersion":1,"revision":7,"jellyfinUrl":"old.example"}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".pitv-config-interrupted"), []byte(`{"schemaVersion":1,`), 0o600); err != nil {
		t.Fatal(err)
	}
	reopened := NewConfigStore(path)
	if reopened.revision != 7 || reopened.Get().JellyfinURL != "http://old.example:8096" || reopened.recoveryErr != nil {
		t.Fatalf("restart selected invalid state: %v, revision %d, error %v", reopened.Get(), reopened.revision, reopened.recoveryErr)
	}
}

func TestConfigStoreRejectsMalformedUpdates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	store := NewConfigStore(path)
	first, err := store.Set(Config{JellyfinURL: "old.example"})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerConfigRoutes(mux, store)
	for _, payload := range []string{
		`null`,
		`{}`,
		`{"jellyfinUrl":null}`,
		`{"jellyfinUrl":""} {}`,
		`{"jellyfinUrl":"","revision":9}`,
		`{"jellyfinUrl":""}` + strings.Repeat(" ", 8<<10),
	} {
		request := httptest.NewRequest(http.MethodPost, "/api/config", strings.NewReader(payload))
		request.RemoteAddr = "127.0.0.1:32145"
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Errorf("malformed update returned %d, want %d", response.Code, http.StatusBadRequest)
		}
	}
	if got := NewConfigStore(path); got.Get() != first || got.revision != 1 {
		t.Fatalf("malformed updates changed persisted config: %v, revision %d", got.Get(), got.revision)
	}
}
