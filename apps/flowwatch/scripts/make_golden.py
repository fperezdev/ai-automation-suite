#!/usr/bin/env python3
"""Genera apps/flowwatch/samples/golden.json: 30 casos con resultado esperado.

    python3 scripts/make_golden.py

Determinista: los eventos y los p50/p95 esperados se calculan aquí con la misma
definición del API (rango más cercano), así el eval compara contra un valor
fijado de antemano y no contra lo que devuelva el servidor.
"""
import json
import math
from datetime import datetime, timedelta, timezone
from pathlib import Path

HERE = Path(__file__).resolve().parent
OUT = HERE.parent / "samples" / "golden.json"
T0 = datetime(2026, 11, 1, 12, 0, 0, tzinfo=timezone.utc)


def pct(samples, p):
    s = sorted(samples)
    rank = max(1, math.ceil(p / 100 * len(s))) - 1
    return s[min(rank, len(s) - 1)]


def ev(run_id, flow, status, dur_ms, offset_s=0, error=None, items=3, meta=None):
    start = T0 + timedelta(seconds=offset_s)
    end = start + timedelta(milliseconds=dur_ms)
    e = {
        "flow": flow,
        "run_id": run_id,
        "status": status,
        "started_at": start.isoformat().replace("+00:00", "Z"),
        "finished_at": end.isoformat().replace("+00:00", "Z"),
        "items": items,
    }
    if error:
        e["error"] = error
    if meta:
        e["meta"] = meta
    return e


checks = []

# --- 10 payloads inválidos (400 + código atómico) ------------------------------
invalid = [
    ("invalid_flow", {"flow": "Bad_Flow", "run_id": "gkbad1", "status": "ok"}, "invalid_flow"),
    ("invalid_run_id", {"flow": "gkbad", "run_id": "x"}, "invalid_run_id"),
    ("invalid_status", {"flow": "gkbad", "run_id": "gkbad3", "status": "done"}, "invalid_status"),
    ("invalid_error", {"flow": "gkbad", "run_id": "gkbad4", "status": "error"}, "invalid_error"),
    ("invalid_items", {"flow": "gkbad", "run_id": "gkbad6", "status": "ok", "items": -1}, "invalid_items"),
    ("invalid_meta", {"flow": "gkbad", "run_id": "gkbad7", "status": "ok",
                      "meta": {"blob": "x" * 9000}}, "invalid_meta"),
]
for cid, extra, code in invalid:
    body = {
        "flow": extra.get("flow", "gkbad"),
        "run_id": extra.get("run_id", "gkbad0"),
        "status": extra.get("status", "ok"),
        "started_at": "2026-11-01T12:00:00Z",
        "finished_at": "2026-11-01T12:00:01Z",
    }
    body.update({k: v for k, v in extra.items() if k not in ("flow", "run_id", "status")})
    checks.append({"id": cid, "kind": "http", "flow": "{ts}-" + extra.get("flow", "gkbad"),
                   "body": body, "expect": {"status": 400, "code": code}})

checks.append({"id": "invalid_window-invertida", "kind": "http", "flow": "{ts}-gkbad",
               "body": {"flow": "{ts}-gkbad", "run_id": "gkbad5", "status": "ok",
                        "started_at": "2026-11-01T12:00:05Z", "finished_at": "2026-11-01T12:00:01Z"},
               "expect": {"status": 400, "code": "invalid_window"}})
checks.append({"id": "invalid_window-sin-marca", "kind": "http", "flow": "{ts}-gkbad",
               "body": {"flow": "{ts}-gkbad", "run_id": "gkbad8", "status": "ok",
                        "finished_at": "2026-11-01T12:00:01Z"},
               "expect": {"status": 400, "code": "invalid_window"}})
checks.append({"id": "invalid_json-campo", "kind": "raw", "flow": "{ts}-gkbad",
               "raw": '{"flow":"{ts}-gkbad","run_id":"gkbad9","status":"ok","started_at":"2026-11-01T12:00:00Z","finished_at":"2026-11-01T12:00:01Z","extra":1}',
               "expect": {"status": 400, "code": "invalid_json"}})
