// Package rules contiene la validación determinista y los cálculos del plan
// docs/plan-flowwatch.md. Sin LLM, sin estado: funciones puras.
package rules

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"sort"
	"time"
)

const (
	MaxMetaBytes = 8 * 1024
	MaxBodyBytes = 64 * 1024
)

var (
	flowRe = regexp.MustCompile(`^[a-z0-9-]{2,40}$`)
	runRe  = regexp.MustCompile(`^[A-Za-z0-9_-]{6,64}$`)
)

// Event es el payload aceptado por POST /v1/events.
type Event struct {
	Flow       string          `json:"flow"`
	RunID      string          `json:"run_id"`
	Status     string          `json:"status"`
	StartedAt  time.Time       `json:"started_at"`
	FinishedAt time.Time       `json:"finished_at"`
	Items      *int            `json:"items"`
	Error      string          `json:"error"`
	Meta       json.RawMessage `json:"meta"`
}

// ValidationError lleva el código atómico que devuelve el API en 400.
type ValidationError struct {
	Code string `json:"code"`
	Msg  string `json:"message"`
}

func (e *ValidationError) Error() string { return e.Code + ": " + e.Msg }

func fail(code, msg string) error { return &ValidationError{Code: code, Msg: msg} }

// ValidateBody valida el JSON crudo y devuelve el evento normalizado.
func ValidateBody(body []byte) (*Event, error) {
	if len(body) > MaxBodyBytes {
		return nil, fail("body_too_large", "el cuerpo supera 64 KB")
	}
	var ev Event
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ev); err != nil {
		return nil, fail("invalid_json", "JSON inválido o campo desconocido")
	}
	if err := ev.validate(); err != nil {
		return nil, err
	}
	return &ev, nil
}

func (e *Event) validate() error {
	if !flowRe.MatchString(e.Flow) {
		return fail("invalid_flow", "flow debe ser slug [a-z0-9-] de 2 a 40")
	}
	if !runRe.MatchString(e.RunID) {
		return fail("invalid_run_id", "run_id debe tener 6 a 64 caracteres [A-Za-z0-9_-]")
	}
	if e.Status != "ok" && e.Status != "error" {
		return fail("invalid_status", "status debe ser ok o error")
	}
	if e.StartedAt.IsZero() || e.FinishedAt.IsZero() {
		return fail("invalid_window", "started_at y finished_at son requeridos")
	}
	if e.FinishedAt.Before(e.StartedAt) {
		return fail("invalid_window", "finished_at no puede ser anterior a started_at")
	}
	if e.Status == "error" && e.Error == "" {
		return fail("invalid_error", "status=error exige el campo error")
	}
	if e.Items != nil && *e.Items < 0 {
		return fail("invalid_items", "items no puede ser negativo")
	}
	if len(e.Meta) > 0 {
		if len(e.Meta) > MaxMetaBytes {
			return fail("invalid_meta", "meta supera 8 KB")
		}
		var probe any
		if err := json.Unmarshal(e.Meta, &probe); err != nil {
			return fail("invalid_meta", "meta debe ser JSON válido")
		}
	}
	return nil
}

// DurationMS es la duración medida de la corrida.
func (e *Event) DurationMS() int64 {
	return e.FinishedAt.Sub(e.StartedAt).Milliseconds()
}

// Percentile calcula p50/p95 por rango más cercano sobre datos ya medidos.
// Devuelve 0 si no hay muestras.
func Percentile(samples []int64, p float64) int64 {
	if len(samples) == 0 {
		return 0
	}
	s := append([]int64(nil), samples...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	rank := int(math.Ceil(p/100*float64(len(s)))) - 1
	if rank < 0 {
		rank = 0
	}
	if rank >= len(s) {
		rank = len(s) - 1
	}
	return s[rank]
}

// ErrDuplicate marca un run_id ya registrado.
var ErrDuplicate = errors.New("duplicate run_id")
