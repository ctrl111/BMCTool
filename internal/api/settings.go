package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/bmctool/bmctool/internal/config"
)

type settingsStore struct {
	mu           sync.Mutex
	cfg          config.Config
	activeListen string
}

type settingsDTO struct {
	Listen              string `json:"listen"`
	DataDir             string `json:"dataDir"`
	DefaultInsecureTLS  bool   `json:"defaultInsecureTls"`
	CredentialStore     string `json:"credentialStore"`
	RememberCredentials bool   `json:"rememberCredentials"`
	ConfigPath          string `json:"configPath"`
	DataDirAbs          string `json:"dataDirAbs,omitempty"`
	ActiveListen        string `json:"activeListen"`
	RestartRequired     bool   `json:"restartRequired"`
}

type settingsUpdateRequest struct {
	Listen              *string `json:"listen"`
	DataDir             *string `json:"dataDir"`
	DefaultInsecureTLS  *bool   `json:"defaultInsecureTls"`
	CredentialStore     *string `json:"credentialStore"`
	RememberCredentials *bool   `json:"rememberCredentials"`
}

func registerSettingsRoutes(mux *http.ServeMux, cfg config.Config) {
	store := &settingsStore{
		cfg:          cfg,
		activeListen: cfg.Listen,
	}

	mux.HandleFunc("GET /api/v1/settings", func(w http.ResponseWriter, r *http.Request) {
		store.mu.Lock()
		dto := toSettingsDTO(store.cfg, store.activeListen)
		store.mu.Unlock()
		writeJSON(w, http.StatusOK, dto)
	})

	mux.HandleFunc("PUT /api/v1/settings", func(w http.ResponseWriter, r *http.Request) {
		var req settingsUpdateRequest
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}

		store.mu.Lock()
		defer store.mu.Unlock()

		next := store.cfg
		if req.Listen != nil {
			next.Listen = *req.Listen
		}
		if req.DataDir != nil {
			next.DataDir = *req.DataDir
		}
		if req.DefaultInsecureTLS != nil {
			next.DefaultInsecureTLS = *req.DefaultInsecureTLS
		}
		if req.CredentialStore != nil {
			next.CredentialStore = *req.CredentialStore
		}
		if req.RememberCredentials != nil {
			next.RememberCredentials = *req.RememberCredentials
		}

		if err := config.Validate(next); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := ensureDataDir(next.DataDir); err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("无法创建数据目录: %w", err))
			return
		}
		if err := config.Save(next); err != nil {
			writeErr(w, http.StatusInternalServerError, fmt.Errorf("保存配置失败: %w", err))
			return
		}

		store.cfg = next
		writeJSON(w, http.StatusOK, toSettingsDTO(store.cfg, store.activeListen))
	})
}

func toSettingsDTO(cfg config.Config, activeListen string) settingsDTO {
	abs := ""
	if p, err := filepath.Abs(cfg.DataDir); err == nil {
		abs = p
	}
	return settingsDTO{
		Listen:              cfg.Listen,
		DataDir:             cfg.DataDir,
		DefaultInsecureTLS:  cfg.DefaultInsecureTLS,
		CredentialStore:     cfg.CredentialStore,
		RememberCredentials: cfg.RememberCredentials,
		ConfigPath:          config.ConfigFilePath(),
		DataDirAbs:          abs,
		ActiveListen:        activeListen,
		RestartRequired:     cfg.Listen != activeListen,
	}
}

func ensureDataDir(dir string) error {
	return os.MkdirAll(dir, 0o755)
}
