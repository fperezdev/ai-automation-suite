#!/usr/bin/env python3
"""Eval del set dorado de FlowWatch: 30 casos con resultado esperado.

    python3 scripts/fw_eval.py [--base http://127.0.0.1:8095] [--golden samples/golden.json]

Corre los 30 casos contra el API real, espera a que el worker drene y compara
todo con samples/golden.json (generado por make_golden.py). Imprime N/N y sale 1
si algo falla.

Cada corrida usa un sufijo único ({ts}) en flujos y run_ids, así el eval es
re-ejecutable sin limpiar la base.
"""
import argparse
import json
import re
import sys
import time
import urllib.error
import urllib.request
from datetime import datetime, timezone
from pathlib import Path

HERE = Path(__file__).resolve().parent
TS = datetime.now(timezone.utc).strftime("%H%M%S")


def req(base, path, payload=None, raw=None, token=None):
    data = raw.encode() if raw is not None else (json.dumps(payload).encode() if payload is not None else None)
    r = urllib.request.Request(base.rstrip("/") + path, data=data, method="POST" if data else "GET")
    r.add_header("Content-Type", "application/json")
    if token:
        r.add_header("Authorization", "Bearer " + token)
    try:
        with urllib.request.urlopen(r, timeout=30) as resp:
            body = resp.read()
            return resp.status, json.loads(body or b"{}")
    except urllib.error.HTTPError as e:
        body = e.read()
        try:
            return e.code, json.loads(body or b"{}")
        except json.JSONDecodeError:
            return e.code, {"raw": body.decode(errors="replace")}


def fill(v, ts):
    if isinstance(v, str):
        return v.replace("{ts}", ts)
    if isinstance(v, dict):
        return {k: fill(x, ts) for k, x in v.items()}
    if isinstance(v, list):
        return [fill(x, ts) for x in v]
    return v


def metric(base, flow, name, token):
    # /metrics es texto plano, no JSON
    r = urllib.request.Request(base.rstrip("/") + "/metrics")
    with urllib.request.urlopen(r, timeout=10) as resp:
        text = resp.read().decode()
    m = re.search(rf'^{name}\{{flow="{re.escape(flow)}"\}} (\d+)$', text, re.M)
    return int(m.group(1)) if m else None


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", default="http://127.0.0.1:8095")
    ap.add_argument("--golden", default=str(HERE.parent / "samples" / "golden.json"))
    ap.add_argument("--token", default="")
    args = ap.parse_args()

    golden = json.loads(Path(args.golden).read_text(encoding="utf-8"))
    checks = [fill(c, TS) for c in golden["checks"]]

    code, health = req(args.base, "/healthz", token=args.token)
    if code != 200:
        print(f"FAIL healthz — {health}")
        return 1

    results = []

    def record(cid, ok, detail):
        results.append((cid, ok, detail))

    # fase 1: enviar en orden
    for c in checks:
        if c["kind"] in ("http", "accept", "raw"):
            if c["kind"] == "raw":
                status, body = req(args.base, "/v1/events", raw=c["raw"], token=args.token)
            else:
                status, body = req(args.base, "/v1/events", payload=c["body"], token=args.token)
            exp = c["expect"]
            ok = status == exp["status"] and (exp.get("code") is None or body.get("code") == exp["code"])
            record(c["id"], ok, f"{status} {body.get('code') or body.get('run_id', '')}"[:80])

    # esperar a que el worker drene
    deadline = time.time() + 60
    depth = None
    while time.time() < deadline:
        _, h = req(args.base, "/healthz", token=args.token)
        depth = h.get("queue_depth")
        if depth == 0:
            break
        time.sleep(0.3)

    # fase 2: summaries y alertas
    for c in checks:
        if c["kind"] == "summary":
            status, s = req(args.base, f"/v1/flows/{c['flow']}/summary?days=365", token=args.token)
            exp = c["expect"]
            got = {k: s.get(k) for k in ("runs", "errors", "p50_ms", "p95_ms")}
            ok = status == 200 and all(abs(got[k] - exp[k]) <= 1 for k in exp)
            record(c["id"], ok, f"api={got} esperado={exp}")
        elif c["kind"] == "alerts":
            got = metric(args.base, c["flow"], "fw_alerts_total", args.token)
            record(c["id"], got == c["expect"], f"alerts={got} esperado={c['expect']}")

    passed = sum(1 for _, ok, _ in results if ok)
    for cid, ok, detail in results:
        if not ok:
            print(f"FAIL {cid} — {detail}")
    print(f"\n{passed}/{len(results)} · cola={depth}")
    return 0 if passed == len(results) else 1


if __name__ == "__main__":
    sys.exit(main())
