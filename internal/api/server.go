package api

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/pkg/browser"

	"github.com/bmctool/bmctool/internal/config"
	"github.com/bmctool/bmctool/internal/webui"
)

// NewHandler returns API + embedded SPA in one handler (browser and desktop).
func NewHandler(cfg config.Config) http.Handler {
	apiHandler := NewAPIHandler(cfg)
	uiFS, uiErr := webui.FS()

	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" {
			apiHandler.ServeHTTP(w, r)
			return
		}
		if uiErr != nil {
			writeJSON(w, http.StatusOK, map[string]string{
				"message": "BMCTool API is running. Build web/ to embed the UI.",
			})
			return
		}
		serveSPA(w, r, uiFS)
	})
	return withCORS(root)
}

// ListenAndServeOpen starts browser mode and optionally opens the system browser.
func ListenAndServeOpen(cfg config.Config, openBrowser bool) error {
	handler := NewHandler(cfg)
	slog.Info("BMCTool listening", "addr", cfg.Listen)
	if openBrowser {
		go func() {
			time.Sleep(300 * time.Millisecond)
			url := fmt.Sprintf("http://%s", cfg.Listen)
			if err := browser.OpenURL(url); err != nil {
				slog.Warn("open browser failed", "err", err, "url", url)
			}
		}()
	}
	return http.ListenAndServe(cfg.Listen, handler)
}

func serveSPA(w http.ResponseWriter, r *http.Request, uiFS fs.FS) {
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		http.ServeFileFS(w, r, uiFS, "index.html")
		return
	}
	if _, err := fs.Stat(uiFS, path); err == nil {
		http.ServeFileFS(w, r, uiFS, path)
		return
	}
	http.ServeFileFS(w, r, uiFS, "index.html")
}

type openSessionRequest struct {
	BaseURL            string `json:"baseUrl"`
	Username           string `json:"username"`
	Password           string `json:"password"`
	InsecureSkipVerify bool   `json:"insecureSkipVerify"`
	Auth               string `json:"auth"`
}

type debugRequest struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	msg := "error"
	if err != nil {
		msg = err.Error()
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "http://127.0.0.1:5173" || origin == "http://localhost:5173" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
