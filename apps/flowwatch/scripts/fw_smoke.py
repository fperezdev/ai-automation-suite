#!/usr/bin/env python3
"""Prueba de humo de FlowWatch: 1.000 eventos, idempotencia y summary.

    python scripts/fw_smoke.py [--base http://127.0.0.1:8095] [--n 1000]

Comprueba, contra el API real:
  1. 1.000 eventos aceptados (202) y 0 rechazos.
  2. Reenvío de una muestra: 0 aceptados, todos 409 (idempotencia).
  3. El worker guardó las corridas: runs == aceptados.
  4. p50/p95 del summary coinciden con el cálculo local (tolerancia 1 ms).
  5. La cola drena a 0.
Sale con código 1 si algo falla.
"""
import argparse
import json
import random
import sys
import time
import urllib.error
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timedelta, timezone

FLOWS = ["invoiceflow", "replydesk", "leadscore", "reportbot", "leadgen"]


def req(base, path, payload=None, token=None, method=None):
    url = base.rstrip("/") + path
    data = json.dumps(payload).encode() if payload is not None else None
    r = urllib.request.Request(url, data=data, method=method or ("POST" if data else "GET"))
    r.add_header("Content-Type", "application/json")
    if token:
        r.add_header("Authorization", "Bearer " + token)
    try:
        with urllib.request.urlopen(r, timeout=30) as resp:
            return resp.status, json.loads(resp.read() or b"{}")
    except urllib.error.HTTPError as e:
        body = e.read()
        try:
            return e.code, json.loads(body or b"{}")
        except json.JSONDecodeError:
            return e.code, {"raw": body.decode(errors="replace")}


def make_events(n, seed=7):
    rnd = random.Random(seed)
    now = datetime.now(timezone.utc).replace(microsecond=0)
    out = []
    for i in range(n):
        flow = FLOWS[i % len(FLOWS)]
        dur = rnd.choice([120, 480, 900, 1500, 2910, 4820, 6100])
        started = now - timedelta(seconds=rnd.randint(0, 6 * 86400))
        ev = {
            "flow": flow,
            "run_id": f"smoke{seed}-{i:05d}",
            "status": "error" if rnd.random() < 0.1 else "ok",
            "started_at": started.isoformat().replace("+00:00", "Z"),
            "finished_at": (started + timedelta(milliseconds=dur)).isoformat().replace("+00:00", "Z"),
            "items": rnd.randint(0, 12),
            "meta": {"seed": seed, "i": i},
        }
        if ev["status"] == "error":
            ev["error"] = "timeout upstream"
        out.append(ev)
    return out


def send_all(base, token, events, workers=16):
    codes = {}

    def one(ev):
        code, _ = req(base, "/v1/events", ev, token)
        return code, ev["run_id"]

    accepted = set()
    with ThreadPoolExecutor(max_workers=workers) as ex:
        for code, run_id in ex.map(one, events):
            codes[code] = codes.get(code, 0) + 1
            if code == 202:
                accepted.add(run_id)
    return codes, accepted


def percentile(samples, p):
    if not samples:
        return 0
    s = sorted(samples)
    import math
    rank = max(1, math.ceil(p / 100 * len(s))) - 1
    return s[min(rank, len(s) - 1)]


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", default="http://127.0.0.1:8095")
    ap.add_argument("--n", type=int, default=1000)
    ap.add_argument("--token", default="")
    args = ap.parse_args()

    ok = True

    def check(name, cond, detail=""):
        nonlocal ok
        print(("PASS " if cond else "FAIL ") + name + (f" — {detail}" if detail else ""))
        if not cond:
            ok = False

    code, health = req(args.base, "/healthz", token=args.token)
    check("healthz", code == 200 and health.get("ok") is True, json.dumps(health))
    if code != 200:
        return 1

    events = make_events(args.n)
    t0 = time.time()
    codes, accepted = send_all(args.base, args.token, events)
    elapsed = time.time() - t0
    check("1.000 eventos", codes.get(202, 0) == args.n, f"202={codes.get(202,0)} otros={ {k: v for k, v in codes.items() if k != 202} }")
    print(f"     ingesta: {elapsed:.2f}s ({args.n/elapsed:,.0f} ev/s)")

    # reenvío de 200 al azar: todos deben ser 409
    rnd = random.Random(11)
    pool = [e for e in events if e["run_id"] in accepted]
    again = rnd.sample(pool, min(200, len(pool)))
    codes2, _ = send_all(args.base, args.token, again)
    check("reenvío idempotente", codes2.get(409, 0) == len(again) and codes2.get(202, 0) == 0, str(codes2))

    # esperar a que el worker drene
    deadline = time.time() + 60
    depth = 1
    while time.time() < deadline:
        _, h = req(args.base, "/healthz", token=args.token)
        depth = h.get("queue_depth", 0)
        if depth == 0:
            break
        time.sleep(0.5)
    check("cola drenada", depth == 0, f"queue_depth={depth}")

    for flow in FLOWS:
        code, s = req(args.base, f"/v1/flows/{flow}/summary?days=30", token=args.token)
        mine = [e for e in events if e["flow"] == flow and e["run_id"] in accepted]
        dur = [int((datetime.fromisoformat(e["finished_at"].replace("Z", "+00:00")) -
                    datetime.fromisoformat(e["started_at"].replace("Z", "+00:00"))).total_seconds() * 1000) for e in mine]
        errs = sum(1 for e in mine if e["status"] == "error")
        good = (code == 200 and s["runs"] == len(mine) and s["errors"] == errs
                and abs(s["p50_ms"] - percentile(dur, 50)) <= 1
                and abs(s["p95_ms"] - percentile(dur, 95)) <= 1)
        check(f"summary {flow}", good,
              f"api runs={s.get('runs')} err={s.get('errors')} p50={s.get('p50_ms')} p95={s.get('p95_ms')} | "
              f"local runs={len(mine)} err={errs} p50={percentile(dur,50)} p95={percentile(dur,95)}")

    total = sum(1 for _ in FLOWS)
    print(f"\n{'OK' if ok else 'FALLÓ'} — {total} flujos verificados, {args.n} eventos")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
