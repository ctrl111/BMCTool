package api

import (
	"context"
	"net/http"
	"time"

	"github.com/bmctool/bmctool/internal/dhcp"
)

func registerDHCPRoutes(mux *http.ServeMux, svc *dhcp.Service) {
	mux.HandleFunc("GET /api/v1/dhcp/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, svc.Snapshot())
	})
	mux.HandleFunc("GET /api/v1/dhcp/interfaces", func(w http.ResponseWriter, r *http.Request) {
		list, err := dhcp.ListInterfaces()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"interfaces": list})
	})
	mux.HandleFunc("PUT /api/v1/dhcp/config", func(w http.ResponseWriter, r *http.Request) {
		var cfg dhcp.Config
		if err := decodeJSON(r, &cfg); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := svc.UpdateConfig(cfg); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.Snapshot())
	})
	mux.HandleFunc("POST /api/v1/dhcp/apply", func(w http.ResponseWriter, r *http.Request) {
		var cfg dhcp.Config
		if err := decodeJSON(r, &cfg); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := svc.ApplyAndMaybeStart(ctx, cfg); err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.Snapshot())
	})
	mux.HandleFunc("POST /api/v1/dhcp/start", func(w http.ResponseWriter, r *http.Request) {
		if err := svc.Start(r.Context()); err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.Snapshot())
	})
	mux.HandleFunc("POST /api/v1/dhcp/stop", func(w http.ResponseWriter, r *http.Request) {
		if err := svc.Stop(); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.Snapshot())
	})
	mux.HandleFunc("POST /api/v1/dhcp/ping", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Target string `json:"target"`
			Source string `json:"source"` // local IPv4 on the selected NIC
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		res, err := dhcp.Ping(ctx, req.Target, req.Source)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("DELETE /api/v1/dhcp/leases/{mac}", func(w http.ResponseWriter, r *http.Request) {
		mac := r.PathValue("mac")
		if err := svc.DeleteLease(mac); err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.Snapshot())
	})
	mux.HandleFunc("POST /api/v1/dhcp/scan-pool", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		st, err := svc.ScanPool(ctx)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, st)
	})
	mux.HandleFunc("POST /api/v1/dhcp/verify-leases", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		st, err := svc.RefreshLeaseLiveness(ctx)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, st)
	})
	mux.HandleFunc("PUT /api/v1/dhcp/reservations", func(w http.ResponseWriter, r *http.Request) {
		var req dhcp.Reservation
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := svc.UpsertReservation(req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.Snapshot())
	})
	mux.HandleFunc("DELETE /api/v1/dhcp/reservations/{mac}", func(w http.ResponseWriter, r *http.Request) {
		mac := r.PathValue("mac")
		if err := svc.DeleteReservation(mac); err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, svc.Snapshot())
	})
	mux.HandleFunc("DELETE /api/v1/dhcp/logs", func(w http.ResponseWriter, r *http.Request) {
		svc.ClearLogs()
		writeJSON(w, http.StatusOK, svc.Snapshot())
	})
}
