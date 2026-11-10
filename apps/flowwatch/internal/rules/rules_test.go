package rules

import (
	"encoding/json"
	"testing"
)

func TestValidateBody(t *testing.T) {
	base := `"flow":"invoiceflow","run_id":"run-0001","status":"ok","started_at":"2026-11-09T12:00:00Z","finished_at":"2026-11-09T12:00:03Z"`

	cases := []struct {
		name string
		body string
		code string // "" = válido
	}{
		{"valido", "{" + base + "}", ""},
		{"error con mensaje", `{"flow":"a1","run_id":"run-0002","status":"error","started_at":"2026-11-09T12:00:00Z","finished_at":"2026-11-09T12:00:01Z","error":"boom"}`, ""},
		{"flow invalido", `{"flow":"Invoice_Flow","run_id":"run-0003","status":"ok","started_at":"2026-11-09T12:00:00Z","finished_at":"2026-11-09T12:00:01Z"}`, "invalid_flow"},
		{"run_id corto", `{"flow":"a1","run_id":"x","status":"ok","started_at":"2026-11-09T12:00:00Z","finished_at":"2026-11-09T12:00:01Z"}`, "invalid_run_id"},
		{"status invalido", `{"flow":"a1","run_id":"run-0004","status":"done","started_at":"2026-11-09T12:00:00Z","finished_at":"2026-11-09T12:00:01Z"}`, "invalid_status"},
		{"error sin mensaje", `{"flow":"a1","run_id":"run-0005","status":"error","started_at":"2026-11-09T12:00:00Z","finished_at":"2026-11-09T12:00:01Z"}`, "invalid_error"},
		{"ventana invertida", `{"flow":"a1","run_id":"run-0006","status":"ok","started_at":"2026-11-09T12:00:05Z","finished_at":"2026-11-09T12:00:01Z"}`, "invalid_window"},
		{"items negativo", `{"flow":"a1","run_id":"run-0007","status":"ok","started_at":"2026-11-09T12:00:00Z","finished_at":"2026-11-09T12:00:01Z","items":-1}`, "invalid_items"},
		{"json roto", `{"flow":`, "invalid_json"},
		{"campo desconocido", `{"flow":"a1","run_id":"run-0008","status":"ok","started_at":"2026-11-09T12:00:00Z","finished_at":"2026-11-09T12:00:01Z","extra":1}`, "invalid_json"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ValidateBody([]byte(c.body))
			if c.code == "" {
				if err != nil {
					t.Fatalf("esperaba válido, dio %v", err)
				}
				return
			}
			ve, ok := err.(*ValidationError)
			if !ok {
				t.Fatalf("esperaba *ValidationError, dio %T (%v)", err, err)
			}
			if ve.Code != c.code {
				t.Fatalf("código %q, esperaba %q", ve.Code, c.code)
			}
		})
	}
}

func TestPercentile(t *testing.T) {
	cases := []struct {
		in   []int64
		p    float64
		want int64
	}{
		{nil, 50, 0},
		{[]int64{5}, 95, 5},
		{[]int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, 50, 5},
		{[]int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, 95, 10},
		{[]int64{100, 20, 300, 40}, 50, 40},
	}
	for _, c := range cases {
		if got := Percentile(c.in, c.p); got != c.want {
			t.Fatalf("Percentile(%v,%v)=%d, esperaba %d", c.in, c.p, got, c.want)
		}
	}
}

func TestDurationMS(t *testing.T) {
	ev, err := ValidateBody([]byte(`{"flow":"a1","run_id":"run-0009","status":"ok","started_at":"2026-11-09T12:00:00Z","finished_at":"2026-11-09T12:00:02.910Z"}`))
	if err != nil {
		t.Fatal(err)
	}
	if ev.DurationMS() != 2910 {
		t.Fatalf("duration %d, esperaba 2910", ev.DurationMS())
	}
	if string(ev.Meta) != "" {
		t.Fatalf("meta debería venir vacía, dio %s", ev.Meta)
	}
	_ = json.Valid([]byte(`{}`))
}
