package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/pkg/browser"

	"github.com/bmctool/bmctool/internal/config"
	"github.com/bmctool/bmctool/internal/dhcp"
	"github.com/bmctool/bmctool/internal/discovery"
	"github.com/bmctool/bmctool/internal/ipmi"
	"github.com/bmctool/bmctool/internal/redfish"
)

// NewAPIHandler returns the JSON API only (no static UI).
// Suitable for Wails AssetServer.Handler and for mounting under ListenAndServe.
func NewAPIHandler(cfg config.Config) http.Handler {
	mgr := redfish.NewManager()
	ipmiMgr := ipmi.NewManager()
	dhcpSvc := dhcp.NewService(cfg.DataDir)
	discoverySvc := discovery.NewService()
	mux := http.NewServeMux()
	registerDHCPRoutes(mux, dhcpSvc)
	registerDiscoveryRoutes(mux, discoverySvc)
	registerSettingsRoutes(mux, cfg)
	registerIPMIRoutes(mux, ipmiMgr)

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/v1/info", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"name":    "BMCTool",
			"listen":  cfg.Listen,
			"dataDir": cfg.DataDir,
			"mode":    "api",
		})
	})
	mux.HandleFunc("POST /api/v1/system/open-url", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			URL string `json:"url"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		raw := strings.TrimSpace(req.URL)
		if raw == "" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("url 不能为空"))
			return
		}
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("仅支持 http/https 链接"))
			return
		}
		if err := browser.OpenURL(u.String()); err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"ok": "true", "url": u.String()})
	})

	mux.HandleFunc("GET /api/v1/redfish/sessions", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"sessions": mgr.List()})
	})
	mux.HandleFunc("POST /api/v1/redfish/sessions", func(w http.ResponseWriter, r *http.Request) {
		var req openSessionRequest
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		auth := redfish.AuthMode(strings.ToLower(strings.TrimSpace(req.Auth)))
		if auth == "" {
			auth = redfish.AuthBasic
		}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		sess, err := mgr.Open(ctx, redfish.ConnectOptions{
			BaseURL:            req.BaseURL,
			Username:           req.Username,
			Password:           req.Password,
			InsecureSkipVerify: req.InsecureSkipVerify,
			Auth:               auth,
		})
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusCreated, sess)
	})
	mux.HandleFunc("DELETE /api/v1/redfish/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := mgr.Close(r.Context(), id); err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/v1/redfish/sessions/{id}/request", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		sess, err := mgr.Get(id)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		var req debugRequest
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		ex, err := sess.Client().DoRequest(ctx, redfish.RequestOptions{
			Method:  req.Method,
			Path:    req.Path,
			Headers: req.Headers,
			Body:    req.Body,
		})
		if ex != nil {
			status := http.StatusOK
			if err != nil && ex.StatusCode == 0 {
				status = http.StatusBadGateway
			}
			writeJSON(w, status, ex)
			return
		}
		writeErr(w, http.StatusBadGateway, err)
	})
	mux.HandleFunc("GET /api/v1/redfish/sessions/{id}/overview", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		sess, err := mgr.Get(id)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		ov, err := sess.Client().FetchOverview(ctx)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusOK, ov)
	})
	mux.HandleFunc("GET /api/v1/redfish/sessions/{id}/inventory", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		sess, err := mgr.Get(id)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
		defer cancel()
		inv, err := sess.Client().FetchInventory(ctx)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusOK, inv)
	})

	return mux
}
