package api

import (
	"net/http"

	"github.com/bmctool/bmctool/internal/dhcp"
	"github.com/bmctool/bmctool/internal/discovery"
)

func registerDiscoveryRoutes(mux *http.ServeMux, svc *discovery.Service) {
	mux.HandleFunc("GET /api/v1/discovery/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, svc.Snapshot())
	})
	mux.HandleFunc("GET /api/v1/discovery/interfaces", func(w http.ResponseWriter, r *http.Request) {
		list, err := dhcp.ListInterfaces()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"interfaces": list})
	})
	mux.HandleFunc("POST /api/v1/discovery/listen/start", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			InterfaceName string `json:"interfaceName"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := svc.Start(req.InterfaceName); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.Snapshot())
	})
	mux.HandleFunc("POST /api/v1/discovery/listen/stop", func(w http.ResponseWriter, r *http.Request) {
		if err := svc.Stop(); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.Snapshot())
	})
	mux.HandleFunc("DELETE /api/v1/discovery/hits", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, svc.ClearHits())
	})
}
