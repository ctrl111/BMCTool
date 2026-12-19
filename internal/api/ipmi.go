package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/bmctool/bmctool/internal/ipmi"
)

func registerIPMIRoutes(mux *http.ServeMux, mgr *ipmi.Manager) {
	mux.HandleFunc("GET /api/v1/ipmi/sessions", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"sessions": mgr.List()})
	})

	mux.HandleFunc("POST /api/v1/ipmi/sessions", func(w http.ResponseWriter, r *http.Request) {
		var req ipmi.ConnectOptions
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		sess, err := mgr.Open(ctx, req)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusCreated, sess)
	})

	mux.HandleFunc("DELETE /api/v1/ipmi/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := mgr.Close(r.Context(), id); err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /api/v1/ipmi/sessions/{id}/device", func(w http.ResponseWriter, r *http.Request) {
		sess, err := mgr.Get(r.PathValue("id"))
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		dev, err := sess.Client().FetchDeviceID(ctx)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusOK, dev)
	})

	mux.HandleFunc("GET /api/v1/ipmi/sessions/{id}/chassis", func(w http.ResponseWriter, r *http.Request) {
		sess, err := mgr.Get(r.PathValue("id"))
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		st, err := sess.Client().FetchChassisStatus(ctx)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	mux.HandleFunc("POST /api/v1/ipmi/sessions/{id}/chassis/control", func(w http.ResponseWriter, r *http.Request) {
		sess, err := mgr.Get(r.PathValue("id"))
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		var req struct {
			Action string `json:"action"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		action := ipmi.PowerAction(strings.ToLower(strings.TrimSpace(req.Action)))
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := sess.Client().ChassisControl(ctx, action); err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		st, err := sess.Client().FetchChassisStatus(ctx)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":     true,
				"action": action,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"action":  action,
			"chassis": st,
		})
	})

	mux.HandleFunc("GET /api/v1/ipmi/sessions/{id}/sensors", func(w http.ResponseWriter, r *http.Request) {
		sess, err := mgr.Get(r.PathValue("id"))
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
		defer cancel()
		list, err := sess.Client().FetchSensors(ctx)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"sensors": list})
	})

	mux.HandleFunc("GET /api/v1/ipmi/sessions/{id}/sel", func(w http.ResponseWriter, r *http.Request) {
		sess, err := mgr.Get(r.PathValue("id"))
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
		defer cancel()
		info, infoErr := sess.Client().FetchSELInfo(ctx)
		entries, err := sess.Client().FetchSELEntries(ctx)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		out := map[string]any{"entries": entries}
		if infoErr == nil {
			out["info"] = info
		}
		writeJSON(w, http.StatusOK, out)
	})

	mux.HandleFunc("GET /api/v1/ipmi/sessions/{id}/sel/info", func(w http.ResponseWriter, r *http.Request) {
		sess, err := mgr.Get(r.PathValue("id"))
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		info, err := sess.Client().FetchSELInfo(ctx)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		writeJSON(w, http.StatusOK, info)
	})
}
