// Package server expone el contrato HTTP del ingestor.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"flowwatch/internal/rules"
	"flowwatch/internal/store"
)

type Server struct {
	Store *store.Store
	Queue *store.Queue
	Token string
}

// New construye el router con las rutas del plan.
func New(st *store.Store, q *store.Queue, token string) http.Handler {
	s := &Server{Store: st, Queue: q, Token: token}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/events", s.postEvent)
	mux.HandleFunc("GET /v1/flows/{flow}/summary", s.getSummary)
	mux.HandleFunc("GET /v1/flows/{flow}/runs", s.getRuns)
	mux.HandleFunc("GET /v1/flows", s.listFlows)
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /metrics", s.metrics)
	return mux
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) authorize(r *http.Request) bool {
	if s.Token == "" {
		return true
	}
	h := r.Header.Get("Authorization")
	return strings.TrimPrefix(h, "Bearer ") == s.Token && strings.HasPrefix(h, "Bearer ")
}

func (s *Server) postEvent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if !s.authorize(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"code": "unauthorized", "message": "token inválido o ausente"})
		return
	}
	body := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	for {
		n, err := r.Body.Read(tmp)
		if n > 0 {
			body = append(body, tmp[:n]...)
			if len(body) > rules.MaxBodyBytes {
				writeJSON(w, http.StatusBadRequest, rules.ValidationError{Code: "body_too_large", Msg: "el cuerpo supera 64 KB"})
				return
			}
		}
		if err != nil {
			break
		}
	}
	ev, err := rules.ValidateBody(body)
	if err != nil {
		var ve *rules.ValidationError
		if errors.As(err, &ve) {
			writeJSON(w, http.StatusBadRequest, ve)
			return
		}
		writeJSON(w, http.StatusBadRequest, rules.ValidationError{Code: "invalid_json", Msg: err.Error()})
		return
	}

	ok, err := s.Queue.RateOK(ctx, ev.Flow)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "redis_unavailable"})
		return
	}
	if !ok {
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"code": "rate_limited", "message": "más de 60 eventos/min para el flujo", "flow": ev.Flow})
		return
	}

	claimed, err := s.Queue.Claim(ctx, ev.RunID)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "redis_unavailable"})
		return
	}
	if !claimed {
		writeJSON(w, http.StatusConflict, map[string]string{"code": "duplicate_run", "message": "run_id ya registrado", "run_id": ev.RunID})
		return
	}

	if err := s.Queue.Push(ctx, ev); err != nil {
		s.Queue.Release(ctx, ev.RunID)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "queue_unavailable"})
		return
	}

	var payload any
	if len(ev.Meta) > 0 {
		_ = json.Unmarshal(ev.Meta, &payload)
	}
	_ = s.Store.InsertRaw(ctx, ev.Flow, ev.RunID, payload)

	depth, _ := s.Queue.Depth(ctx)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"accepted": true, "run_id": ev.RunID, "flow": ev.Flow, "queue_depth": depth,
	})
}

func (s *Server) getSummary(w http.ResponseWriter, r *http.Request) {
	flow := r.PathValue("flow")
	days := 7
	if v := r.URL.Query().Get("days"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 365 {
			days = n
		}
	}
	sum, err := s.Store.Summary(r.Context(), flow, days)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mongo_error", "detail": err.Error()})
		return
	}
	if sum.Runs > 0 {
		sum.ConsecErr = s.Queue.Consec(r.Context(), flow)
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *Server) getRuns(w http.ResponseWriter, r *http.Request) {
	flow := r.PathValue("flow")
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	runs, err := s.Store.Recent(r.Context(), flow, limit)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mongo_error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"flow": flow, "runs": runs, "count": len(runs)})
}

func (s *Server) listFlows(w http.ResponseWriter, r *http.Request) {
	flows, err := s.Store.DB.Collection("runs").Distinct(r.Context(), "flow", map[string]any{})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mongo_error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"flows": flows})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	out := map[string]any{"ok": true, "mongo": "ok", "redis": "ok"}
	code := http.StatusOK
	if err := s.Store.Ping(ctx); err != nil {
		out["ok"], out["mongo"] = false, "down: "+err.Error()
		code = http.StatusServiceUnavailable
	}
	if err := s.Queue.Ping(ctx); err != nil {
		out["ok"], out["redis"] = false, "down: "+err.Error()
		code = http.StatusServiceUnavailable
	} else if d, err := s.Queue.Depth(ctx); err == nil {
		out["queue_depth"] = d
	}
	writeJSON(w, code, out)
}

func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	depth, _ := s.Queue.Depth(ctx)
	flows, _ := s.Store.DB.Collection("runs").Distinct(ctx, "flow", map[string]any{})
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	var b strings.Builder
	b.WriteString("# HELP fw_queue_depth Eventos pendientes en la cola.\n")
	b.WriteString("# TYPE fw_queue_depth gauge\n")
	fmt.Fprintf(&b, "fw_queue_depth %d\n", depth)
	b.WriteString("# HELP fw_flows Flujos conocidos.\n")
	b.WriteString("# TYPE fw_flows gauge\n")
	fmt.Fprintf(&b, "fw_flows %d\n", len(flows))
	b.WriteString("# HELP fw_alerts_total Alertas enviadas por flujo.\n")
	b.WriteString("# TYPE fw_alerts_total counter\n")
	for _, f := range flows {
		if name, ok := f.(string); ok {
			fmt.Fprintf(&b, "fw_alerts_total{flow=%q} %d\n", name, s.Queue.Alerts(ctx, name))
		}
	}
	b.WriteString("# HELP fw_consecutive_errors Errores seguidos por flujo.\n")
	b.WriteString("# TYPE fw_consecutive_errors gauge\n")
	for _, f := range flows {
		if name, ok := f.(string); ok {
			fmt.Fprintf(&b, "fw_consecutive_errors{flow=%q} %d\n", name, s.Queue.Consec(ctx, name))
		}
	}
	_, _ = w.Write([]byte(b.String()))
}
