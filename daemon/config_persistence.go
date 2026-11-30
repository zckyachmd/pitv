package main

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
)

const configSchemaVersion = 1

var (
	errInvalidConfig  = errors.New("invalid Jellyfin server URL")
	errConfigRecovery = errors.New("configuration requires local recovery")
)

type savedConfig struct {
	SchemaVersion uint64 `json:"schemaVersion"`
	Revision      uint64 `json:"revision"`
	Config
}

type ConfigStore struct {
	path        string
	mu          sync.RWMutex
	data        Config
	revision    uint64
	recoveryErr error
}

func NewConfigStore(path string) *ConfigStore {
	cs := &ConfigStore{path: path}
	if _, err := os.Lstat(path + ".previous"); !errors.Is(err, os.ErrNotExist) {
		if err == nil {
			err = errors.New("previous configuration retained after an interrupted write")
		}
		cs.requireRecovery(err)
		return cs
	}
	payload, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cs
	}
	if err == nil {
		var stored savedConfig
		stored, err = decodeSavedConfig(payload)
		if err == nil {
			cs.data, cs.revision = stored.Config, stored.Revision
			return cs
		}
	}
	cs.requireRecovery(err)
	return cs
}

func decodeSavedConfig(payload []byte) (savedConfig, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		return savedConfig{}, errors.New("malformed configuration JSON")
	}
	var stored savedConfig
	if value := fields["jellyfinUrl"]; len(value) == 0 || string(value) == "null" ||
		json.Unmarshal(value, &stored.JellyfinURL) != nil {
		return savedConfig{}, errors.New("missing or invalid jellyfinUrl")
	}
	version, revision := fields["schemaVersion"], fields["revision"]
	if version != nil || revision != nil {
		if json.Unmarshal(version, &stored.SchemaVersion) != nil ||
			stored.SchemaVersion != configSchemaVersion {
			return savedConfig{}, errors.New("unsupported configuration schema")
		}
		if json.Unmarshal(revision, &stored.Revision) != nil || stored.Revision == 0 {
			return savedConfig{}, errors.New("invalid configuration revision")
		}
	}
	for key := range fields {
		if key != "jellyfinUrl" && key != "schemaVersion" && key != "revision" {
			return savedConfig{}, errors.New("unknown field in saved configuration")
		}
	}
	config, err := normalizeConfig(stored.Config)
	stored.Config = config
	return stored, err
}

func normalizeConfig(c Config) (Config, error) {
	if c.JellyfinURL != "" {
		normalized, err := normalizeServerURL(c.JellyfinURL)
		if err != nil {
			return Config{}, errInvalidConfig
		}
		c.JellyfinURL = normalized
	}
	return c, nil
}

func (cs *ConfigStore) Get() Config {
	c, _ := cs.snapshot()
	return c
}

func (cs *ConfigStore) snapshot() (Config, error) {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	return cs.data, cs.recoveryErr
}

func (cs *ConfigStore) Set(c Config) (Config, error) {
	return cs.set(c, (*os.File).Sync, os.Rename)
}

func (cs *ConfigStore) set(c Config, syncFile func(*os.File) error, rename func(string, string) error) (Config, error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if cs.recoveryErr != nil {
		return Config{}, cs.recoveryErr
	}
	c, err := normalizeConfig(c)
	if err != nil {
		return Config{}, err
	}
	revision := cs.revision + 1
	if revision == 0 {
		return Config{}, errors.New("configuration revision exhausted")
	}
	payload, err := json.MarshalIndent(savedConfig{configSchemaVersion, revision, c}, "", "  ")
	if err != nil {
		return Config{}, err
	}
	if err := persistConfig(cs.path, payload, syncFile, rename); err != nil {
		if errors.Is(err, errConfigRecovery) {
			cs.requireRecovery(err)
		}
		return Config{}, err
	}
	cs.data, cs.revision = c, revision
	return c, nil
}

func (cs *ConfigStore) requireRecovery(err error) {
	cs.recoveryErr = errors.Join(errConfigRecovery, err)
	log.Printf("configuration at %s: %v", cs.path, cs.recoveryErr)
}

func persistConfig(path string, payload []byte, syncFile func(*os.File) error, rename func(string, string) error) error {
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()

	tmp, err := os.CreateTemp(dir.Name(), ".pitv-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(payload)
	if writeErr == nil {
		writeErr = syncFile(tmp)
	}
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}

	// Keep a durable guard until the candidate or restored previous file is synced.
	backup := path + ".previous"
	hadPrevious := true
	if err := os.Link(path, backup); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			if errors.Is(err, os.ErrExist) {
				return errors.Join(errConfigRecovery, err)
			}
			return err
		}
		hadPrevious = false
		marker, err := os.OpenFile(backup, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				return errors.Join(errConfigRecovery, err)
			}
			return err
		}
		if err := errors.Join(syncFile(marker), marker.Close()); err != nil {
			return clearConfigGuard(dir, backup, syncFile, err)
		}
	}
	if err := syncFile(dir); err != nil {
		return clearConfigGuard(dir, backup, syncFile, err)
	}
	if err := rename(tmp.Name(), path); err != nil {
		return clearConfigGuard(dir, backup, syncFile, err)
	}
	if err := syncFile(dir); err != nil {
		var rollbackErr error
		if hadPrevious {
			rollbackErr = os.Link(backup, tmp.Name())
			if rollbackErr == nil {
				rollbackErr = rename(tmp.Name(), path)
			}
		} else {
			rollbackErr = os.Remove(path)
		}
		if rollbackErr == nil {
			rollbackErr = syncFile(dir)
		}
		if rollbackErr != nil {
			return errors.Join(errConfigRecovery, err, rollbackErr)
		}
		return clearConfigGuard(dir, backup, syncFile, err)
	}
	return clearConfigGuard(dir, backup, syncFile, nil)
}

func clearConfigGuard(dir *os.File, backup string, syncFile func(*os.File) error, operationErr error) error {
	if err := os.Remove(backup); err != nil {
		return errors.Join(errConfigRecovery, operationErr, err)
	}
	// The active file has already been synced or was never replaced.
	// An unsynced guard removal can only force recovery on a later restart.
	if err := syncFile(dir); err != nil {
		log.Printf("configuration recovery marker cleanup: %v", err)
	}
	return operationErr
}