checks.append({"id": "invalid_json-roto", "kind": "raw", "flow": "{ts}-gkbad",
               "raw": '{"flow":', "expect": {"status": 400, "code": "invalid_json"}})

# --- eventos aceptados --------------------------------------------------------
ok_evs = [
    ("ok-1", ev("{ts}-ok-1", "{ts}-gk-ok", "ok", 120, 0)),
    ("ok-2", ev("{ts}-ok-2", "{ts}-gk-ok", "ok", 900, 60)),
    ("ok-3", ev("{ts}-ok-3", "{ts}-gk-ok", "ok", 1500, 120, items=7)),
    ("ok-4", ev("{ts}-ok-4", "{ts}-gk-ok", "ok", 2910, 180)),
    ("ok-5", ev("{ts}-ok-5", "{ts}-gk-ok", "ok", 4820, 240, meta={"tenant": "sonrisa"})),
]
for cid, body in ok_evs:
    checks.append({"id": cid, "kind": "accept", "flow": "{ts}-gk-ok", "body": body,
                   "expect": {"status": 202}})

caida = [
    ("caida-1", ev("{ts}-caida-1", "{ts}-gk-caida", "error", 500, 300, error="timeout upstream")),
    ("caida-2", ev("{ts}-caida-2", "{ts}-gk-caida", "error", 600, 360, error="timeout upstream")),
    ("caida-3", ev("{ts}-caida-3", "{ts}-gk-caida", "error", 700, 420, error="timeout upstream")),
]
for cid, body in caida:
    checks.append({"id": cid, "kind": "accept", "flow": "{ts}-gk-caida", "body": body,
                   "expect": {"status": 202}})

recupera = [
    ("rec-1", ev("{ts}-rec-1", "{ts}-gk-recupera", "error", 300, 480, error="boom")),
    ("rec-2", ev("{ts}-rec-2", "{ts}-gk-recupera", "error", 300, 540, error="boom")),
    ("rec-3", ev("{ts}-rec-3", "{ts}-gk-recupera", "error", 300, 600, error="boom")),
    ("rec-4", ev("{ts}-rec-4", "{ts}-gk-recupera", "ok", 300, 660)),
    ("rec-5", ev("{ts}-rec-5", "{ts}-gk-recupera", "error", 300, 720, error="boom")),
]
for cid, body in recupera:
    checks.append({"id": cid, "kind": "accept", "flow": "{ts}-gk-recupera", "body": body,
                   "expect": {"status": 202}})

# --- duplicado ---------------------------------------------------------------
first = ev("{ts}-dup-1", "{ts}-gk-dup", "ok", 100, 780)
checks.append({"id": "dup-1", "kind": "accept", "flow": "{ts}-gk-dup", "body": first,
               "expect": {"status": 202}})
checks.append({"id": "dup-2-reenvio", "kind": "http", "flow": "{ts}-gk-dup", "body": first,
               "expect": {"status": 409, "code": "duplicate_run"}})

# --- summaries ---------------------------------------------------------------
summaries = [
    ("sum-ok", "{ts}-gk-ok", [120, 900, 1500, 2910, 4820], 0),
    ("sum-caida", "{ts}-gk-caida", [500, 600, 700], 3),
    ("sum-recupera", "{ts}-gk-recupera", [300, 300, 300, 300, 300], 4),
]
for cid, flow, durs, errs in summaries:
    checks.append({"id": cid, "kind": "summary", "flow": flow,
                   "expect": {"runs": len(durs), "errors": errs,
                              "p50_ms": pct(durs, 50), "p95_ms": pct(durs, 95)}})

# --- alertas -----------------------------------------------------------------
checks.append({"id": "alert-caida", "kind": "alerts", "flow": "{ts}-gk-caida", "expect": 1})
checks.append({"id": "alert-recupera", "kind": "alerts", "flow": "{ts}-gk-recupera", "expect": 1})

golden = {"version": 1, "generated_by": "make_golden.py", "checks": checks}
OUT.parent.mkdir(parents=True, exist_ok=True)
OUT.write_text(json.dumps(golden, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
print(f"{len(checks)} checks -> {OUT}")
for c in checks:
    if c["kind"] in ("summary", "alerts"):
        print(f"  {c['id']}: {c['expect']}")
